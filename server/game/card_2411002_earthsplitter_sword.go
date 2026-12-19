package game

type Card2411002EarthsplitterSword struct{ AlwaysActive }

func (Card2411002EarthsplitterSword) ID() string { return "2411002" }

func (Card2411002EarthsplitterSword) Name() string { return "裂地巨剑 阿托比斯" }

func (Card2411002EarthsplitterSword) MatchesConsumption(ctx *EffectContext) bool {
	if ctx.Target != nil && ctx.Target != ctx.Source {
		return false
	}
	return true
}

func (b Card2411002EarthsplitterSword) OnConsume(ctx *EffectContext) error {
	if !b.MatchesConsumption(ctx) {
		return nil
	}
	ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{Type: TempModSkillPowerBonus, Amount: 4, RemainingUses: 1, ExpiresTurn: ctx.Engine.State.TurnNumber + 1})
	return nil
}

func (Card2411002EarthsplitterSword) AbilityRequiresTap(trigger EffectTrigger) bool {
	return trigger == TriggerPerTurn
}
