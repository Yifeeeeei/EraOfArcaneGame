package game

type Card4411101EmeraldBaron struct{ AlwaysActive }

func (Card4411101EmeraldBaron) ID() string   { return "4411101" }
func (Card4411101EmeraldBaron) Name() string { return "翡翠男爵 杰德 拜利兰" }

func (b Card4411101EmeraldBaron) BoardAuraActive(ctx *EffectContext) bool {
	return b.PreventsShieldDecay(ctx.Source, ctx.Engine.State.Players[ctx.PlayerID].Shield)
}

func (Card4411101EmeraldBaron) PreventsShieldDecay(_ *CardInstance, shield int) bool {
	return shield < 3
}
