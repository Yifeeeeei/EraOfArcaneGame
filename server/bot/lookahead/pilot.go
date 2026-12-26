package lookahead

import (
	"context"
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/game"
	"eraofarcane/model"
	"fmt"
	"log"
	"strings"
	"sync"
)

// Pilot plays one seat. Next, Accept and Reject come from one goroutine and
// have the meaning they have for bot.Policy; Observe may come from any other.
type Pilot struct {
	plan   *bot.Plan
	extra  []string // generated cards of its own deck
	policy *bot.Policy
	opt    Options
	slots  chan struct{}

	queue  []game.ActionMessage // rest of the chosen play
	own    bool                 // the last action came from the search
	sent   bot.Decision
	turn   int
	plays  int
	trust  bool // finish the policy's play before searching again
	memory game.PlanningMemory

	mu     sync.Mutex
	events []event
}

type event struct {
	kind string
	raw  []byte
}

// New returns the pilot of a planned profile. ok is false for every other
// profile, and when the process is set to use fast policies only.
func New(ctx context.Context, id string) (p *Pilot, ok bool) {
	l := process()
	plan := bot.PlanFor(id)
	if plan == nil || l.slots == nil {
		return nil, false
	}
	return newPilot(ctx, plan, l.options, l.slots), true
}

func newPilot(ctx context.Context, plan *bot.Plan, opt Options, slots chan struct{}) *Pilot {
	game.GetEffectRegistry().Freeze()
	p := &Pilot{plan: plan, policy: bot.NewPlanned(plan), opt: opt, slots: slots}
	if deck, err := model.ParseDeckCode(plan.Code); err == nil {
		p.extra = deck.ExtraDeck
	}
	p.opt.ctx, p.opt.memory, p.opt.value = ctx, &p.memory, newDeckValue(plan.Value)
	return p
}

// Observe takes the events a player in this seat receives. It runs under the
// engine's lock, so it only keeps a copy.
func (p *Pilot) Observe(ev game.GameEvent) {
	if !game.PlanningEvent(ev.Type) {
		return
	}
	raw, err := json.Marshal(ev.Data)
	if err != nil {
		return
	}
	p.mu.Lock()
	p.events = append(p.events, event{ev.Type, raw})
	p.mu.Unlock()
}

// Next picks the seat's next action.
func (p *Pilot) Next(obs game.DecisionObservation) (d bot.Decision, ok bool, err error) {
	p.mu.Lock()
	events := p.events
	p.events = nil
	p.mu.Unlock()
	for _, e := range events {
		p.memory.Event(e.kind, e.raw)
	}
	state, stateErr := game.ParsePlanningState(obs.State)
	if stateErr == nil {
		p.memory.See(state)
		if state.Phase != "mulligan" && state.Decision != state.You.ID {
			return d, false, nil
		}
	}
	defer func() {
		if x := recover(); x != nil { // one bad search must not end the match
			log.Printf("[AI] look-ahead failed: %v", x)
			p.queue, p.own = nil, false
			p.policy = bot.NewPlanned(p.plan)
			d, ok, err = p.policy.Next(obs)
			p.sent = d
		}
	}()
	refused := p.trust // the last action was refused: leave the next one alone
	d, ok, err = p.next(obs, state)
	if ok && err == nil && !refused {
		d = p.reserve(obs, d)
	}
	p.sent = d
	return d, ok, err
}

