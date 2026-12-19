package game

type Card2621008SoulDevourScroll struct{ AlwaysActive }

func (Card2621008SoulDevourScroll) ID() string { return "2621008" }

func (Card2621008SoulDevourScroll) Name() string { return "魂噬卷轴" }

func (Card2621008SoulDevourScroll) OnSpellHit(ctx *EffectContext) error {
	if !isOwnSpellHit(ctx) {
		return nil
	}
	if ctx.Target != nil && ctx.Target.Card != nil && ctx.Target.Card.IsSkill() {
		return nil
	}
	ctx.Engine.promptWeakenDistribution(ctx, "soul_devour_weaken", 3)
	return nil
}
