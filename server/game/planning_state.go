package game

// Look-ahead support for bot/lookahead: this file rebuilds a private engine
// from what one player may see, with the hidden zones filled by a guess, and
// clones quiescent engines. It never reads the real engine's hidden zones.

import (
	"encoding/json"
	"eraofarcane/model"
	"fmt"
	"math/rand"
)

type planningRNG struct{ s uint64 }

func (r *planningRNG) Uint64() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}
func (r *planningRNG) Int63() int64    { return int64(r.Uint64() >> 1) }
func (r *planningRNG) Seed(seed int64) { r.s = uint64(seed) }

type planningCard struct {
	InstanceID    string          `json:"instance_id"`
	Owner         int             `json:"owner"`
	Number        string          `json:"number"`
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	Category      string          `json:"category"`
	Tag           string          `json:"tag"`
	BaseAttack    *int            `json:"base_attack"`
	BasePower     *int            `json:"base_power"`
	Attack        int             `json:"attack"`
	Life          int             `json:"life"`
	Power         int             `json:"power"`
	Duration      int             `json:"duration"`
	Cost          map[string]int  `json:"elements_cost"`
	Gain          map[string]int  `json:"elements_gain"`
	Expense       map[string]int  `json:"elements_expense"`
	CurrentLife   int             `json:"current_life"`
	CurrentAttack int             `json:"current_attack"`
	Horizontal    bool            `json:"is_horizontal"`
	Statuses      map[string]int  `json:"statuses"`
	Position      *Position       `json:"position"`
	SetCounter    bool            `json:"is_set_counter"`
	Hidden        bool            `json:"is_hidden"`
	Used          int             `json:"used_this_turn"`
	Ultimate      bool            `json:"ultimate_used"`
	Uses          int             `json:"uses_remaining"`
	Count         int             `json:"count"`
	Bound         []*planningCard `json:"bound_skills"`
	Under         []*planningCard `json:"under_cards"`
}

type planningPlayer struct {
	ID        int                 `json:"player_id"`
	Name      string              `json:"player_name"`
	Hero      *planningCard       `json:"hero"`
	Units     [3][3]*planningCard `json:"units"`
	Terrain   [3][3]*planningCard `json:"terrain"`
	Skills    []*planningCard     `json:"skills"`
	Equipment []*planningCard     `json:"equipment"`
	Hand      []*planningCard     `json:"hand"`
	Revealed  []*planningCard     `json:"revealed_hand"`
	HandCount int                 `json:"hand_count"`
	Pool      []*planningCard     `json:"skill_pool"`
	PoolCount int                 `json:"skill_pool_count"`
	Graveyard []*planningCard     `json:"graveyard"`
	Exile     []*planningCard     `json:"exile"`
	Deck      []*planningCard     `json:"deck_summary"`
	DeckCount int                 `json:"deck_count"`
	Elements  map[string]int      `json:"elements"`
	Strict    int                 `json:"strict_arcane"`
	Shield    int                 `json:"shield"`
	NoShield  bool                `json:"cannot_gain_shield"`
	MoonDur   int                 `json:"next_red_moon_duration"`
	MoonCD    int                 `json:"next_red_moon_cooldown"`
	Charge    int                 `json:"charge"`
	Modifiers []TemporaryModifier `json:"temp_modifiers"`
	Discarded int                 `json:"discarded_hand_count_this_turn"`
}

// PlanningState is the decoded player-visible envelope.
type PlanningState struct {
	Phase       string         `json:"phase"`
	CurrentTurn int            `json:"current_turn"`
	FirstPlayer int            `json:"first_player"`
	TurnNumber  int            `json:"turn_number"`
	Winner      int            `json:"winner"`
	Revision    uint64         `json:"revision"`
	Decision    int            `json:"decision_player"`
	Mulligan    []bool         `json:"mulligan_done"`
	Redraws     int            `json:"redraws_remaining"`
	You         planningPlayer `json:"you"`
	Opponent    planningPlayer `json:"opponent"`
	Spell       *struct {
		Attacker int                `json:"attacker"`
		Skill    *planningCard      `json:"skill"`
		Target   SpellTarget        `json:"target"`
		Power    int                `json:"power"`
		Attack   int                `json:"attack"`
		Sources  []SpellPowerSource `json:"power_sources"`
		Boosts   []*planningCard    `json:"boost_skills"`
		Extra    []SpellTarget      `json:"extra_targets"`
	} `json:"pending_spell"`
	Pending *struct {
		Type string `json:"type"`
	} `json:"pending_action"`
	Memory *PlanningMemory `json:"-"` // optional, see PlanningMemory
}

