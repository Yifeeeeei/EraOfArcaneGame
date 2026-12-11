package game

type Card2001102JiuxiaoMark struct{ AlwaysActive }

func (Card2001102JiuxiaoMark) ID() string   { return jiuxiaoMarkNumber }
func (Card2001102JiuxiaoMark) Name() string { return "九霄印记" }

func (Card2001102JiuxiaoMark) OnSelfDiscard(ctx *EffectContext) {
	if hero := ctx.Engine.playerHeroCard(ctx.PlayerID); hero != nil {
		ctx.DealDamage(hero, 2)
	}
}
