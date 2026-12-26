package game

// PlanningDefensePrice is what a defence takes from our next turn: cards tapped
// for it stay tapped until that turn ends, and so do the spells.
type PlanningDefensePrice struct {
	Power, Need int
	Load        int // elements the tapped cards would have given, and their attack
	Spells      int // energy cost of the spells used up
	Cards       int // spells and scrolls used
	Scrolls     int
	Names       string
}

// Cheaper is true when p gives up nothing more than q and something less.
func (p PlanningDefensePrice) Cheaper(q PlanningDefensePrice) bool {
	return p.Load <= q.Load && p.Spells <= q.Spells && p.Cards <= q.Cards && p.Scrolls <= q.Scrolls &&
		(p.Load < q.Load || p.Spells < q.Spells || p.Cards < q.Cards || p.Scrolls < q.Scrolls)
}

// PlanningDefensePrice returns false when m is not a defence.
func (e *Engine) PlanningDefensePrice(player int, m PlanningMove) (p PlanningDefensePrice, ok bool) {
	if len(m.Steps) != 1 || m.Steps[0].Action != "defend" || e.State.PendingSpell == nil {
		return p, false
	}
	ps, d := e.State.Players[player], m.Steps[0].Data
	p.Need = e.requiredDefensePowerForSpell(e.State.PendingSpell.Skill, e.State.PendingSpell.TotalPower)
	find := func(id any) *CardInstance {
		for _, zone := range [][]*CardInstance{e.ruleSources(ps), ps.Hand} {
			for _, c := range zone {
				if c != nil && c.InstanceID == id {
					return c
				}
			}
		}
		return nil
	}
	list := func(key string) (out []*CardInstance) {
		ids, _ := d[key].([]any)
		for _, id := range ids {
			if c := find(id); c != nil {
				out = append(out, c)
			}
		}
		return
	}
	mains := append(list("skill_ids"), list("scroll_ids")...)
	if len(mains) == 0 {
		return p, false
	}
	count := func(c *CardInstance, purpose skillPurpose) {
		p.Cards++
		p.Names += c.Card.Name + " "
		if isSpellScrollCard(c.Card) {
			p.Scrolls++
			p.Spells += planningSum(e.effectiveCardPlayCost(ps, c))
		} else {
			p.Spells += planningSum(e.effectiveSkillUseCostForPurpose(ps, c, purpose))
		}
		p.Power += e.effectiveSkillPowerForPurposeWithData(player, c, mains[0], purpose, map[string]any{"stat": "power"})
	}
	for _, c := range mains {
		count(c, skillPurposeDefend)
	}
	for _, c := range list("boost_ids") {
		count(c, skillPurposeDefenseBoost)
	}
	for _, c := range list("overexert_ids") {
		p.Load += planningSum(e.effectiveElementsGain(c)) + max(0, effectiveCurrentAttack(c))
	}
	return p, true
}