// PlanningGuess supplies the zones the player cannot see. Only numbers inferred
// from public information (or a deck list) are used.
type PlanningGuess struct {
	OwnExtra   []string // generated cards of our own deck
	EnemyCards []string // main-deck cards not yet seen, any order
	EnemyPool  []string // skills not yet seen
	EnemyExtra []string
	Seed       int64
}

func ParsePlanningState(raw []byte) (*PlanningState, error) {
	var s PlanningState
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s.You.Hero == nil || s.Opponent.Hero == nil {
		return nil, fmt.Errorf("对局尚未开始")
	}
	return &s, nil
}

func planningDefinition(c *planningCard) *model.Card {
	if card := cardDBRef[c.Number]; card != nil {
		return card
	}
	attack, power := c.Attack, c.Power
	if c.BaseAttack != nil {
		attack = *c.BaseAttack
	}
	if c.BasePower != nil {
		power = *c.BasePower
	}
	return &model.Card{Number: c.Number, Name: c.Name, Type: c.Type, Category: c.Category, Tag: c.Tag,
		Attack: attack, Power: power, Life: c.Life, Duration: c.Duration,
		ElementsCost: c.Cost, ElementsGain: c.Gain, ElementsExpense: c.Expense}
}

type planningCalibration struct {
	card *CardInstance
	want *planningCard
}

func (e *Engine) planningCard(c *planningCard, owner int, calibrate *[]planningCalibration) *CardInstance {
	if c == nil || c.Hidden || c.Number == "" {
		return nil
	}
	definition := planningDefinition(c)
	ci := newCardInstanceWithID(definition, owner, max(0, e.State.TurnNumber-1), c.InstanceID)
	if ci.InstanceID == "" {
		ci.InstanceID = e.nextObjectID()
	}
	ci.IsHorizontal = c.Horizontal
	for k, v := range c.Statuses {
		ci.Statuses[k] = v
	}
	ci.CurrentLife = c.CurrentLife
	ci.IsSetCounter = c.SetCounter
	ci.UsedThisTurn, ci.UltimateUsed, ci.UsesRemaining = c.Used, c.Ultimate, c.Uses
	if c.Position != nil {
		p := *c.Position
		ci.Position = &p
	}
	if !definition.IsSkill() && (definition.Attack >= 0 || c.Attack > 0) {
		ci.AttackBonus = c.Attack - max(definition.Attack, 0)
		ci.TurnAttackBonus = c.CurrentAttack - max(c.Attack, 0)
	}
	for _, b := range c.Bound {
		if bound := e.planningCard(b, owner, calibrate); bound != nil {
			ci.BoundSkills = append(ci.BoundSkills, bound)
		}
	}
	for _, u := range c.Under {
		if under := e.planningCard(u, owner, nil); under != nil {
			ci.UnderCards = append(ci.UnderCards, under)
		}
	}
	if calibrate != nil {
		*calibrate = append(*calibrate, planningCalibration{ci, c})
	}
	return ci
}

func (e *Engine) planningPlayer(in *planningPlayer, calibrate *[]planningCalibration) *PlayerState {
	ps := NewPlayerState(in.ID, in.Name, &model.Deck{})
	for k, v := range in.Elements {
		ps.Elements[k] = v
	}
	ps.StrictArcane, ps.Shield, ps.CannotGainShield = in.Strict, in.Shield, in.NoShield
	ps.NextRedMoonDuration, ps.NextRedMoonCooldown, ps.Charge = in.MoonDur, in.MoonCD, in.Charge
	ps.TempModifiers = append([]TemporaryModifier(nil), in.Modifiers...)
	ps.DiscardedHandCountThisTurn = in.Discarded
	e.State.Players[in.ID] = ps
	for col := range in.Units {
		for row := range in.Units[col] {
			if c := e.planningCard(in.Units[col][row], in.ID, calibrate); c != nil {
				c.Position = &Position{Col: col, Row: row}
				ps.Units[col][row] = c
				if in.Hero != nil && c.InstanceID == in.Hero.InstanceID {
					ps.Hero = c
				}
			}
			if c := e.planningCard(in.Terrain[col][row], in.ID, calibrate); c != nil {
				c.Position = &Position{Col: col, Row: row}
				ps.Terrain[col][row] = c
			}
		}
	}
	if ps.Hero == nil {
		ps.Hero = e.planningCard(in.Hero, in.ID, calibrate)
	}
	for i, c := range in.Skills {
		if i < MaxSkillSlots {
			if ci := e.planningCard(c, in.ID, calibrate); ci != nil {
				ci.SlotIndex = i
				ps.Skills[i] = ci
			}
		}
	}
	for i, c := range in.Equipment {
		if i < MaxEquipmentSlots {
			if ci := e.planningCard(c, in.ID, calibrate); ci != nil {
				ci.SlotIndex = i
				ps.Equipment[i] = ci
			}
		}
	}
	plain := func(list []*planningCard) []*CardInstance {
		out := make([]*CardInstance, 0, len(list))
		for _, c := range list {
			if ci := e.planningCard(c, in.ID, nil); ci != nil {
				out = append(out, ci)
			}
		}
		return out
	}
	ps.Graveyard, ps.Exile = plain(in.Graveyard), plain(in.Exile)
	ps.Hand, ps.SkillPool = plain(in.Hand), plain(in.Pool)
	for _, c := range in.Deck {
		if definition := cardDBRef[c.Number]; definition != nil {
			for i := 0; i < c.Count; i++ {
				ps.Deck = append(ps.Deck, e.newCardInstance(definition, in.ID, 0))
			}
		}
	}
	return ps
}

