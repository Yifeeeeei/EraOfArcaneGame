package game

import "fmt"

type Card2321012WindCloak struct{ AlwaysActive }

func (Card2321012WindCloak) ID() string { return "2321012" }

func (Card2321012WindCloak) Name() string { return "随风斗篷" }

func (Card2321012WindCloak) activationChoices(ctx *EffectContext) ([]map[string]any, string) {
	return ctx.Engine.moveOrSwapCells(ctx.PlayerID, ctx.Engine.State.Players[ctx.PlayerID].Hero), "人物不在场上"
}

func (Card2321012WindCloak) OnUltimate(ctx *EffectContext) error {
	hero := ctx.Engine.State.Players[ctx.PlayerID].Hero
	if hero == nil || hero.Position == nil {
		return fmt.Errorf("人物不在场上")
	}
	ctx.Engine.chooseMoveOrSwap(ctx.PlayerID, hero, "wind_cloak_position", "随风斗篷")
	return nil
}
