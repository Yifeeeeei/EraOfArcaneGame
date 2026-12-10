package game

type Card1521112CouncilGuard struct{ AlwaysActive }

func (Card1521112CouncilGuard) ID() string   { return "1521112" }
func (Card1521112CouncilGuard) Name() string { return "议庭护法" }

func (Card1521112CouncilGuard) OnFieldSpellUseFinished(ctx *EffectContext, spell *CardInstance) {
	if ctx.Engine.isEnemy(ctx.PlayerID, spell.OwnerID) && useTriggeredTurn(ctx.Source) {
		addGeneratedCardsToPlayerDeck(ctx, spell.OwnerID, jiuxiaoMarkNumber, 2)
	}
}
