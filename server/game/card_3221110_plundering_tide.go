package game

import "strings"

type Card3221110PlunderingTide struct{ AlwaysActive }

func (Card3221110PlunderingTide) ID() string { return "3221110" }

func (Card3221110PlunderingTide) Name() string { return "劫掠之潮" }

func (Card3221110PlunderingTide) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	if !isOwnSpellHit(ctx) {
		return nil
	}
	pirates := 0
	for _, unit := range ctx.Engine.getAllFieldCards(ctx.Engine.State.Players[ctx.PlayerID]) {
		if unit.Card.IsCompanion() && strings.Contains(unit.Card.Name, "掠夺者") {
			pirates++
		}
	}
	for i := 0; i < pirates; i++ {
		ctx.Engine.discardRandomHandCard(ctx.OpponentID)
	}
	ctx.Engine.drawCards(ctx.PlayerID, pirates)
	return nil
}
