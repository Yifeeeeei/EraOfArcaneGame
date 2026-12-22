package game

type Card1421112SandDustDemon struct{ AlwaysActive }

func (Card1421112SandDustDemon) ID() string { return "1421112" }

func (Card1421112SandDustDemon) Name() string { return "沙尘恶魔" }

func (Card1421112SandDustDemon) IsPrayerAbility() bool { return true }

func (Card1421112SandDustDemon) OnPerTurn(ctx *EffectContext) error {
	for _, unit := range ctx.Engine.enemyFrontRowUnits(ctx.PlayerID) {
		ctx.Engine.addStatus(unit, StatusPetrify, 1)
	}
	return nil
}
