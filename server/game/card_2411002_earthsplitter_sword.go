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
	choices := []map[string]any{
		{"instance_id": "front", "zone": "choice", "name": "威 +4 · 前排"},
		{"instance_id": "column", "zone": "choice", "name": "攻 +2 · 纵列"},
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "earthsplitter_mode", "裂地巨剑 · 选择本回合下一次法术的效果", choices, 1, 1, func(ids []string) {
		m := TemporaryModifier{Type: TempModSkillPowerBonus, Amount: 4, AreaOverride: SpellAreaFrontRow, RemainingUses: 1, ExpiresAtTurnEnd: true, ExpiresOnPlayerID: ctx.Engine.State.CurrentTurn, SourceCardNumber: ctx.Source.Card.Number, SourceName: ctx.Source.Card.Name}
		if firstSelected(ids) == "column" {
			m.Type = TempModNextSkillUseAttackBonus
			m.Amount = 2
			m.AreaOverride = SpellAreaColumn
		}
		ctx.Engine.addTemporaryModifier(ctx.PlayerID, m)
		ctx.Engine.countCard(ctx.PlayerID, ctx.Source, "activate")
	})
	return nil
}

func (Card2411002EarthsplitterSword) AbilityRequiresTap(trigger EffectTrigger) bool {
	return trigger == TriggerPerTurn
}
