package game

type Card3321102KillingWind struct{ AlwaysActive }

func (Card3321102KillingWind) ID() string { return "3321102" }

func (Card3321102KillingWind) Name() string { return "肃杀之风" }

func (b Card3321102KillingWind) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	if ctx == nil || ctx.Engine == nil {
		return
	}
	b.PowerAfterScrolls(ctx, stats, 0)
}

func (Card3321102KillingWind) PowerAfterScrolls(ctx *EffectContext, stats *SpellStats, spent int) {
	ownHand := len(ctx.Engine.State.Players[ctx.PlayerID].Hand) - spent
	enemyHand := len(ctx.Engine.State.Players[ctx.OpponentID].Hand)
	stats.PowerBonus += abs(ownHand - enemyHand)
}
