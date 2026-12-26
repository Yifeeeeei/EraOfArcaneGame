package game

import (
	"eraofarcane/model"
)

type Card2221012WaterWalkingBoots struct{ AlwaysActive }

func (Card2221012WaterWalkingBoots) ID() string { return "2221012" }

func (Card2221012WaterWalkingBoots) Name() string { return "水行之靴" }

func (b Card2221012WaterWalkingBoots) BoardAuraActive(ctx *EffectContext) bool {
	gain := map[string]int{}
	b.ModifyElementsGain(ctx, ctx.Source, gain)
	return len(gain) > 0
}

func (Card2221012WaterWalkingBoots) ModifyElementsGain(ctx *EffectContext, target *CardInstance, gains map[string]int) {
	if target != ctx.Target {
		return
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	hero := ps.Hero
	if hero == nil || hero.Position == nil {
		return
	}
	count := 0
	for _, unit := range adjacentUnits(ps, hero.Position) {
		if unit.Card.IsCompanion() && unit.Card.Category == model.ElementWater {
			count++
			if count == 3 {
				gains[model.ElementWater]++
				return
			}
		}
	}
}
