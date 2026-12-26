package game

// PlanningFeatureCount is the length of PlanningFeatures.
const planningSideFeatures = 31
const PlanningFeatureCount = 2*planningSideFeatures + 2

func (e *Engine) planningSideVector(out []float32, player int) {
	ps := e.State.Players[player]
	hero := ps.Hero
	if hero == nil {
		return
	}
	burn := 0
	if e.hasEffectiveStatus(hero, StatusBurn) {
		burn = hero.Statuses[StatusBurn]
	}
	life := max(0, hero.CurrentLife-burn)
	set := func(i int, v float64) { out[i] = float32(v) }
	add := func(i int, v float64) { out[i] += float32(v) }
	flag := func(i int, ok bool) {
		if ok {
			out[i] = 1
		}
	}
	set(0, float64(min(life, 20))/10)
	flag(1, life <= 1)
	flag(2, life <= 2)
	flag(3, life <= 4)
	set(4, float64(min(ps.Shield, 10))/5)
	set(5, float64(len(ps.Hand))/5)
	set(6, float64(len(ps.Deck))/30)
	set(7, float64(planningSum(ps.Elements)+ps.StrictArcane)/5)
	power, second := 0, 0
	front := ps.GetFrontRow()
	for _, c := range e.ruleSources(ps) {
		if c.Card.IsSkill() {
			add(8, 0.2)
			p, a := e.currentSpellPower(c), max(0, c.Card.Attack+c.AttackBonus)
			held := c.Statuses[StatusCooldown] > 0 || c.Statuses[StatusFreeze] > 0
			if held {
				add(9, 0.2)
			}
			add(10, float64(p)/10)
			add(11, float64(a)/5)
			if !c.IsHorizontal && !held {
				add(12, float64(p)/10)
				add(13, float64(a)/5)
				if p > power {
					power, second = p, power
				} else if p > second {
					second = p
				}
			}
			continue
		}
		gain := float64(planningSum(e.effectiveElementsGain(c)))
		add(14, gain/10)
		if !c.IsHorizontal {
			add(15, gain/10)
		}
		if c.Statuses[StatusStun] > 0 || c.Statuses[StatusFreeze] > 0 || c.Statuses[StatusPetrify] > 0 {
			add(16, gain/5)
		}
		switch {
		case c.IsSetCounter:
			add(17, 1)
		case c.Card.IsHero():
			add(18, float64(max(0, effectiveCurrentAttack(c)))/3)
			flag(29, c.IsHorizontal)
		case c.Card.IsCompanion():
			add(19, 0.2)
			add(20, float64(min(max(c.CurrentLife, 0), 10))/10)
			atk := float64(max(0, effectiveCurrentAttack(c)))
			add(21, atk/5)
			if c.Position != nil && c.Position.Row == front {
				add(22, atk/5)
				add(30, 0.33)
			}
			if c.CurrentLife <= 1 {
				add(23, 0.2)
			}
		default:
			add(24, 0.2)
			add(25, float64(planningSum(c.Card.ElementsCost))/10)
		}
	}
	set(26, float64(power)/10)
	set(27, float64(second)/10)
	set(28, float64(len(ps.Graveyard))/20)
}

// PlanningFeatures describes the public balance of the board from one side.
func (e *Engine) PlanningFeatures(me int) []float32 {
	out := make([]float32, PlanningFeatureCount)
	e.planningSideVector(out[:planningSideFeatures], me)
	e.planningSideVector(out[planningSideFeatures:2*planningSideFeatures], 1-me)
	if e.State.CurrentTurn == me {
		out[2*planningSideFeatures] = 1
	}
	out[2*planningSideFeatures+1] = float32(min(e.State.TurnNumber, 30)) / 10
	return out
}

// PlanningCards counts a deck's own cards: in play or learned, then in hand.
func (e *Engine) PlanningCards(me int, ids []string) []float32 {
	out := make([]float32, 2*len(ids))
	ps := e.State.Players[me]
	count := func(offset int, list []*CardInstance) {
		for _, c := range list {
			if c == nil || c.Card == nil {
				continue
			}
			for i, id := range ids {
				if c.Card.Number == id {
					out[offset+i] += 0.5
					break
				}
			}
		}
	}
	count(0, e.ruleSources(ps))
	count(len(ids), ps.Hand)
	return out
}
