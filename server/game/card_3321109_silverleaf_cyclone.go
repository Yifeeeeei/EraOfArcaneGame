package game

type Card3321109SilverleafCyclone struct{ AlwaysActive }

func (Card3321109SilverleafCyclone) ID() string { return "3321109" }

func (Card3321109SilverleafCyclone) Name() string { return "银叶旋风" }

func (Card3321109SilverleafCyclone) BoardAuraActive(ctx *EffectContext) bool {
	return ctx.Engine.State.CardEnteredGraveyardThisTurn
}

func (b Card3321109SilverleafCyclone) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	b.PowerAfterScrolls(ctx, stats, 0)
}

func (Card3321109SilverleafCyclone) PowerAfterScrolls(ctx *EffectContext, stats *SpellStats, spent int) {
	if ctx == nil || ctx.Engine == nil || (spent == 0 && !ctx.Engine.State.CardEnteredGraveyardThisTurn) {
		return
	}
	stats.PowerBonus = 6
}

var _ IntrinsicSpellStatModifier = Card3321109SilverleafCyclone{}
