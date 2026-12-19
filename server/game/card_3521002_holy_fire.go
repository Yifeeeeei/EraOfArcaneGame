package game

type Card3521002HolyFire struct{ AlwaysActive }

func (Card3521002HolyFire) ID() string { return "3521002" }

func (Card3521002HolyFire) Name() string { return "神圣之火" }

func (Card3521002HolyFire) AllowsFriendlySpellTarget() bool {
	return true
}

func (Card3521002HolyFire) PreventsSpellDamageToTarget(ctx *EffectContext) bool {
	return ctx.Target != nil && ctx.Engine.sameTeam(ctx.PlayerID, ctx.Target.OwnerID)
}

func (b Card3521002HolyFire) OnSpellHit(ctx *EffectContext) error {
	if !isOwnSpellHit(ctx) || !b.PreventsSpellDamageToTarget(ctx) {
		return nil
	}
	for _, status := range negativeStatuses {
		ctx.Target.Statuses[status] = 0
	}
	return nil
}
