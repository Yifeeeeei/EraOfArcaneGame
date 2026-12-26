package lookahead

import (
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/game"
	"eraofarcane/model"
	"math"
	"slices"
	"sort"
	"sync"
	"time"
)

// winChance is the estimated probability that me wins.
func winChance(e *game.Engine, me int, deck *deckValue) float64 {
	if e.State.Phase == game.PhaseGameOver {
		switch e.State.Winner {
		case me:
			return 1
		case 1 - me:
			return 0
		}
		return 0.5
	}
	general := (valueModel.chance(e.PlanningFeatures(me)) + 1 - valueModel.chance(e.PlanningFeatures(1-me))) / 2
	if deck == nil {
		return general
	}
	return (general + deck.chance(e, me)) / 2
}

// policyStep lets a policy act once for the seat that has to decide.
func policyStep(e *game.Engine, seat int, p *bot.Policy) (game.ActionMessage, bool, error) {
	obs, err := e.ObserveDecision(seat)
	if err != nil {
		return game.ActionMessage{}, false, err
	}
	d, ok, err := p.Next(obs)
	if err != nil || !ok {
		return game.ActionMessage{}, false, err
	}
	if e.HandleAction(seat, d.Action) != nil {
		p.Reject(d)
		return d.Action, false, nil
	}
	p.Accept()
	return d.Action, true, nil
}

// playout continues with the given policies until that many turns have ended.
func playout(e *game.Engine, pilots [2]*bot.Policy, turns int) {
	mover, number := e.State.CurrentTurn, e.State.TurnNumber
	for range 900 {
		s := e.State
		if s.Phase == game.PhaseGameOver {
			return
		}
		if s.CurrentTurn != mover || s.TurnNumber != number {
			mover, number = s.CurrentTurn, s.TurnNumber
			turns--
		}
		if turns <= 0 && s.Phase == game.PhaseMain && e.PlanningQuiet() {
			return
		}
		seat := e.PlanningDecider()
		if seat < 0 {
			return
		}
		a, ok, err := policyStep(e, seat, pilots[seat])
		if err != nil || !ok && a.Action == "" {
			return
		}
	}
}

// option is one candidate with its simulated result.
type option struct {
	game.PlanningMove
	win    float64 // estimated win probability
	err    float64 // standard error of the gap to the policy's move
	n      int
	policy bool // the policy's own choice
	final  bool // simulated beyond the first look
}

