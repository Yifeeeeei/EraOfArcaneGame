package game

import (
	"eraofarcane/model"
)

type Card2021020Mask struct{ AlwaysActive }

func (Card2021020Mask) ID() string { return "2021020" }

func (Card2021020Mask) Name() string { return "假面" }

func (Card2021020Mask) ModifyElementsGain(ctx *EffectContext, target *CardInstance, gains map[string]int) {
	if target != ctx.Engine.State.Players[ctx.PlayerID].Hero {
		return
	}
	total := totalElementCost(gains)
	clear(gains)
	if total > 0 {
		gains[model.ElementArcane] = total
	}
}
