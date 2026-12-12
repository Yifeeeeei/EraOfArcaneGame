package game

type Card2211002WinterBow struct{ AlwaysActive }

func (Card2211002WinterBow) ID() string { return "2211002" }

func (Card2211002WinterBow) Name() string { return "嗜魔弓 凛冬" }

func (Card2211002WinterBow) OnEnter(ctx *EffectContext) error {
	bindSkillToHost(ctx, "3201002")
	return nil
}

func (Card2211002WinterBow) MatchesSpellCast(ctx *EffectContext) bool {
	if ctx.Target == nil || !isCombatSpellCard(ctx.Target.Card) {
		return false
	}
	if _, ok := ctx.ExtraData["cast_player"].(int); !ok {
		return false
	}
	return true
}

func (b Card2211002WinterBow) OnSpellCast(ctx *EffectContext) error {
	if !b.MatchesSpellCast(ctx) {
		return nil
	}
	ctx.Source.Statuses[winterBowWaterMark]++
	ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
		"source": cardToInfo(ctx.Source),
		"effect": "winter_bow_water_mark",
		"amount": 1,
	}})
	return nil
}
