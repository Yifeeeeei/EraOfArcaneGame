package game

type Card1511102LoneStarSoul struct{ AlwaysActive }

func (Card1511102LoneStarSoul) ID() string { return "1511102" }

func (Card1511102LoneStarSoul) Name() string { return "孤星之魂 凯拉莫将军" }

func (Card1511102LoneStarSoul) MatchesDamage(ctx *EffectContext, event DamageEvent) bool {
	return event.SourcePlayer >= 0 && ctx.Engine.isEnemy(ctx.PlayerID, event.SourcePlayer) && len(adjacentFriendlyCompanions(ctx)) == 0
}

func (Card1511102LoneStarSoul) DamageScope() DamageScope { return DamageSelf }

func (soul Card1511102LoneStarSoul) OnDamaged(ctx *EffectContext, event DamageEvent) error {
	if ctx == nil || ctx.Source == nil || !soul.MatchesDamage(ctx, event) {
		return nil
	}
	ctx.Engine.gainPlayerShield(ctx.PlayerID, 1)
	ctx.Source.TurnAttackBonus++
	ctx.Source.nextTurnAttackBonus++
	return nil
}
