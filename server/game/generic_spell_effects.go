package game

func (e *Engine) applyGenericElementGain(playerID int, skill *CardInstance) {
	if skill == nil || skill.Card == nil {
		return
	}
	behavior, ok := globalRegistry.GetBehavior(skill.Card.Number).(SpellElementGainBehavior)
	if !ok || !behavior.HasActiveSpellElementGain(skill) {
		return
	}
	ctx := &EffectContext{Engine: e, Source: skill, PlayerID: playerID, OpponentID: e.opponentID(playerID)}
	gains := behavior.SpellElementGains(ctx)
	ps := e.State.Players[playerID]
	for elem, amount := range gains {
		if amount <= 0 {
			continue
		}
		ps.Elements[elem] += amount
		e.emit(GameEvent{
			Type:   "effect_trigger",
			Player: -1,
			Data: map[string]any{
				"source":  cardToInfo(skill),
				"effect":  "gain_element",
				"element": elem,
				"amount":  amount,
			},
		})
	}
}

// explicitSpellHitStatuses is a pure query shared by resolution and decision
// previews. Reading a spell's printed/instance hit effect never applies it.
func (e *Engine) explicitSpellHitStatuses(skill *CardInstance, target *CardInstance) map[string]int {
	if skill == nil || skill.Card == nil || target == nil {
		return nil
	}
	behavior, ok := globalRegistry.GetBehavior(skill.Card.Number).(SpellHitStatusBehavior)
	statuses := traitsForCardNumber(skill.Card.Number).statuses
	if ok && behavior.HasActiveSpellHitStatus(skill) {
		ctx := &EffectContext{Engine: e, Source: skill, Target: target, PlayerID: skill.OwnerID, OpponentID: e.opponentID(skill.OwnerID)}
		statuses = behavior.SpellHitStatuses(ctx)
	}
	return statuses
}

func (e *Engine) applyExplicitSpellHitStatuses(skill *CardInstance, target *CardInstance) {
	for status, amount := range e.explicitSpellHitStatuses(skill, target) {
		if amount <= 0 {
			continue
		}
		if !e.addStatus(target, status, amount) {
			continue
		}
		e.emit(GameEvent{
			Type:   "effect_trigger",
			Player: -1,
			Data: map[string]any{
				"source": cardToInfo(skill),
				"effect": "apply_status",
				"status": status,
				"amount": amount,
				"target": cardToInfo(target),
			},
		})
	}
}

func (e *Engine) genericSpellBonus(playerID int, skill *CardInstance, bonusKind string) int {
	return 0
}
