package game

type Card2321105ThunderlightArmor struct{ AlwaysActive }

func (Card2321105ThunderlightArmor) ID() string { return "2321105" }

func (Card2321105ThunderlightArmor) Name() string { return "雷光战铠" }

func (Card2321105ThunderlightArmor) BoardAuraActive(ctx *EffectContext) bool {
	count := 0
	for _, item := range ctx.Engine.State.Players[ctx.PlayerID].Equipment {
		if item != nil && !item.IsSetCounter && ctx.Engine.isThunderlightItem(item) {
			count++
		}
	}
	return count >= 3
}

func (Card2321105ThunderlightArmor) ModifySpellStats(ctx *EffectContext, stats *SpellStats) {
	skill := ctx.Target
	if skill == nil || !isCombatSpellCard(skill.Card) {
		return
	}
	if !hasCardTag(skill.Card, "驱动") && !hasCardTag(skill.Card, "聚能") {
		return
	}
	count := 0
	for _, item := range ctx.Engine.State.Players[ctx.PlayerID].Equipment {
		if ctx.Engine.isThunderlightItem(item) {
			count++
		}
	}
	if count >= 3 {
		stats.PowerBonus += 2
	}
}
