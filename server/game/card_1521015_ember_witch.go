package game

type Card1521015EmberWitch struct{ AlwaysActive }

func (Card1521015EmberWitch) ID() string { return "1521015" }

func (Card1521015EmberWitch) Name() string { return "烬之女巫" }

func (Card1521015EmberWitch) OnEnter(ctx *EffectContext) error {
	return ApplyStatusToSelf(StatusBurn, 3)(ctx)
}

func (Card1521015EmberWitch) OnDeath(ctx *EffectContext) error {
	spells := ctx.Engine.friendlySkills(ctx.PlayerID, func(skill *CardInstance) bool {
		return isCombatSpellCard(skill.Card)
	})
	if len(spells) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "ember_witch_power", "选择1个你的法术永久获得+2威", spells, 1, 1, func(selected []string) {
		if skill := findSkillSlotCard(ctx.Engine.State.Players[ctx.PlayerID], firstSelected(selected)); skill != nil {
			skill.PowerBonus += 2
		}
	})
	return nil
}
