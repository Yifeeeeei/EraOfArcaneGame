package game

import (
	"eraofarcane/model"
)

type Card2221106FrostRobe struct{ AlwaysActive }

func (Card2221106FrostRobe) ID() string { return "2221106" }

func (Card2221106FrostRobe) Name() string { return "凛冰法袍" }

func (Card2221106FrostRobe) MatchesDamage(ctx *EffectContext, event DamageEvent) bool {
	return !ctx.Source.UltimateUsed && event.Kind == "spell" && event.IsEnemyDamage(ctx.PlayerID) && event.Target.Card != nil && event.Target.Card.Category == model.ElementWater
}

func (Card2221106FrostRobe) DamageScope() DamageScope { return DamageFriendly }

func (Card2221106FrostRobe) OnDamaged(ctx *EffectContext, event DamageEvent) error {
	if ctx.Source.UltimateUsed || event.Kind != "spell" || !event.IsEnemyDamage(ctx.PlayerID) || event.Target.Card.Category != model.ElementWater {
		return nil
	}
	frozen := 0
	for _, candidate := range ctx.Engine.enemyUnits(ctx.PlayerID, true, func(card *CardInstance) bool {
		return card != nil && card.Position != nil && ctx.Engine.isPositionInSpellRangeOn(ctx.PlayerID, card.OwnerID, card.Position.Col, card.Position.Row, false)
	}) {
		id, _ := candidate["instance_id"].(string)
		target := findEnemyCardCandidate(ctx.Engine, ctx.PlayerID, id, []map[string]any{candidate})
		if target != nil && ctx.Engine.addStatus(target, StatusFreeze, 1) {
			frozen++
		}
	}
	if frozen == 0 {
		return nil
	}
	ctx.Source.UltimateUsed = true
	ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
		"source": cardToInfo(ctx.Source),
		"effect": "frost_robe_freeze_enemies",
		"count":  frozen,
	}})
	return nil
}
