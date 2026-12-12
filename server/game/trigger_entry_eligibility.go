package game

// The order picker is public. Only test the event and public trigger
// prerequisites here. Card choices, costs and mutable targets are resolved
// by the effect itself, without exposing either player's hand or deck.
func entryOrDeathEligible(t EffectTrigger, ctx *EffectContext) bool {
	switch t {
	case TriggerOnCardEnter:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesCardEntry(*EffectContext) bool }); ok {
			return b.MatchesCardEntry(ctx)
		}
	case TriggerOnUnitEnter:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesUnitEntry(*EffectContext) bool }); ok {
			return b.MatchesUnitEntry(ctx)
		}
	case TriggerOnFriendlyDeath:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesFriendlyDeath(*EffectContext) bool }); ok {
			return b.MatchesFriendlyDeath(ctx)
		}
	case TriggerOnEnemyDeath:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesEnemyDeath(*EffectContext) bool }); ok {
			return b.MatchesEnemyDeath(ctx)
		}
	case TriggerOnDeath:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesOwnDeath(*EffectContext) bool }); ok {
			return b.MatchesOwnDeath(ctx)
		}
	}
	return true
}
