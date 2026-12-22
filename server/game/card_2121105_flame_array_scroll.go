package game

import "eraofarcane/model"

type Card2121105FlameArrayScroll struct{ AlwaysActive }

func (Card2121105FlameArrayScroll) ID() string                               { return "2121105" }
func (Card2121105FlameArrayScroll) Name() string                             { return "魔焰阵卷轴" }
func (Card2121105FlameArrayScroll) HasActiveSpellTapCost(*CardInstance) bool { return true }
func (Card2121105FlameArrayScroll) OptionalSpellTapCost() bool               { return false }

func (Card2121105FlameArrayScroll) SpellTapCostBonus(ctx *EffectContext, target *CardInstance) (int, bool) {
	if target == nil || target.Card == nil || target.OwnerID != ctx.PlayerID ||
		!target.Card.IsCompanion() || target.Card.Category != model.ElementFire || !ctx.Engine.canConsumeCard(target) {
		return 0, false
	}
	cost := totalElementCost(target.Card.ElementsCost)
	return cost, cost > 4
}

func (Card2121105FlameArrayScroll) ModifySkillContribution(ctx *EffectContext, stats *SpellStats) {
	stats.PowerBonus += ctx.Source.spellChoicePowerBonus
}

func (Card2121105FlameArrayScroll) ClearSkillUseState(card *CardInstance) {
	card.spellChoicePowerBonus = 0
}
