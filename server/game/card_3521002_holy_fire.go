package game

type Card3521002HolyFire struct{ AlwaysActive }

func (Card3521002HolyFire) ID() string { return "3521002" }

func (Card3521002HolyFire) Name() string { return "神圣之火" }

func (Card3521002HolyFire) AllowsFriendlySpellTarget() bool {
	return true
}

func (Card3521002HolyFire) SpellDamage(ctx *EffectContext) int {
	if ctx.Target != nil && ctx.Engine.sameTeam(ctx.PlayerID, ctx.Target.OwnerID) {
		return 0
	}
	return ctx.Source.Card.Attack
}

func (Card3521002HolyFire) OnSpellHit(ctx *EffectContext) error {
	if !isOwnSpellHit(ctx) {
		return nil
	}
	if ctx.Target == nil || !ctx.Engine.sameTeam(ctx.PlayerID, ctx.Target.OwnerID) {
		return nil
	}
	for _, status := range negativeStatuses {
		ctx.Target.Statuses[status] = 0
	}
	return nil
}
