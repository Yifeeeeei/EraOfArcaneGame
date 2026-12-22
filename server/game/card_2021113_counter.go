package game

func (Card2021113ArcaneBarrierScroll) CounterTriggers() []EffectTrigger {
	return []EffectTrigger{TriggerOnSpellHitBeforeDamage}
}

func (Card2021113ArcaneBarrierScroll) CanTriggerCounter(ctx *CounterContext) bool {
	return ctx.Event.Trigger == TriggerOnSpellHitBeforeDamage && ctx.EventIsEnemy() && ctx.Event.Card != nil && isCombatSpellCard(ctx.Event.Card.Card)
}