func (p *Pilot) next(obs game.DecisionObservation, state *game.PlanningState) (bot.Decision, bool, error) {
	if len(p.queue) > 0 {
		return p.play(p.queue, p.sent.Reason), true, nil
	}
	p.own = false
	obs = p.plainView(obs, state)
	follow := func() (bot.Decision, bool, error) {
		d, ok, err := p.policy.Next(obs)
		p.trust = d.Action.Action == "consume"
		return d, ok, err
	}
	if p.trust {
		return follow()
	}
	if state == nil || state.Phase != "main" && state.Phase != "defense_window" || state.Decision != state.You.ID {
		return p.policy.Next(obs)
	}
	// Some boards allow endless free plays; stop thinking, then stop playing.
	if p.turn != state.TurnNumber {
		p.turn, p.plays = state.TurnNumber, 0
	}
	if p.plays++; p.plays > 80 && state.Phase == "main" {
		return bot.Decision{Action: game.ActionMessage{Action: "end_turn"}, Reason: "结束回合"}, true, nil
	} else if p.plays > 45 {
		return follow()
	}
	list, err := search(obs.State, p.extra, p.policy, p.opt, p.slots)
	if p.opt.ctx.Err() != nil {
		return bot.Decision{}, false, nil // the match is over
	}
	if err != nil || len(list) == 0 || list[0].policy {
		return follow()
	}
	return p.play(list[0].Steps, fmt.Sprintf("推演 %d 次，预计胜率 %.0f%%：%s", list[0].n, 100*list[0].win, list[0].Text)), true, nil
}

func (p *Pilot) play(steps []game.ActionMessage, reason string) bot.Decision {
	p.queue, p.own = append([]game.ActionMessage(nil), steps[1:]...), true
	return bot.Decision{Action: steps[0], Reason: reason}
}

// plainView replaces the engine's exact hints with those of the position as
// this seat knows it, so that no hint depends on a hidden card.
func (p *Pilot) plainView(obs game.DecisionObservation, state *game.PlanningState) game.DecisionObservation {
	if state == nil {
		return obs // not started
	}
	plain := game.DecisionObservation{State: obs.State, Cards: map[string]game.DecisionCard{}}
	local, err := p.rebuild(obs.State)
	if err != nil {
		return plain
	}
	local.PlanningFast(false)
	seen, err := local.ObserveDecision(state.You.ID)
	if err != nil {
		return plain
	}
	seen.State = obs.State
	return seen
}

func (p *Pilot) rebuild(raw []byte) (*game.Engine, error) {
	state, err := game.ParsePlanningState(raw)
	if err != nil {
		return nil, err
	}
	state.Memory = &p.memory
	view, err := decodeView(raw)
	if err != nil {
		return nil, err
	}
	opponent, _ := view["opponent"].(map[string]any)
	return game.PlanningRebuild(state, guess(opponent, rank(opponent), p.extra, 0))
}

// reserve replaces a defense with the plan's reserved skill by one without it.
func (p *Pilot) reserve(obs game.DecisionObservation, d bot.Decision) bot.Decision {
	if p.plan.Reserve == "" || d.Action.Action != "defend" {
		return d
	}
	e, err := p.rebuild(obs.State)
	if err != nil {
		return d
	}
	seat, kept := e.PlanningDecider(), ""
	if seat < 0 {
		return d
	}
	for _, c := range e.State.Players[seat].Skills {
		if c != nil && c.Card.Number == p.plan.Reserve {
			kept = c.InstanceID
		}
	}
	uses := func(a game.ActionMessage) bool {
		return kept != "" && strings.Contains(fmt.Sprint(a.Data["skill_ids"], a.Data["boost_ids"]), kept)
	}
	if !uses(d.Action) {
		return d
	}
	for _, m := range e.PlanningMoves(seat) {
		if len(m.Steps) == 1 && m.Steps[0].Action == "defend" && !uses(m.Steps[0]) {
			return p.play(m.Steps, "留下关键法术，改用其他防御")
		}
	}
	return d
}

// Accept follows an action the engine took.
func (p *Pilot) Accept() {
	p.policy.Accept()
	if p.own {
		p.policy.Note(p.sent.Action)
	}
}

// Reject follows an action the engine refused.
func (p *Pilot) Reject(d bot.Decision) {
	if p.own {
		p.queue, p.trust = nil, true // let the policy choose once
		return
	}
	p.policy.Reject(d)
}
