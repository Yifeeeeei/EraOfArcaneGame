package game

type Card2021101LostSilverleaf struct{ AlwaysActive }

func (Card2021101LostSilverleaf) ID() string { return "2021101" }

func (Card2021101LostSilverleaf) Name() string { return "失落的银叶花" }

func (Card2021101LostSilverleaf) OnUseItem(ctx *EffectContext) error {
	e := ctx.Engine
	e.runResolution("lost silverleaf", func() {
		e.drawCards(ctx.PlayerID, 2)
	}, func() {
		candidates := e.friendlyHandCards(ctx.PlayerID, nil)
		e.SetPendingAction(ctx.PlayerID, "lost_silverleaf_discard",
			"失落的银叶花:弃1张手牌", candidates, 1, 1,
			func(selected []string) {
				e.discardFriendlyCandidate(ctx.PlayerID, firstSelected(selected))
			})
	})
	return nil
}
