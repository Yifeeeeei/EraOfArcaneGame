package game

type Card3421015RapidSandstorm struct{ AlwaysActive }

func (Card3421015RapidSandstorm) ID() string { return "3421015" }

func (Card3421015RapidSandstorm) Name() string { return "急袭沙暴" }

func (Card3421015RapidSandstorm) HasActiveSpellStatModifier(card *CardInstance) bool {
	return abilityDurationActive(card)
}

func (Card3421015RapidSandstorm) HasActiveEnemySpellStatModifier(card *CardInstance) bool {
	return abilityDurationActive(card)
}

func (b Card3421015RapidSandstorm) ModifyEnemySpellStats(ctx *EffectContext, stats *SpellStats) {
	b.ModifySpellStats(ctx, stats)
}

func (b Card3421015RapidSandstorm) ModifyAllySpellStats(ctx *EffectContext, stats *SpellStats) {
	b.ModifySpellStats(ctx, stats)
}

func (Card3421015RapidSandstorm) ModifySpellStats(ctx *EffectContext, stats *SpellStats) {
	if ctx.Target == nil || ctx.Target.Card == nil || !ctx.Target.Card.IsSkill() {
		return
	}
	if ctx.Target.Card.Power >= 5 {
		return
	}
	stats.PowerBonus -= 2
	stats.DamageBonus -= 2
}
