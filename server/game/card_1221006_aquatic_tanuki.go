package game

import "eraofarcane/model"

type Card1221006AquaticTanuki struct{ AlwaysActive }

func (Card1221006AquaticTanuki) ID() string { return "1221006" }

func (Card1221006AquaticTanuki) Name() string { return "水栖狸猫" }

func (b Card1221006AquaticTanuki) BoardAuraActive(ctx *EffectContext) bool {
	gain := map[string]int{}
	b.ModifyElementsGain(ctx, ctx.Source, gain)
	return len(gain) > 0
}

func (Card1221006AquaticTanuki) ModifyElementsGain(ctx *EffectContext, target *CardInstance, gains map[string]int) {
	if ctx == nil || ctx.Engine == nil || target == nil || target != ctx.Target || target.Position == nil {
		return
	}
	count := 0
	for _, unit := range adjacentUnits(ctx.Engine.State.Players[ctx.PlayerID], target.Position) {
		if unit.Card.IsCompanion() && unit.Card.Category == model.ElementWater {
			count++
			if count == 2 {
				gains[model.ElementWater]++
				return
			}
		}
	}
}