// search ranks plays at a main-phase or defense decision. policy is the
// caller's memory of the fast policy for this seat; it is not modified.
func search(raw []byte, ownExtra []string, policy *bot.Policy, opt Options, slots chan struct{}) ([]option, error) {
	begin := time.Now()
	view, err := decodeView(raw)
	if err != nil {
		return nil, err
	}
	state, err := game.ParsePlanningState(raw)
	if err != nil {
		return nil, err
	}
	state.Memory = opt.memory
	me := state.You.ID
	opponent, _ := view["opponent"].(map[string]any)
	ranked := rank(opponent)
	root := func(sample int) (*game.Engine, error) {
		return game.PlanningRebuild(state, guess(opponent, ranked, ownExtra, sample))
	}
	// Screening runs on this goroutine and counts as one of the playouts.
	slots <- struct{}{}
	release := sync.OnceFunc(func() { <-slots })
	defer release()
	base, err := root(0)
	if err != nil {
		return nil, err
	}
	list := []option{}
	seen := map[string]bool{}
	// The policy's plan: its taps up to the first real play.
	{
		e, _ := root(0)
		p := policy.Clone()
		var steps []game.ActionMessage
		drawn := 0 // stored charges the policy would draw for nothing
		for range 40 {
			var before picture
			obs, err := e.ObserveDecision(me)
			if err != nil {
				break
			}
			d, ok, err := p.Next(obs)
			if err != nil || !ok || d.Action.Action == "" {
				break
			}
			if a := d.Action; drawn < 4 && storedCharge(e, me, a) {
				a.ExpectedRevision = nil
				c := e.PlanningClone(1)
				before = look(c, me, a.Data["instance_id"])
				if c.HandleAction(me, a) == nil && wasted(before, c, me, policy, game.PlanningMove{Steps: []game.ActionMessage{a}}) {
					p.Reject(d)
					drawn++
					continue
				}
			}
			a := d.Action
			if ok = e.HandleAction(me, a) == nil; ok {
				p.Accept()
			} else {
				p.Reject(d)
			}
			if !ok {
				continue
			}
			a.ExpectedRevision = nil
			steps = append(steps, a)
			if a.Action != "consume" {
				break
			}
		}
		if len(steps) > 0 && steps[len(steps)-1].Action != "consume" {
			m := game.PlanningMove{Steps: steps, Kind: steps[len(steps)-1].Action}
			list = append(list, option{PlanningMove: m, policy: true})
			seen[base.PlanningSignature(m)] = true
		}
	}
	enemyPilot, otherPilot := "", ""
	if len(ranked) > 0 {
		enemyPilot = ranked[0].deck.Policy
		// The generic policy never swaps a learned spell for a fresh one, which
		// a person with an 气 deck does to attack once more. Half the samples
		// meet the policy that does.
		if otherPilot = enemyPilot; enemyPilot == "" && element(ranked[0].deck.Hero) == model.ElementAir {
			otherPilot = bot.ThunderlightProfileID
		}
	}
	type screened struct {
		o option
		v float64
	}
	var others []screened
	for _, m := range base.PlanningMoves(me) {
		if key := base.PlanningSignature(m); seen[key] {
			if len(list) > 0 && list[0].policy {
				if p, ok := base.PlanningDefensePrice(me, m); ok {
					if q, ok := base.PlanningDefensePrice(me, list[0].PlanningMove); ok && p.Cheaper(q) {
						list[0].Steps = m.Steps
					}
				}
			}
			continue
		}
		if overkill(base, me, m) || healerTooEarly(base, me, m) || m.Kind == "end_turn" && len(list) > 0 && canStrike(base, me) {
			continue
		}
		e, err := root(0)
		if err != nil {
			continue
		}
		bad, before := false, picture{}
		func() {
			defer func() {
				if recover() != nil {
					bad = true
				}
			}()
			for i, s := range m.Steps {
				if i == len(m.Steps)-1 {
					before = look(e, me, s.Data["instance_id"])
				}
				if e.HandleAction(me, s) != nil {
					bad = true
					return
				}
			}
		}()
		if bad || wasted(before, e, me, policy, m) {
			continue
		}
		v := math.Inf(1)
		if m.Kind != "end_turn" && m.Kind != "no_defend" {
			settle(e, me, policy, enemyPilot)
			v = winChance(e, me, opt.value)
		}
		others = append(others, screened{option{PlanningMove: m}, v})
	}
	sort.SliceStable(others, func(i, j int) bool { return others[i].v > others[j].v })
	// Attacks look dear next to a companion that stays, but making the opponent
	// tap for a defense may be worth more: the best two sources always get a look.
	struck := map[any]bool{}
	for i, o := range others {
		source := strikeSource(o.o.PlanningMove)
		if i < opt.Moves || source != nil && !struck[source] && len(struck) < 2 {
			list = append(list, o.o)
			if source != nil {
				struck[source] = true
			}
		}
	}
	if len(list) <= 1 {
		return list, nil
	}
	results := make([][]float64, len(list))
	stopped := func() bool { return opt.ctx != nil && opt.ctx.Err() != nil }
	run := func(i, sample int) (value float64) {
		value = math.NaN()
		defer func() { _ = recover() }()
		late := opt.Limit > 0 && sample > 0 && time.Since(begin) > opt.Limit
		if stopped() || late {
			return
		}
		e, err := root(sample)
		if err != nil {
			return
		}
		seats := [2]*bot.Policy{}
		seats[me] = policy.Clone()
		seats[1-me] = opponentPolicy(enemyPilot)
		if sample/2%2 == 1 {
			seats[1-me] = opponentPolicy(otherPilot)
		}
		mover := e.State.CurrentTurn
		for _, s := range list[i].Steps {
			if e.HandleAction(me, s) != nil {
				return
			}
		}
		turns := opt.Turns
		if e.State.CurrentTurn != mover {
			turns-- // the play itself ended the turn
		}
		playout(e, seats, turns)
		return winChance(e, me, opt.value)
	}
	stage := func(alive []int, from, to int) {
		var wg sync.WaitGroup
		for _, i := range alive {
			results[i] = append(results[i], make([]float64, to-from)...)
			for s := from; s < to; s++ {
				slots <- struct{}{}
				wg.Add(1)
				go func() {
					defer func() { <-slots; wg.Done() }()
					results[i][s] = run(i, s)
				}()
			}
		}
		wg.Wait()
	}
	all := make([]int, len(list))
	for i := range all {
		all[i] = i
	}
	summarize := func(i int) {
		sum, n := 0.0, 0
		for _, v := range results[i] {
			if !math.IsNaN(v) {
				sum, n = sum+v, n+1
			}
		}
		list[i].n = n
		if n == 0 {
			list[i].win = -1
			return
		}
		list[i].win = sum / float64(n)
		// Paired gap to option 0: both saw the same hidden cards.
		d, dd, k := 0.0, 0.0, 0.0
		for s, v := range results[i] {
			if s < len(results[0]) && !math.IsNaN(v) && !math.IsNaN(results[0][s]) {
				x := v - results[0][s]
				d, dd, k = d+x, dd+x*x, k+1
			}
		}
		if k > 1 {
			list[i].err = math.Sqrt(max(0, dd/k-d*d/k/k) / (k - 1))
		}
	}
	release()
	stage(all, 0, opt.First)
	for i := range list {
		summarize(i)
	}
	order := append([]int(nil), all...)
	sort.SliceStable(order, func(a, c int) bool { return list[order[a]].win > list[order[c]].win })
	if opt.Final > opt.First {
		alive := []int{}
		if list[0].policy {
			alive = append(alive, 0)
		}
		for _, i := range order {
			if len(alive) < opt.Keep && (i != 0 || !list[0].policy) {
				alive = append(alive, i)
			}
		}
		for _, i := range alive { // a finalist's cheaper stand-in gets the same look
			if better := thriftier(base, me, list, i); len(better) > 0 && !slices.Contains(alive, better[0]) {
				alive = append(alive, better[0])
			}
		}
		if len(alive) > 1 {
			for _, i := range alive {
				list[i].final = true
			}
			stage(alive, opt.First, opt.Final)
			for i := range list {
				summarize(i)
			}
		}
	}
	if stopped() {
		return nil, opt.ctx.Err()
	}
	// The policy's move stays unless another is convincingly better.
	out := append([]option(nil), list...)
	merit := func(o option) float64 {
		if o.policy {
			return o.win
		}
		if !list[0].policy {
			return o.win - 0.5*o.err
		}
		return o.win - opt.Margin*o.err - opt.Edge
	}
	settled := func(o option) bool { return o.n >= opt.Final || opt.Limit > 0 && o.final && o.n > 0 }
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := settled(out[i]), settled(out[j]); a != b {
			return a
		}
		return merit(out[i]) > merit(out[j])
	})
	// Simulations hardly tell two sufficient defences apart when one side is
	// well ahead. Then the one that leaves more for our own turn comes first.
	for _, i := range thriftier(base, me, out, 0) {
		if x := out[i]; settled(x) && x.win >= out[0].win-max(opt.Edge, max(out[0].err, x.err)) {
			copy(out[1:i+1], out[:i])
			out[0] = x
			break
		}
	}
	return out, nil
}

