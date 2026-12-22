package game

type Card1621102PainAvenger struct{ AlwaysActive }

func (Card1621102PainAvenger) ID() string { return "1621102" }

func (Card1621102PainAvenger) Name() string { return "苦痛复仇者" }

func (Card1621102PainAvenger) MatchesDamage(ctx *EffectContext, event DamageEvent) bool {
	return triggeredTurnAvailable(ctx.Source)
}

func (Card1621102PainAvenger) DamageScope() DamageScope { return DamageSelf }

func (Card1621102PainAvenger) OnDamaged(ctx *EffectContext, event DamageEvent) error {
	if !useTriggeredTurn(ctx.Source) {
		return nil
	}
	ctx.Source.AttackBonus++
	return nil
}
