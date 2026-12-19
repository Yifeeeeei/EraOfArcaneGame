package game

type Card3321008WindHole struct{ AlwaysActive }

func (Card3321008WindHole) ID() string { return "3321008" }

func (Card3321008WindHole) Name() string { return "风洞" }

func (Card3321008WindHole) HasActiveSpellHitCancellation(card *CardInstance) bool { return card != nil }

func (Card3321008WindHole) MatchesIncomingHit(ctx *EffectContext) bool {
	hit := ctx.SpellEvent()
	target, _ := ctx.ExtraData["target"].(SpellTarget)
	cancelled, _ := ctx.ExtraData["cancel_spell_hit"].(*bool)
	return isEnemySpellCast(ctx) && hit.Spell != nil && cancelled != nil && !*cancelled && ctx.Engine.spellAreaForTarget(hit.Spell, target) == SpellAreaSingle && ctx.Engine.validateReadySkill(ctx.Source) == nil
}

func (Card3321008WindHole) OnSpellHitCancellation(ctx *EffectContext) error {
	e := ctx.Engine
	hit := ctx.SpellEvent()
	target, _ := ctx.ExtraData["target"].(SpellTarget)
	cancelled, _ := ctx.ExtraData["cancel_spell_hit"].(*bool)
	if !isEnemySpellCast(ctx) || hit.Spell == nil || cancelled == nil || e.spellAreaForTarget(hit.Spell, target) != SpellAreaSingle {
		return nil
	}
	e.offerSpellHitReaction(ctx, "wind_hole_cancel_hit", "风洞:是否支付费用使本次命中的法术无效",
		func() bool { return !*cancelled }, func() {
			*cancelled = true
			e.emit(GameEvent{Type: "spell_cancelled", Player: -1, Data: map[string]any{
				"player": ctx.PlayerID,
				"card":   cardToInfo(ctx.Source),
				"reason": "wind_hole",
			}})
		})
	return nil
}