// thriftier lists the defences that give up nothing more than play k and
// something less, the cheapest first.
func thriftier(e *game.Engine, me int, list []option, k int) (better []int) {
	if len(list) <= k {
		return nil
	}
	from, ok := e.PlanningDefensePrice(me, list[k].PlanningMove)
	if !ok {
		return nil
	}
	price := map[int]int{}
	for i, o := range list {
		if p, ok := e.PlanningDefensePrice(me, o.PlanningMove); ok && p.Power >= p.Need && p.Cheaper(from) {
			better, price[i] = append(better, i), p.Load+p.Spells
		}
	}
	sort.SliceStable(better, func(a, b int) bool { return price[better[a]] < price[better[b]] })
	return better
}

// settle lets the opponent answer an attack that was only declared, so that it
// is not judged by its cost alone.
func settle(e *game.Engine, me int, mine *bot.Policy, enemy string) {
	if e.State.PendingSpell == nil {
		return
	}
	defer func() { _ = recover() }()
	seats := [2]*bot.Policy{}
	seats[me], seats[1-me] = mine.Clone(), opponentPolicy(enemy)
	for range 12 {
		if e.State.PendingSpell == nil && e.State.PendingAction == nil || e.State.Phase == game.PhaseGameOver {
			return
		}
		seat := e.PlanningDecider()
		if seat < 0 {
			return
		}
		if a, _, err := policyStep(e, seat, seats[seat]); err != nil || a.Action == "" {
			return
		}
	}
}

// strikeSource is the card an attack comes from, or nil.
func strikeSource(m game.PlanningMove) any {
	if len(m.Steps) == 0 {
		return nil
	}
	last := m.Steps[len(m.Steps)-1]
	if last.Action != "use_item" && last.Action != "cast_spell" || last.Data["target_col"] == nil {
		return nil
	}
	return last.Data["instance_id"]
}

func decodeView(raw []byte) (view map[string]any, err error) {
	return view, json.Unmarshal(raw, &view)
}
