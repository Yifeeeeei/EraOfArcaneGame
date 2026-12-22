package game

type Card3621105Intimidation struct{ AlwaysActive }

func (Card3621105Intimidation) ID() string { return "3621105" }

func (Card3621105Intimidation) Name() string { return "恐吓" }

func (Card3621105Intimidation) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	if ctx == nil || ctx.Engine == nil {
		return
	}
	bonus := min(enemyWeakenedSpellCount(ctx.Engine, ctx.PlayerID), 2)
	stats.PowerBonus += bonus
	stats.DamageBonus += bonus
}
