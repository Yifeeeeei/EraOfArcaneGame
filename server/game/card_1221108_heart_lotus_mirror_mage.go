package game

type Card1221108HeartLotusMirrorMage struct{ AlwaysActive }

func (Card1221108HeartLotusMirrorMage) ID() string { return "1221108" }

func (Card1221108HeartLotusMirrorMage) Name() string { return "心莲镜魔师" }

func (Card1221108HeartLotusMirrorMage) MatchesSpellCast(ctx *EffectContext) bool {
	return ctx.Target != nil && ctx.Target.Card != nil && isFriendlySpellCast(ctx) && hasCardTag(ctx.Target.Card, "创造") && triggeredTurnAvailable(ctx.Source)
}

func (Card1221108HeartLotusMirrorMage) OnSpellCast(ctx *EffectContext) error {
	if ctx.Target != nil && ctx.Target.Card != nil && isFriendlySpellCast(ctx) &&
		hasCardTag(ctx.Target.Card, "创造") && useTriggeredTurn(ctx.Source) {
		promptWaterDivination(ctx.Engine, ctx.PlayerID, ctx.Source)
	}
	return nil
}
