package game

import (
	"eraofarcane/model"
)

type Card3421012Earthshaker struct{ AlwaysActive }

func (Card3421012Earthshaker) ID() string { return "3421012" }

func (Card3421012Earthshaker) Name() string { return "石破天惊" }

func (Card3421012Earthshaker) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	player := ctx.Engine.State.Players[ctx.PlayerID]
	for _, column := range player.Units {
		for _, unit := range column {
			if unit == nil || unit.Card == nil || !unit.Card.IsCompanion() {
				continue
			}
			stats.PowerBonus += max(ctx.Engine.effectiveElementsGain(unit)[model.ElementEarth], 0)
		}
	}
}
