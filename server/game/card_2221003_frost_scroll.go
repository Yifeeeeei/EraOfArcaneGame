package game

type Card2221003FrostScroll struct{ AlwaysActive }

func (Card2221003FrostScroll) ID() string   { return "2221003" }
func (Card2221003FrostScroll) Name() string { return "冰封卷轴" }

func (Card2221003FrostScroll) OnUseItem(ctx *EffectContext) error {
	for _, unit := range ctx.Engine.enemyFrontRowUnits(ctx.PlayerID) {
		if ctx.Engine.acceptsCardEffect(ctx.Source, unit) {
			ctx.Engine.applyExplicitSpellHitStatuses(ctx.Source, unit)
		}
	}
	return nil
}
