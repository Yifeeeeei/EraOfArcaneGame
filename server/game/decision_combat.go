package game

func (e *Engine) decisionSpellTargets(ps *PlayerState, skill *CardInstance, owner int, scrollCost map[string]int, considerBuff bool) []DecisionTarget {
	if !ps.dreamWaterChallenge {
		return e.decisionSpellTargetsInArea(ps, skill, owner, scrollCost, considerBuff, "")
	}
	areas := e.spellAreaChoices(skill)
	if len(areas) == 0 {
		return e.decisionSpellTargetsInArea(ps, skill, owner, scrollCost, considerBuff, "")
	}
	var targets []DecisionTarget
	for _, area := range areas {
		targets = append(targets, e.decisionSpellTargetsInArea(ps, skill, owner, scrollCost, considerBuff, area)...)
	}
	return targets
}

func (e *Engine) decisionSpellTargetsInArea(ps *PlayerState, skill *CardInstance, owner int, scrollCost map[string]int, considerBuff bool, area SpellArea) []DecisionTarget {
	player := ps.PlayerID
	own := owner == player
	var targets []DecisionTarget
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			unit := e.State.Players[owner].Units[col][row]
			target := SpellTarget{Type: "unit", Position: Position{Col: col, Row: row}, Area: area}
			if unit == nil && e.spellAreaForTarget(skill, target) == SpellAreaSingle && e.destructibleTerrainAt(owner, target.Position) == nil {
				continue
			}
			if own || e.isTeamGame() {
				target.OwnerID = &owner
			}
			if e.validateSpellTarget(player, skill, target) != nil {
				continue
			}
			cost := scrollCost
			if !isSpellScrollCard(skill.Card) {
				cost = e.effectiveSkillUseCostForPurposeWithData(ps, skill, skillPurposeAttack, map[string]any{"spell_target": target, "spell_target_unit": unit})
			}
			var instanceID string
			if unit != nil {
				instanceID = unit.InstanceID
			}
			for _, variant := range e.decisionTargetVariants(player, skill, target) {
				attack := skill.Card.Attack + skill.AttackBonus
				affected := e.spellAffectedUnits(owner, skill, variant)
				base := DecisionTarget{
					Type: "unit", Position: variant.Position, Area: variant.Area, AreaOrigin: variant.AreaOrigin, InstanceID: instanceID, Cost: cost,
					Power:  e.effectiveSpellPower(player, skill, nil, variant),
					Damage: e.spellHitAttack(player, owner, skill, variant, nil, affected),
				}
				base.Impacts = e.decisionSpellImpacts(player, skill, base.Damage, affected)
				if considerBuff {
					damage := e.effectiveSpellDamage(player, skill, max(0, attack+1), nil, affected)
					base.StrongerImpacts = e.decisionSpellImpacts(player, skill, damage, affected)
				}
				targets = append(targets, e.withDecisionTerrainHits(player, owner, skill, variant, base, considerBuff))
				if own || !(spellOffersExtraTarget(skill) || e.hasNextDriveSpellExtraTarget(ps, skill)) {
					continue
				}
				for _, extra := range e.getAllFieldCards(e.State.Players[owner]) {
					if extra.Position == nil {
						continue
					}
					t := SpellTarget{Type: "unit", Position: *extra.Position, OwnerID: variant.OwnerID}
					if e.validateSpellExtraTargetForSkill(player, skill, variant, t, e.skillHasPierce(player, skill)) != nil {
						continue
					}
					expanded := base
					expanded.ExtraTarget = extra.Position
					expanded.Power = e.effectiveSpellPower(player, skill, nil, variant, t)
					group := e.spellHitUnits(player, owner, skill, variant, []SpellTarget{t})
					expanded.Damage = e.spellHitAttack(player, owner, skill, variant, nil, group)
					expanded.Impacts = e.decisionSpellImpacts(player, skill, expanded.Damage, group)
					if considerBuff {
						damage := e.effectiveSpellDamage(player, skill, max(0, attack+1), nil, group)
						expanded.StrongerImpacts = e.decisionSpellImpacts(player, skill, damage, group)
					}
					targets = append(targets, e.withDecisionTerrainHits(player, owner, skill, variant, expanded, considerBuff))
				}
			}
		}
	}
	return targets
}

func (e *Engine) withDecisionTerrainHits(player, owner int, skill *CardInstance, target SpellTarget, choice DecisionTarget, considerBuff bool) DecisionTarget {
	if e.State.Players[owner].Terrain == ([3][3]*CardInstance{}) {
		return choice
	}
	var extras []SpellTarget
	if choice.ExtraTarget != nil {
		extras = []SpellTarget{{Type: "unit", Position: *choice.ExtraTarget, OwnerID: &owner}}
	}
	for _, hit := range e.spellTerrainImpacts(player, owner, skill, target, extras) {
		if len(choice.Impacts) == 0 {
			choice.Damage = 0
		}
		impact := DecisionImpact{InstanceID: hit.card.InstanceID, Destroyed: true}
		choice.Impacts = append(choice.Impacts, impact)
		if considerBuff {
			choice.StrongerImpacts = append(choice.StrongerImpacts, impact)
		}
	}
	return choice
}

