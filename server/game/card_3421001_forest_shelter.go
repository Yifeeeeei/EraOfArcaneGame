package game

type Card3421001ForestShelter struct{ AlwaysActive }

func (Card3421001ForestShelter) ID() string { return "3421001" }

func (Card3421001ForestShelter) Name() string { return "森林的庇护" }

func (Card3421001ForestShelter) MasteryMax() int { return 3 }

func (Card3421001ForestShelter) MasteryThresholds() []int { return []int{1, 3} }

func (Card3421001ForestShelter) OnMastery(ctx *EffectContext, level int) error {
	return nil
}

func (Card3421001ForestShelter) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	switch mastery := ctx.Source.Statuses[StatusMastery]; {
	case mastery >= 3:
		stats.PowerBonus += 6 - ctx.Source.Card.Power
	case mastery >= 1:
		stats.PowerBonus += 4 - ctx.Source.Card.Power
	}
}
