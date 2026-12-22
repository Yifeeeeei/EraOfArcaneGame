package game

func turnStartForEligible(ctx *EffectContext, playerID int) bool {
	if b, ok := cardBehavior(ctx.Source).(interface {
		MatchesTurnStartFor(*EffectContext, int) bool
	}); ok {
		return b.MatchesTurnStartFor(ctx, playerID)
	}
	return true
}

// A spell's own cast/hit handler is not an aura on other spells. An
// observer opts into the events it actually responds to. Never call an
// effect or spend a once-per-turn use while building the public ordering.
func observerEligible(t EffectTrigger, ctx *EffectContext) bool {
	switch t {
	case TriggerOnSpellCast:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesSpellCast(*EffectContext) bool }); ok {
			return b.MatchesSpellCast(ctx)
		}
		return !isSpellLikeCard(ctx.Source.Card) || isSpellBeingCast(ctx)
	case TriggerOnSpellHit:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesSpellHit(*EffectContext) bool }); ok {
			return b.MatchesSpellHit(ctx)
		}
		return !isSpellLikeCard(ctx.Source.Card) || isOwnSpellHit(ctx)
	case TriggerOnSpellHitCancellation, TriggerOnSpellHitBeforeDamage:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesIncomingHit(*EffectContext) bool }); ok {
			return b.MatchesIncomingHit(ctx)
		}
		return true
	case TriggerOnDefend:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesSpellBattle(*EffectContext) bool }); ok {
			return b.MatchesSpellBattle(ctx)
		}
		return !isSpellLikeCard(ctx.Source.Card) || sourceDefendedSuccessfully(ctx)
	case TriggerOnConsume:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesConsumption(*EffectContext) bool }); ok {
			return b.MatchesConsumption(ctx)
		}
	case TriggerOnUseItem:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesItemUse(*EffectContext) bool }); ok {
			return b.MatchesItemUse(ctx)
		}
		return ctx.Target == nil || ctx.Target == ctx.Source
	case TriggerOnTurnEnd:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesTurnEnd(*EffectContext) bool }); ok {
			return b.MatchesTurnEnd(ctx)
		}
	}
	return true
}
