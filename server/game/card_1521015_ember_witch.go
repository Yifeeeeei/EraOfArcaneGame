package game

type Card1521015EmberWitch struct{ AlwaysActive }

func (Card1521015EmberWitch) ID() string { return "1521015" }

func (Card1521015EmberWitch) Name() string { return "烬之女巫" }

func (Card1521015EmberWitch) OnEnter(ctx *EffectContext) error {
	return ApplyStatusToSelf(StatusBurn, 3)(ctx)
}

func (Card1521015EmberWitch) OnDeath(ctx *EffectContext) error {
	spells := ctx.Engine.friendlySkillsIncludingBound(ctx.PlayerID, canReceiveSpellModifier)
	if len(spells) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "ember_witch_power", "选择1个你的法术永久获得+2威", spells, 1, 1, func(selected []string) {
		skill := ctx.Engine.findSkill(ctx.Engine.State.Players[ctx.PlayerID], firstSelected(selected))
		if canReceiveSpellModifier(skill) {
			skill.PowerBonus += 2
			ctx.Engine.refreshPendingSpellPowerForModifiedSkill(ctx.PlayerID, skill)
		}
	})
	return nil
}
