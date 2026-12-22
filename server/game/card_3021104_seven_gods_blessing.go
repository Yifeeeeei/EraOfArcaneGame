package game

type Card3021104SevenGodsBlessing struct{ AlwaysActive }

func (Card3021104SevenGodsBlessing) ID() string { return "3021104" }

func (Card3021104SevenGodsBlessing) Name() string { return "七神加护" }

func (Card3021104SevenGodsBlessing) ModifySkillUseCost(ctx *EffectContext, _ map[string]int) {
	if !allFieldSkillCategoriesDifferent(ctx) {
		return
	}
	if ctx.Source != nil && ctx.Source.Card != nil {
		ctx.genericDiscount++
	}
}

func (Card3021104SevenGodsBlessing) ModifySpellStats(ctx *EffectContext, stats *SpellStats) {
	if !allFieldSkillCategoriesDifferent(ctx) || ctx.Target == nil || ctx.Target.Card == nil || !hasCardTag(ctx.Target.Card, "法术") {
		return
	}
	stats.PowerBonus += 2
}

func allFieldSkillCategoriesDifferent(ctx *EffectContext) bool {
	if ctx == nil || ctx.Engine == nil {
		return false
	}
	seen := map[string]bool{}
	for _, skill := range ctx.Engine.ruleSources(ctx.Engine.State.Players[ctx.PlayerID]) {
		if skill == nil || skill.Card == nil || !skill.Card.IsSkill() {
			continue
		}
		category := skill.Card.Category
		if seen[category] {
			return false
		}
		seen[category] = true
	}
	return true
}

var _ SkillUseCostModifier = Card3021104SevenGodsBlessing{}

var _ SpellStatModifier = Card3021104SevenGodsBlessing{}

func (Card3021104SevenGodsBlessing) HasActiveSpellStatModifier(card *CardInstance) bool {
	return abilityDurationActive(card)
}

func (Card3021104SevenGodsBlessing) HasActiveSkillUseCostModifier(card *CardInstance) bool {
	return abilityDurationActive(card)
}
