package game

type Card3421111VineRootPalace struct{ AlwaysActive }

func (Card3421111VineRootPalace) ID() string   { return "3421111" }
func (Card3421111VineRootPalace) Name() string { return "藤须地宫" }

func (Card3421111VineRootPalace) BoardAuraActive(ctx *EffectContext) bool {
	return ctx.Engine.State.Players[ctx.PlayerID].Shield > 0
}

func (Card3421111VineRootPalace) IsDefenseOnlySkill() bool { return true }

func (Card3421111VineRootPalace) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	if ctx.Engine.State.Players[ctx.PlayerID].Shield > 0 {
		stats.PowerBonus += 2
	}
}
