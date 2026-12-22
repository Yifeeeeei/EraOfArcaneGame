package game

import "eraofarcane/model"

func (e *Engine) recordSpellCast(playerID int, skill *CardInstance) {
	e.recordSpellUse(playerID, skill, true)
}

func (e *Engine) recordSpellUse(playerID int, skill *CardInstance, main bool) {
	if e == nil || skill == nil || skill.Card == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return
	}
	ps := e.State.Players[playerID]
	if ps == nil {
		return
	}
	if ps.SpellsCastThisTurn == nil {
		ps.SpellsCastThisTurn = make(map[string]int)
	}
	if ps.SpellsCastByNumberThisTurn == nil {
		ps.SpellsCastByNumberThisTurn = make(map[string]int)
	}
	ps.SpellsCastThisTurn[skill.Card.Category]++
	ps.SpellsCastByNumberThisTurn[skill.Card.Number]++
	// Water Mirror explicitly remembers only the main spell in a boosted cast.
	if main && skill.Card.Category == model.ElementWater && isCombatSpellCard(skill.Card) && spellUsePaymentTotal(skill) < 3 {
		ps.LastLowCostWaterSpell = e.cloneVirtualSpell(skill, playerID, e.State.TurnNumber)
	}
}

func clearSpellCastTracking(ps *PlayerState) {
	if ps == nil {
		return
	}
	ps.SpellsCastThisTurn = make(map[string]int)
	ps.SpellsCastByNumberThisTurn = make(map[string]int)
	ps.SpellAttacksThisTurn = 0
}

func (e *Engine) recordSpellHitStats(playerID int, targetCount, damage int) {
	if e == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return
	}
	ps := e.State.Players[playerID]
	if ps == nil {
		return
	}
	ps.SpellHitsThisTurn++
	ps.SpellHitTargetsThisTurn += max(targetCount, 0)
	ps.SpellDamageThisTurn += max(damage, 0)
}

func rollSpellHitTracking(ps *PlayerState) {
	if ps == nil {
		return
	}
	ps.SpellHitsLastTurn = ps.SpellHitsThisTurn
	ps.SpellHitTargetsLastTurn = ps.SpellHitTargetsThisTurn
	ps.SpellDamageLastTurn = ps.SpellDamageThisTurn
	ps.SpellHitsThisTurn = 0
	ps.SpellHitTargetsThisTurn = 0
	ps.SpellDamageThisTurn = 0
}

func spellCastByNumberThisTurn(ps *PlayerState, number string) int {
	if ps == nil || ps.SpellsCastByNumberThisTurn == nil || number == "" {
		return 0
	}
	return ps.SpellsCastByNumberThisTurn[number]
}

// The replay counters include sorceries cast through the same pipeline. Only
// combat spells (including defense and boosts) power effects that say 法术.
func combatSpellUsesThisTurn(ps *PlayerState, element string) int {
	count := ps.SpellsCastThisTurn[element]
	for number, uses := range ps.SpellsCastByNumberThisTurn {
		if card := getCardDB()[number]; card != nil && card.Category == element && isSorcerySkill(card) {
			count -= uses
		}
	}
	return max(count, 0)
}

func totalSpellsCastThisTurn(ps *PlayerState) int {
	if ps == nil || ps.SpellsCastThisTurn == nil {
		return 0
	}
	total := 0
	for _, count := range ps.SpellsCastThisTurn {
		total += count
	}
	return total
}

func (e *Engine) recordSpellAttack(playerID int, skill *CardInstance) {
	e.recordSpellCast(playerID, skill)
	if skill != nil && isCombatSpellCard(skill.Card) {
		e.State.Players[playerID].SpellAttacksThisTurn++
	}
}
