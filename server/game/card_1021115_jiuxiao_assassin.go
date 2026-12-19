package game

type Card1021115JiuxiaoAssassin struct{ AlwaysActive }

const jiuxiaoMarkNumber = "2001102"

func (Card1021115JiuxiaoAssassin) ID() string { return "1021115" }

func (Card1021115JiuxiaoAssassin) Name() string { return "九霄刺客" }

func (Card1021115JiuxiaoAssassin) OnEnter(ctx *EffectContext) error {
	opponent := ctx.Engine.State.Players[ctx.OpponentID]
	if len(opponent.Hand) < ctx.Engine.handLimitForPlayer(opponent) {
		addGeneratedCardToPlayerHand(ctx, ctx.OpponentID, jiuxiaoMarkNumber)
	}
	return nil
}

func (Card1021115JiuxiaoAssassin) OnDeath(ctx *EffectContext) error {
	addGeneratedCardsToPlayerDeck(ctx, ctx.OpponentID, jiuxiaoMarkNumber, 3)
	return nil
}
