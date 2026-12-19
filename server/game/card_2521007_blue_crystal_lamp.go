package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card2521007BlueCrystalLamp struct{ AlwaysActive }

func (Card2521007BlueCrystalLamp) ID() string { return "2521007" }

func (Card2521007BlueCrystalLamp) Name() string { return "蓝晶灯盏" }

func (Card2521007BlueCrystalLamp) AbilityElementCost(trigger EffectTrigger) map[string]int {
	if trigger == TriggerUltimate {
		return map[string]int{model.ElementLight: 5}
	}
	return nil
}

func (b Card2521007BlueCrystalLamp) OnUltimate(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if !ctx.Engine.payCostForAction(ps, b.AbilityElementCost(TriggerUltimate), ActionMessage{Data: ctx.ExtraData}) {
		return fmt.Errorf("蓝晶灯盏需要支付5光")
	}
	ctx.Engine.addElementsGainBonus(ctx.Source, ctx.PlayerID, model.ElementLight, 2, ctx.Source)
	return nil
}
