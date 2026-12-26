package game

type Card1321016ThunderGolem struct{ AlwaysActive }

func (Card1321016ThunderGolem) ID() string { return "1321016" }

func (Card1321016ThunderGolem) Name() string { return "雷傀儡" }

func (Card1321016ThunderGolem) OnDeath(ctx *EffectContext) error {
	id := ctx.OpponentID
	cards := ctx.Engine.friendlyHandCards(id, nil)
	if len(cards) > 0 {
		ctx.Engine.SetPendingAction(id, "thunder_golem_discard", "雷傀儡 · 选择自己的一张手牌弃置", cards, 1, 1, func(ids []string) { ctx.Engine.discardSelectedHandCards(id, ids, 1) })
	}
	return nil
}
