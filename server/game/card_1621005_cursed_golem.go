package game

type Card1621005CursedGolem struct{ AlwaysActive }

func (Card1621005CursedGolem) ID() string { return "1621005" }

func (Card1621005CursedGolem) Name() string { return "诅咒魔像" }

func (Card1621005CursedGolem) OnEnter(ctx *EffectContext) error {
	candidates := ctx.Engine.enemySkills(ctx.PlayerID, canInstanceBeWeakened)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "cursed_golem_weaken",
		"诅咒魔像:选择1个敌方法术虚弱2", candidates, 1, 1,
		func(selected []string) {
			ctx.Engine.addStatus(ctx.Engine.findEnemySkill(ctx.PlayerID, firstSelected(selected)), StatusWeaken, 2)
		})
	return nil
}