func (e *Engine) decisionTargetVariants(player int, skill *CardInstance, target SpellTarget) []SpellTarget {
	if e.spellAreaForTarget(skill, target) != SpellAreaSquare {
		return []SpellTarget{target}
	}
	var targets []SpellTarget
	for _, square := range e.occupiedSquares(e.targetBoard(player, target), skill, target) {
		if e.validateSpellTarget(player, skill, square) == nil {
			targets = append(targets, square)
		}
	}
	return targets
}

// This preview queries public, active reductions without committing their
// consumption. It does not predict optional counters, hidden cards or choices.
func (e *Engine) decisionSpellImpacts(player int, skill *CardInstance, raw int, units []*CardInstance, boosts ...*CardInstance) []DecisionImpact {
	var result []DecisionImpact
	for _, unit := range units {
		if unit == nil {
			continue
		}
		damage := raw
		area := len(units) > 1
		// Area resolution spends the player's shield once, before any unit's
		// damage adjustments. Single-target resolution adjusts first.
		if area && e.isEnemy(player, unit.OwnerID) {
			damage = max(0, damage-e.State.Players[unit.OwnerID].Shield)
		}
		data := (DamageRequest{Source: skill, Target: unit, Amount: damage, Kind: "spell", Element: skill.Card.Category, Spell: skill.Card, SkipPlayerShield: area}).triggerData()
		data["damage"] = damage
		ctx := &EffectContext{Engine: e, Source: unit, Target: unit, PlayerID: unit.OwnerID, OpponentID: e.opponentID(unit.OwnerID), ExtraData: data}
		prevented := e.temporaryDamageAndNegativeImmunityActive(unit) || unit.Statuses[scatterAwayUntilPlayerStartStatus] > 0
		if h, ok := cardBehavior(unit).(DamagePreventionBehavior); ok && h.HasActiveDamagePrevention(unit) && h.PreventsDamage(ctx) {
			prevented = true
		}
		if e.fieldDamagePreventionSource(unit, unit.OwnerID, data) != nil {
			prevented = true
		}
		if prevented || damage <= 0 {
			damage = 0
		} else {
			event := damageEventFromContext(ctx)
			event.Amount = damage
			damage = e.adjustedDamage(event)
			data["damage"] = damage
			if unit.Statuses[sturdyScrollShieldUntilStatus] >= e.State.TurnNumber {
				damage = max(0, damage-unit.Statuses[sturdyScrollShieldStatus])
			}
			if !area && player != unit.OwnerID {
				damage = max(0, damage-e.State.Players[unit.OwnerID].Shield)
			}
			damage = e.planDamageModifiers(unit, damage, unit.OwnerID, data).Amount
			if damage >= unit.CurrentLife && (e.lightShelterActive(unit) || unit.Statuses["防止致命"] > 0 && unit.Statuses[lightShelterUntilStatus] == 0) {
				damage = 0
			}
		}
		impact := DecisionImpact{InstanceID: unit.InstanceID, Damage: damage}
		for status, amount := range e.decisionSpellHitStatuses(skill, unit, boosts...) {
			e.addDecisionStatus(unit, &impact, status, amount)
		}
		result = append(result, impact)
	}
	return result
}

func (e *Engine) decisionSpellHitStatuses(skill, target *CardInstance, boosts ...*CardInstance) map[string]int {
	statuses := e.spellHitStatuses(skill, target, boosts...)
	for _, modifier := range e.temporarySpellHitModifiers(skill.OwnerID, skill) {
		if modifier.Status == StatusWeaken {
			continue // The caster chooses a spell after the hit, not a unit.
		}
		statuses[modifier.Status] += max(1, modifier.Amount)
	}
	return statuses
}

func (e *Engine) decisionHasAura(card *CardInstance) bool {
	if card == nil || card.IsSetCounter || e.hasEffectiveStatus(card, StatusPetrify) {
		return false
	}
	h := cardBehavior(card)
	if m, ok := h.(SpellStatModifier); ok && m.HasActiveSpellStatModifier(card) {
		return true
	}
	if m, ok := h.(SkillUseCostModifier); ok && m.HasActiveSkillUseCostModifier(card) {
		return true
	}
	if m, ok := h.(FieldDamagePreventionBehavior); ok && m.HasActiveFieldDamagePrevention(card) {
		return true
	}
	if m, ok := h.(SlotGrantBehavior); ok && m.HasActiveSlotGrant(card) {
		return true
	}
	return false
}
