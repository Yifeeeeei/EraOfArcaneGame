package game

type Card2221001FrostHeart struct{ AlwaysActive }

func (Card2221001FrostHeart) ID() string { return "2221001" }

func (Card2221001FrostHeart) Name() string { return "冰霜之心" }

func (Card2221001FrostHeart) MatchesIncomingHit(ctx *EffectContext) bool {
	damage, _ := ctx.ExtraData["damage_ptr"].(*int)
	return isEnemySpellCast(ctx) && damage != nil
}

func (Card2221001FrostHeart) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	damage, _ := ctx.ExtraData["damage_ptr"].(*int)
	if !isEnemySpellCast(ctx) || damage == nil {
		return nil
	}
	e, heart := ctx.Engine, ctx.Source
	available := func() bool {
		return equipmentSlotOf(e.State.Players[ctx.PlayerID], heart) >= 0
	}
	e.setPendingActionWithOptions(ctx.PlayerID, "frost_heart_sacrifice",
		"冰霜之心:是否献祭此卡，使本次法术伤害变为0",
		[]map[string]any{candidateInfo(heart, "equipment", "own")}, 0, 1, nil, false,
		func(selected []string) {
			if len(selected) == 0 {
				return
			}
			e.moveEquipmentToGraveyard(ctx.PlayerID, equipmentSlotOf(e.State.Players[ctx.PlayerID], heart), heart)
			*damage = 0
			ctx.ExtraData["damage"] = 0
		}, nil, nil, nil, available)
	return nil
}
