package game

type Card2511101JiuxiaoRadiance struct{ AlwaysActive }

func (Card2511101JiuxiaoRadiance) ID() string { return "2511101" }

func (Card2511101JiuxiaoRadiance) Name() string { return "九霄辉迹" }

func (Card2511101JiuxiaoRadiance) OnUltimate(ctx *EffectContext) error {
	e := ctx.Engine
	// Both hands leave together. Finish all discard choices before redrawing.
	counts := make([]int, len(e.State.Players))
	steps := []func(){func() {
		for seat := range e.State.Players {
			counts[seat] = e.discardAllHandCards(seat)
		}
	}}
	for seat := range e.State.Players {
		steps = append(steps, func() { e.drawCards(seat, counts[seat]) })
	}
	e.runResolution("jiuxiao radiance", steps...)
	return nil
}
