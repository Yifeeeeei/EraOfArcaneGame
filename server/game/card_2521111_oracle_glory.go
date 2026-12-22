package game

type Card2521111OracleGlory struct{ AlwaysActive }

func (Card2521111OracleGlory) ID() string                               { return "2521111" }
func (Card2521111OracleGlory) Name() string                             { return "神谕卷轴 荣耀" }
func (Card2521111OracleGlory) HasActiveSpellSupport(*CardInstance) bool { return true }

func (Card2521111OracleGlory) SpellSupportPower(ctx *EffectContext, unit *CardInstance) int {
	if unit == nil || unit.Card == nil || !unit.Card.IsCompanion() || unit.OwnerID != ctx.PlayerID || unit.Position == nil {
		return 0
	}
	if bonus := max(unit.CurrentLife, 0) + ctx.Engine.totalLoad(unit); bonus > 5 {
		return bonus
	}
	return 0
}

func (Card2521111OracleGlory) ModifySkillContribution(ctx *EffectContext, stats *SpellStats) {
	stats.PowerBonus += ctx.Source.spellChoicePowerBonus
}

func (Card2521111OracleGlory) ClearSkillUseState(card *CardInstance) {
	card.spellChoicePowerBonus = 0
}
