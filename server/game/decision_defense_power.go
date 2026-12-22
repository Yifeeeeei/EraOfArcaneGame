package game

// Provide an authoritative public estimate when one-shot bonuses would make
// the separately displayed power of each defense source misleading.
func (e *Engine) decisionDefenseWithOneShotBonuses(enemy *PlayerState, budget map[string]int, strict int) *int {
	hasCharge := false
	for _, modifier := range enemy.TempModifiers {
		switch modifier.Type {
		case TempModSkillPowerBonus, TempModNextElementSpellPowerBonus, TempModNextTaggedSpellPowerBonus:
			hasCharge = hasCharge || modifier.RemainingUses > 0
		}
	}
	if !hasCharge {
		return nil
	}
	type source struct {
		card                *CardInstance
		main, boost         bool
		mainCost, boostCost map[string]int
	}
	var sources []source
	for _, card := range e.ruleSources(enemy) {
		if card == nil || card.Card == nil || !isCombatSpellCard(card.Card) {
			continue
		}
		main := e.validateSkillForPurpose(card, skillPurposeDefend) == nil
		boost := e.validateSkillForPurpose(card, skillPurposeDefenseBoost) == nil
		if main || boost {
			sources = append(sources, source{card, main, boost,
				e.effectiveSkillUseCostForPurpose(enemy, card, skillPurposeDefend),
				e.effectiveSkillUseCostForPurpose(enemy, card, skillPurposeDefenseBoost)})
		}
	}
	sources = sources[:min(10, len(sources))]
	best := 0
	var visit func(int, []*CardInstance, []*CardInstance, map[string]int)
	visit = func(index int, mains, boosts []*CardInstance, cost map[string]int) {
		if _, _, ok := e.calculatePaymentPlanFromAvailable(enemy, budget, strict, cost, e.playerHasLightWildcard(enemy)); !ok {
			return
		}
		if index == len(sources) {
			if len(mains) == 0 {
				return
			}
			for _, c := range boosts {
				if !canBoostMainSpells(c.Card, skillPurposeDefenseBoost, mains) {
					return
				}
			}
			bonuses := e.allocateSpellPowerBonuses(enemy.PlayerID, mains, boosts, skillPurposeDefend, skillPurposeDefenseBoost, false)
			power := 0
			for _, c := range mains {
				power += e.effectiveSkillPowerForPurposeWithData(enemy.PlayerID, c, mains[0], skillPurposeDefend, map[string]any{"stat": "power"}, bonuses)
			}
			for _, c := range boosts {
				power += e.effectiveSkillPowerForPurposeWithData(enemy.PlayerID, c, mains[0], skillPurposeDefenseBoost, map[string]any{"stat": "power"}, bonuses)
			}
			best = max(best, power)
			return
		}
		s := sources[index]
		visit(index+1, mains, boosts, cost)
		if s.main && len(mains) == 0 {
			visit(index+1, append(mains, s.card), boosts, mergeElementCosts(cost, s.mainCost))
		}
		if s.boost {
			visit(index+1, mains, append(boosts, s.card), mergeElementCosts(cost, s.boostCost))
		}
	}
	visit(0, nil, nil, nil)
	return &best
}
