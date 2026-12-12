package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card4511103GlassPainterField struct{ AlwaysActive }

func (Card4511103GlassPainterField) ID() string   { return "4511103" }
func (Card4511103GlassPainterField) Name() string { return "彩绘师 菲尔德" }

func (Card4511103GlassPainterField) AbilityElementCost(trigger EffectTrigger) map[string]int {
	if trigger == TriggerPerTurn {
		return map[string]int{model.ElementFire: 1, model.ElementWater: 1, model.ElementEarth: 1, model.ElementAir: 1}
	}
	return nil
}

func (b Card4511103GlassPainterField) OnPerTurn(ctx *EffectContext) error {
	e := ctx.Engine
	player := e.State.Players[ctx.PlayerID]
	if !e.payCostForAction(player, b.AbilityElementCost(TriggerPerTurn), ActionMessage{Data: ctx.ExtraData}) {
		return fmt.Errorf("彩绘师 菲尔德需要支付1火、1水、1地和1气")
	}
	player.GainElements(map[string]int{model.ElementArcane: 4})
	e.drawCards(ctx.PlayerID, 1)
	return nil
}
