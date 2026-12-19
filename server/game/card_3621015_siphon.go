package game

type Card3621015Siphon struct{ AlwaysActive }

func (Card3621015Siphon) ID() string { return "3621015" }

func (Card3621015Siphon) Name() string { return "虹吸" }

func (Card3621015Siphon) MatchesIncomingHit(ctx *EffectContext) bool {
	damage, _ := ctx.ExtraData["damage_ptr"].(*int)
	return isEnemySpellCast(ctx) && damage != nil && *damage > 0 && len(ctx.SpellEvent().AffectedUnits) > 0 && ctx.Engine.validateReadySkill(ctx.Source) == nil
}

func (Card3621015Siphon) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	damage, _ := ctx.ExtraData["damage_ptr"].(*int)
	hit := ctx.SpellEvent()
	if !isEnemySpellCast(ctx) || damage == nil || len(hit.AffectedUnits) == 0 {
		return nil
	}
	e := ctx.Engine
	e.offerSpellHitReaction(ctx, "siphon_convert_damage", "虹吸:是否支付费用将本次法术伤害转为治疗",
		func() bool { return *damage > 0 }, func() {
			healing := *damage
			*damage = 0
			ctx.ExtraData["damage"] = 0
			for _, unit := range e.unitsStillOnField(hit.AffectedUnits) {
				e.healUnit(unit, healing, ctx.Source)
			}
		})
	return nil
}
