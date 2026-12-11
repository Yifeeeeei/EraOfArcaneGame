package game

import "eraofarcane/model"

type Card4611103SpiritMediumMei struct{ AlwaysActive }

func (Card4611103SpiritMediumMei) ID() string   { return "4611103" }
func (Card4611103SpiritMediumMei) Name() string { return "灵媒师 梅" }

func (Card4611103SpiritMediumMei) OnGameStart(ctx *EffectContext) error {
	ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
		Type:             TempModTaggedSkillLearnCostMinus,
		SourceCardNumber: ctx.Source.Card.Number,
		SourceName:       ctx.Source.Card.Name,
		Element:          model.ElementArcane,
		SkillTags:        []string{"灵媒", "神秘"},
		MinimumLearnCost: 4,
		Amount:           1,
		RemainingUses:    2,
	})
	return nil
}
