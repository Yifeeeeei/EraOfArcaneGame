package game

import (
	"maps"
	"slices"
)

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

type SpellBoostHitStatusBehavior interface {
	HasActiveSpellHitStatus(*CardInstance) bool
	BoostHitStatuses(spell *CardInstance) map[string]int
}

func (e *Engine) spellHitStatuses(skill, target *CardInstance, boosts ...*CardInstance) map[string]int {
	statuses := make(map[string]int)
	maps.Copy(statuses, e.explicitSpellHitStatuses(skill, target))
	for _, boost := range boosts {
		if b, ok := cardBehavior(boost).(SpellBoostHitStatusBehavior); ok && boost != skill && !e.hasEffectiveStatus(boost, StatusPetrify) && b.HasActiveSpellHitStatus(boost) {
			for status, amount := range b.BoostHitStatuses(skill) {
				statuses[status] += amount
			}
		}
	}
	return statuses
}

func (e *Engine) applyExplicitSpellHitStatuses(skill *CardInstance, target *CardInstance, boosts ...*CardInstance) {
	statuses := e.spellHitStatuses(skill, target, boosts...)
	for _, status := range slices.Sorted(maps.Keys(statuses)) {
		e.applySpellHitStatus(-1, skill, target, status, statuses[status])
	}
}

func (e *Engine) applySpellHitStatus(viewer int, skill, target *CardInstance, status string, amount int) {
	if !e.addStatus(target, status, amount) {
		return
	}
	e.emit(GameEvent{
		Type:   "effect_trigger",
		Player: viewer,
		Data: map[string]any{
			"source": cardToInfo(skill),
			"effect": "apply_status",
			"status": status,
			"amount": amount,
			"target": cardToInfo(target),
		},
	})
}

func (e *Engine) genericSpellBonus(playerID int, skill *CardInstance, bonusKind string) int {
	return 0
}
