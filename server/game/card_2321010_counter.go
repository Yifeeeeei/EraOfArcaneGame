package game

func (Card2321010IllusionScroll) CounterTriggers() []EffectTrigger {
	return []EffectTrigger{TriggerOnSpellCast}
}

func (Card2321010IllusionScroll) CanTriggerCounter(ctx *CounterContext) bool {
	pending := ctx.Engine.State.PendingSpell
	return ctx.Event.Trigger == TriggerOnSpellCast && ctx.EventIsEnemy() &&
		!ctx.Event.BoostUse && (ctx.Event.Purpose == "" || ctx.Event.Purpose == skillPurposeAttack) &&
		ctx.Event.Card != nil && isCombatSpellCard(ctx.Event.Card.Card) &&
		pending != nil && pending.Skill == ctx.Event.Card && pending.AttackerID == ctx.Event.PlayerID
}

type Card2321010IllusionScroll struct{ AlwaysActive }

func (Card2321010IllusionScroll) ID() string { return "2321010" }

func (Card2321010IllusionScroll) Name() string { return "幻术卷轴" }

func (Card2321010IllusionScroll) OnUseItem(ctx *EffectContext) error {
	ctx.Engine.startIllusionScrollRearrange(ctx.PlayerID, ctx.Source, ctx.ExtraData)
	return nil
}
