package game

import "eraofarcane/model"

type Card3121104HellRoar struct{ AlwaysActive }

func (Card3121104HellRoar) ID() string   { return "3121104" }
func (Card3121104HellRoar) Name() string { return "炎狱怒吼" }

func (Card3121104HellRoar) HasActiveSpellTapCost(*CardInstance) bool { return true }
func (Card3121104HellRoar) OptionalSpellTapCost() bool               { return true }

func (Card3121104HellRoar) SpellTapCostBonus(ctx *EffectContext, target *CardInstance) (int, bool) {
	if target == nil || target.Card == nil || target.OwnerID != ctx.PlayerID ||
		!target.Card.IsCompanion() || target.Card.Category != model.ElementFire || !ctx.Engine.canConsumeCard(target) {
		return 0, false
	}
	return totalElementCost(target.Card.ElementsCost), true
}

func (Card3121104HellRoar) ModifySkillContribution(ctx *EffectContext, stats *SpellStats) {
	stats.PowerBonus += ctx.Source.spellChoicePowerBonus
}

func (Card3121104HellRoar) ClearSkillUseState(card *CardInstance) {
	card.spellChoicePowerBonus = 0
}