// PlanningRebuild creates a playable engine at the visible decision point.
func PlanningRebuild(s *PlanningState, guess PlanningGuess) (*Engine, error) {
	e := &Engine{State: NewGameState("planning"), rng: rand.New(&planningRNG{uint64(guess.Seed)}), log: nil}
	if s.You.ID < 0 || s.You.ID > 1 || s.Opponent.ID != 1-s.You.ID {
		return nil, fmt.Errorf("暂时只支持 1v1 对局")
	}
	e.planning.fast = true
	st := e.State
	st.CurrentTurn, st.FirstPlayer, st.TurnNumber = s.CurrentTurn, s.FirstPlayer, s.TurnNumber
	st.IsFirstTurn = s.TurnNumber <= 1 && s.CurrentTurn == s.FirstPlayer
	st.MulliganDone = []bool{true, true}
	e.revision = s.Revision
	var calibrate []planningCalibration
	me, enemy := e.planningPlayer(&s.You, &calibrate), e.planningPlayer(&s.Opponent, &calibrate)
	me.redrawsRemaining = s.Redraws
	for _, id := range guess.OwnExtra {
		if definition := cardDBRef[id]; definition != nil {
			me.ExtraDeck = append(me.ExtraDeck, e.newCardInstance(definition, me.PlayerID, 0))
		}
	}
	e.shuffleCards(me.Deck)
	// Hidden zones: revealed cards are facts, the rest is a sample.
	for _, c := range s.Opponent.Revealed {
		if ci := e.planningCard(c, enemy.PlayerID, nil); ci != nil {
			enemy.Hand = append(enemy.Hand, ci)
			enemy.RevealedHand[ci.InstanceID] = true
		}
	}
	var unseen []*CardInstance
	for _, id := range guess.EnemyCards {
		if definition := cardDBRef[id]; definition != nil {
			unseen = append(unseen, e.newCardInstance(definition, enemy.PlayerID, 0))
		}
	}
	e.shuffleCards(unseen)
	for len(enemy.Hand) < s.Opponent.HandCount && len(unseen) > 0 {
		enemy.Hand, unseen = append(enemy.Hand, unseen[0]), unseen[1:]
	}
	enemy.Deck = unseen[:min(len(unseen), s.Opponent.DeckCount)]
	pool := append([]string(nil), guess.EnemyPool...)
	e.rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	for _, id := range pool {
		if definition := cardDBRef[id]; definition != nil && len(enemy.SkillPool) < s.Opponent.PoolCount {
			enemy.SkillPool = append(enemy.SkillPool, e.newCardInstance(definition, enemy.PlayerID, 0))
		}
	}
	for _, id := range guess.EnemyExtra {
		if definition := cardDBRef[id]; definition != nil {
			enemy.ExtraDeck = append(enemy.ExtraDeck, e.newCardInstance(definition, enemy.PlayerID, 0))
		}
	}
	st.Phase = PhaseMain
	e.planningRecall(s.Memory, me.PlayerID)
	// The view exposes computed values. Fold what the visible board does not
	// already explain back into the instance's permanent bonuses.
	for range 2 {
		for _, item := range calibrate {
			got := e.cardToInfo(item.card)
			if item.card.Card.IsSkill() || isSpellScrollCard(item.card.Card) {
				if power, ok := got["power"].(int); ok && item.want.Power != power {
					if hidden := item.card.Statuses[StatusWeaken] - item.card.Card.Power - item.card.PowerBonus; power == 0 && hidden > 0 {
						item.card.PowerBonus += hidden // weakening stops at 0
					}
					item.card.PowerBonus += item.want.Power - power
				}
				if attack, ok := got["attack"].(int); ok && item.card.Card.Attack >= 0 && item.want.Attack != attack {
					item.card.AttackBonus += item.want.Attack - attack
				}
			}
			gain := e.effectiveElementsGain(item.card)
			for _, element := range model.AllElements {
				if d := item.want.Gain[element] - gain[element]; d != 0 {
					item.card.ElementsGainBonus[element] += d
				}
			}
		}
	}
	// A counter that waits for its owner's word is judged by the hit it stops.
	countering := s.Phase == "waiting_action" && s.Pending != nil && (s.Pending.Type == "counter_trigger" || s.Pending.Type == "frost_heart_sacrifice")
	if s.Spell != nil && s.Spell.Skill != nil && (s.Phase == "defense_window" || countering && s.Spell.Attacker != s.You.ID) {
		if err := e.planningPendingSpell(s); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func (e *Engine) planningPendingSpell(s *PlanningState) error {
	in := s.Spell
	attacker := e.State.Players[in.Attacker]
	find := func(c *planningCard) *CardInstance {
		if ci := e.findSkill(attacker, c.InstanceID); ci != nil {
			return ci
		}
		return e.planningCard(c, in.Attacker, nil)
	}
	skill := find(in.Skill)
	if skill == nil {
		return fmt.Errorf("无法识别来袭法术")
	}
	spell := &SpellCast{AttackerID: in.Attacker, Skill: skill, Target: in.Target, TotalPower: in.Power,
		PowerSources: append([]SpellPowerSource(nil), in.Sources...), ExtraTargets: append([]SpellTarget(nil), in.Extra...)}
	for _, b := range in.Boosts {
		if ci := find(b); ci != nil {
			spell.BoostSkills = append(spell.BoostSkills, ci)
		}
	}
	e.State.PendingSpell = spell
	// Spent one-shot attack bonuses survive only in the declared damage.
	defender := e.targetBoard(in.Attacker, spell.Target)
	units := e.spellHitUnits(in.Attacker, defender, skill, spell.Target, spell.ExtraTargets)
	if len(units) > 0 {
		if got := e.spellHitAttack(in.Attacker, defender, skill, spell.Target, spell.BoostSkills, units); got != in.Attack {
			skill.AttackBonus += in.Attack - got
		}
	}
	if s.Phase == "waiting_action" { // even a spell that allows no defense
		e.State.ResumePhase, e.State.Phase = PhaseDefenseWindow, PhaseDefenseWindow
		target := e.targetBoard(spell.AttackerID, spell.Target)
		e.setDefenseResponder(spell, target, target)
		return nil
	}
	e.openDefenseWindow()
	return nil
}

// PlanningQuiet reports whether an engine can be cloned: open choices own
// closures over the live objects and must be replayed instead.
func (e *Engine) PlanningQuiet() bool {
	s := e.State
	return s.PendingAction == nil && s.PendingSpell == nil && len(s.PendingActionQueue) == 0 &&
		e.resolutionDepth == 0 && len(e.deathQueue) == 0 && len(e.deathTriggers) == 0 && e.activeFrame == nil && e.triggerBatch == nil
}

type planningCloner struct {
	cards  map[*CardInstance]*CardInstance
	visits map[*fieldLifetime]*fieldLifetime
}

func planningInts(m map[string]int) map[string]int {
	if m == nil {
		return nil
	}
	out := make(map[string]int, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}

func planningMap[V any](m map[string]V) map[string]V {
	if m == nil {
		return nil
	}
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (c *planningCloner) card(old *CardInstance) *CardInstance {
	if old == nil {
		return nil
	}
	if done := c.cards[old]; done != nil {
		return done
	}
	copied := *old
	out := &copied
	c.cards[old] = out
	out.Statuses = planningInts(old.Statuses)
	if out.Statuses == nil {
		out.Statuses = map[string]int{}
	}
	out.ElementsGainBonus, out.ElementsGainSet = planningInts(old.ElementsGainBonus), planningInts(old.ElementsGainSet)
	out.learnPayment, out.usePayment = planningInts(old.learnPayment), planningInts(old.usePayment)
	if old.Position != nil {
		p := *old.Position
		out.Position = &p
	}
	if old.arcaneOnenessReveal != nil {
		n := *old.arcaneOnenessReveal
		out.arcaneOnenessReveal = &n
	}
	out.AttachedBehaviors = append([]AttachedBehavior(nil), old.AttachedBehaviors...)
	out.BoundSkills, out.UnderCards = c.list(old.BoundSkills), c.list(old.UnderCards)
	out.copySource = c.card(old.copySource)
	out.fieldLife = c.visit(old.fieldLife)
	return out
}

func (c *planningCloner) visit(old *fieldLifetime) *fieldLifetime {
	if old == nil {
		return nil
	}
	if done := c.visits[old]; done != nil {
		return done
	}
	out := &fieldLifetime{}
	c.visits[old] = out
	out.card, out.departed = c.card(old.card), c.card(old.departed)
	return out
}

func (c *planningCloner) list(old []*CardInstance) []*CardInstance {
	if old == nil {
		return nil
	}
	out := make([]*CardInstance, len(old))
	for i, card := range old {
		out[i] = c.card(card)
	}
	return out
}

// PlanningClone deep-copies a quiescent engine; clones of one engine are identical.
func (e *Engine) PlanningClone(seed uint64) *Engine {
	c := &planningCloner{make(map[*CardInstance]*CardInstance, 128), map[*fieldLifetime]*fieldLifetime{}}
	old := e.State
	state := *old
	out := &Engine{planning: planningMemo{fast: e.planning.fast}, State: &state, manualOrder: e.manualOrder, triggerSequence: e.triggerSequence,
		revision: e.revision, decisionSequence: e.decisionSequence, randomSeed: e.randomSeed,
		objectSequence: e.objectSequence, actionSequence: e.actionSequence, frameSequence: e.frameSequence}
	if seed == 0 { // Deterministic, and never advances the parent's stream.
		mix := planningRNG{uint64(e.randomSeed) ^ e.revision<<20 ^ e.objectSequence}
		seed = mix.Uint64()
	}
	out.randomSeed = int64(seed)
	out.rng = rand.New(&planningRNG{seed})
	state.MulliganDone = append([]bool(nil), old.MulliganDone...)
	state.PendingActionQueue = nil
	state.Players = make([]*PlayerState, len(old.Players))
	for i, ps := range old.Players {
		p := *ps
		p.Hero = c.card(ps.Hero)
		for col := range ps.Units {
			for row := range ps.Units[col] {
				p.Units[col][row] = c.card(ps.Units[col][row])
				p.Terrain[col][row] = c.card(ps.Terrain[col][row])
			}
		}
		for j, card := range ps.Skills {
			if card != nil {
				p.Skills[j] = c.card(card)
			}
		}
		for j, card := range ps.Equipment {
			if card != nil {
				p.Equipment[j] = c.card(card)
			}
		}
		p.Hand, p.Deck, p.SkillPool = c.list(ps.Hand), c.list(ps.Deck), c.list(ps.SkillPool)
		p.Graveyard, p.Exile, p.ExtraDeck = c.list(ps.Graveyard), c.list(ps.Exile), c.list(ps.ExtraDeck)
		p.LastLowCostWaterSpell = c.card(ps.LastLowCostWaterSpell)
		p.Elements = planningInts(ps.Elements)
		p.SpellsCastThisTurn, p.SpellsCastByNumberThisTurn = planningInts(ps.SpellsCastThisTurn), planningInts(ps.SpellsCastByNumberThisTurn)
		p.DiscardAtTurnEnd, p.RevealedHand = planningMap(ps.DiscardAtTurnEnd), planningMap(ps.RevealedHand)
		p.DrawnTurn = planningInts(ps.DrawnTurn)
		if ps.LoadGainAtTurnEnd != nil {
			p.LoadGainAtTurnEnd = make(map[string]map[string]int, len(ps.LoadGainAtTurnEnd))
			for k, v := range ps.LoadGainAtTurnEnd {
				p.LoadGainAtTurnEnd[k] = planningInts(v)
			}
		}
		p.TempModifiers = append([]TemporaryModifier(nil), ps.TempModifiers...)
		for j := range p.TempModifiers {
			p.TempModifiers[j].targetVisit = c.visit(p.TempModifiers[j].targetVisit)
		}
		state.Players[i] = &p
	}
	return out
}
