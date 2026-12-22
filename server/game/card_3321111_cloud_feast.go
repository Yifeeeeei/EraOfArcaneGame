package game

type Card3321111CloudFeast struct{ AlwaysActive }

func (Card3321111CloudFeast) ID() string   { return "3321111" }
func (Card3321111CloudFeast) Name() string { return "云霄庆宴" }

func (Card3321111CloudFeast) OnSorceryResolved(ctx *EffectContext) {
	e := ctx.Engine
	choices := e.seatCandidates(ctx.PlayerID, []int{ctx.PlayerID, ctx.OpponentID})
	e.SetPendingAction(ctx.PlayerID, "cloud_feast_draw_order", "云霄庆宴:选择先抽牌的玩家", choices, 1, 1, func(selected []string) {
		first, second := ctx.PlayerID, ctx.OpponentID
		if selectedSeat(choices, firstSelected(selected)) == second {
			first, second = second, first
		}
		e.runResolution("cloud feast", func() { e.drawCards(first, 1) }, func() {
			if !e.duelHasFallenHero() {
				e.drawCards(second, 1)
			}
		})
	})
}
