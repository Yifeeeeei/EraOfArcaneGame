package game

// These projections cover consequences of allowing a public spell to hit.
// They neither dispatch effects nor spend protection, shields or limited uses.
type decisionHitAftermath interface {
	previewHit(*Engine, *SpellCast, int, []*CardInstance, map[*CardInstance]*DecisionImpact)
}

type decisionHitStatusObserver interface {
	previewObservedHitStatus(*CardInstance, *SpellCast) (string, int)
}

type decisionHitChoiceObserver interface {
	previewObservedHitChoice(*Engine, *CardInstance, *SpellCast, int, map[*CardInstance]*DecisionImpact)
}

func (e *Engine) addDecisionStatus(unit *CardInstance, impact *DecisionImpact, status string, amount int) {
	if amount <= 0 || e.negativeStatusIneffective(unit, status) {
		return
	}
	switch status {
	case StatusBurn:
		impact.Burn += amount
	case StatusStun:
		impact.Stun += amount
	case StatusFreeze:
		impact.Freeze += amount
	case StatusPetrify:
		impact.Petrify += amount
	}
}

func (e *Engine) decisionIncomingImpacts(spell *SpellCast, defender int, units []*CardInstance) []DecisionImpact {
	skill := spell.Skill
	ctx := &EffectContext{Engine: e, Source: skill, PlayerID: spell.AttackerID, OpponentID: defender,
		ExtraData: map[string]any{"target": spell.Target}}
	if len(units) > 0 {
		ctx.Target = units[0]
	}
	raw := max(0, skill.Card.Attack+skill.AttackBonus)
	if override, ok := globalRegistry.SpellDamage(skill.Card.Number, ctx); ok {
		raw = max(0, override)
	}
	raw = e.effectiveSpellDamage(spell.AttackerID, skill, raw, spell.BoostSkills, units)
	impacts := e.decisionSpellImpacts(spell.AttackerID, skill, raw, units, spell.BoostSkills...)
	byUnit := make(map[*CardInstance]*DecisionImpact)
	for i, n := 0, 0; i < len(units); i++ {
		unit := units[i]
		if unit == nil {
			continue
		}
		impact := impacts[n]
		n++
		if prior := byUnit[unit]; prior != nil {
			prior.Damage += impact.Damage
			prior.Burn += impact.Burn
			prior.Stun += impact.Stun
			prior.Freeze += impact.Freeze
			prior.Petrify += impact.Petrify
		} else {
			byUnit[unit] = &impact
		}
	}
	if behavior, ok := cardBehavior(skill).(decisionHitAftermath); ok {
		behavior.previewHit(e, spell, defender, units, byUnit)
	}
	for _, source := range e.getAllFieldCards(e.State.Players[spell.AttackerID]) {
		if e.hasEffectiveStatus(source, StatusPetrify) {
			continue
		}
		if observer, ok := cardBehavior(source).(decisionHitChoiceObserver); ok {
			observer.previewObservedHitChoice(e, source, spell, defender, byUnit)
		}
		behavior, ok := cardBehavior(source).(decisionHitStatusObserver)
		if !ok {
			continue
		}
		status, amount := behavior.previewObservedHitStatus(source, spell)
		for unit, impact := range byUnit {
			if impact.Damage < unit.CurrentLife {
				e.addDecisionStatus(unit, impact, status, amount)
			}
		}
	}
	for _, side := range e.State.Players {
		for _, source := range e.getAllFieldCards(side) {
			if sweep, ok := cardBehavior(source).(Card3321105SweepingWind); ok && sweep.HasActiveDamaged(source) && !e.hasEffectiveStatus(source, StatusPetrify) {
				for unit, impact := range byUnit {
					damage := impact.Damage + impact.EffectDamage
					if damage > 0 && unit.CurrentLife-damage == 1 {
						impact.Destroyed = true
					}
				}
			}
		}
	}
	impacts = impacts[:0]
	for _, unit := range e.getAllFieldCards(e.State.Players[defender]) {
		if impact := byUnit[unit]; impact != nil {
			impacts = append(impacts, *impact)
		}
	}
	return impacts
}

func (Card3121008FireBarrier) previewObservedHitStatus(source *CardInstance, spell *SpellCast) (string, int) {
	if !abilityDurationActive(source) {
		return "", 0
	}
	if isFireCombatSpell(spell.Skill) {
		return StatusBurn, 1
	}
	for _, boost := range spell.BoostSkills {
		if isFireCombatSpell(boost) {
			return StatusBurn, 1
		}
	}
	return "", 0
}

func (Card3221015Blizzard) previewObservedHitStatus(source *CardInstance, spell *SpellCast) (string, int) {
	if abilityDurationActive(source) && (spell.Skill.Card.Category == "水" || spell.Skill.Card.Category == "气") {
		return StatusFreeze, 1
	}
	return "", 0
}

func (Card4211003CrystalHeart) previewObservedHitStatus(source *CardInstance, _ *SpellCast) (string, int) {
	if source.Statuses["水晶心冻结法术"] > 0 {
		return StatusFreeze, 1
	}
	return "", 0
}

func (Card3211102DragonSnowfield) previewObservedHitChoice(e *Engine, source *CardInstance, spell *SpellCast, defender int, impacts map[*CardInstance]*DecisionImpact) {
	if !abilityDurationActive(source) || !isCombatSpellCard(spell.Skill.Card) || defender != e.opponentID(spell.AttackerID) {
		return
	}
	var chosen *CardInstance
	best := 0
	for _, column := range e.State.Players[defender].Units {
		for _, unit := range column {
			if unit == nil || unit.Position == nil || !e.IsInSpellRange(spell.AttackerID, unit.Position.Col, unit.Position.Row, false) ||
				e.negativeStatusIneffective(unit, StatusFreeze) || e.hasEffectiveStatus(unit, StatusFreeze) {
				continue
			}
			if hit := impacts[unit]; hit != nil && (hit.Destroyed || hit.Damage+hit.EffectDamage >= unit.CurrentLife) {
				continue
			}
			value := 4*totalElementCost(e.effectiveElementsGain(unit)) + max(0, effectiveCurrentAttack(unit))
			if unit.IsHorizontal {
				value *= 2
			}
			if value > best {
				chosen, best = unit, value
			}
		}
	}
	if chosen != nil {
		if impacts[chosen] == nil {
			impacts[chosen] = &DecisionImpact{InstanceID: chosen.InstanceID}
		}
		e.addDecisionStatus(chosen, impacts[chosen], StatusFreeze, 1)
	}
}

func (Card3111101FlameInferno) previewHit(e *Engine, spell *SpellCast, _ int, _ []*CardInstance, impacts map[*CardInstance]*DecisionImpact) {
	for unit, impact := range impacts {
		e.addDecisionStatus(unit, impact, StatusBurn, flameInfernoBurn(spell.TotalPower, 0))
	}
}

func (Card3621106RedMoonDevour) previewHit(_ *Engine, spell *SpellCast, _ int, _ []*CardInstance, impacts map[*CardInstance]*DecisionImpact) {
	for unit, impact := range impacts {
		impact.Destroyed = unit.OwnerID != spell.AttackerID && unit.Card.IsCompanion()
	}
}

func (Card3421105AgingTouch) previewHit(_ *Engine, _ *SpellCast, _ int, units []*CardInstance, impacts map[*CardInstance]*DecisionImpact) {
	if len(units) > 0 && units[0].Card.IsCompanion() {
		impacts[units[0]].LoadLoss = totalElementCost(dragonBloodTreantReducibleLoad(units[0]))
	}
}
