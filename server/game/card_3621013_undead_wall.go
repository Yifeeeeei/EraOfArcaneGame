package game

type Card3621013UndeadWall struct{ AlwaysActive }

func (Card3621013UndeadWall) ID() string { return "3621013" }

func (Card3621013UndeadWall) Name() string { return "亡灵护壁" }

func (Card3621013UndeadWall) BoardAuraActive(ctx *EffectContext) bool {
	return ctx.Engine.State.Players[ctx.PlayerID].hasRecentFriendlyDeath(ctx.Engine.turnOrdinal())
}

func (p *PlayerState) hasRecentFriendlyDeath(turn int) bool {
	return p.lastFriendlyDeathTurn > 0 && (p.lastFriendlyDeathTurn == turn || p.lastFriendlyDeathTurn == turn-1)
}

func (Card3621013UndeadWall) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	if ctx.Engine.State.Players[ctx.PlayerID].hasRecentFriendlyDeath(ctx.Engine.turnOrdinal()) {
		stats.PowerBonus += 2
	}
}
