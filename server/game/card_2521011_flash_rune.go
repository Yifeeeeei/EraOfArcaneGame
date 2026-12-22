package game

func (Card2521011FlashRune) CounterTriggers() []EffectTrigger {
	return []EffectTrigger{TriggerOnSpellCast}
}

func (Card2521011FlashRune) CanTriggerCounter(ctx *CounterContext) bool {
	return ctx.Event.Trigger == TriggerOnSpellCast && ctx.EventIsEnemy() &&
		ctx.Event.Card != nil && ctx.Event.Card.Card != nil && ctx.Event.Card.Card.IsSkill()
}

type Card2521011FlashRune struct{ AlwaysActive }

func (Card2521011FlashRune) ID() string { return "2521011" }

func (Card2521011FlashRune) Name() string { return "闪光符文" }

func (Card2521011FlashRune) OnSpellCast(ctx *EffectContext) error {
	if !isEnemySpellCast(ctx) || ctx.Target == nil || !ctx.Target.Card.IsSkill() {
		return nil
	}
	for _, unit := range ctx.Engine.enemyFrontRowUnits(ctx.PlayerID) {
		if !ctx.Engine.addStatus(unit, StatusStun, 1) {
			continue
		}
		ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
			"source": cardToInfo(ctx.Source),
			"target": cardToInfo(unit),
			"effect": "apply_status",
			"status": StatusStun,
			"amount": 1,
		}})
	}
	return nil
}
