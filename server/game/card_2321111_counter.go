package game

type Card2321111CounterWindHoleScroll struct{ AlwaysActive }

func (Card2321111CounterWindHoleScroll) ID() string { return "2321111" }

func (Card2321111CounterWindHoleScroll) Name() string { return "反击风洞卷轴" }

func (Card2321111CounterWindHoleScroll) CounterTriggers() []EffectTrigger {
	return []EffectTrigger{TriggerOnSpellMissOrCancelled}
}

func (Card2321111CounterWindHoleScroll) CanTriggerCounter(ctx *CounterContext) bool {
	return ctx.Event.Trigger == TriggerOnSpellMissOrCancelled && ctx.EventIsEnemy() && ctx.Event.Card != nil &&
		isSpellLikeCard(ctx.Event.Card.Card) && !isSorcerySkill(ctx.Event.Card.Card) &&
		ctx.Engine.spellAreaForTarget(ctx.Event.Card, ctx.Event.SpellTarget) == SpellAreaSingle &&
		len(ctx.Engine.enemyUnits(ctx.Source.OwnerID, true, func(unit *CardInstance) bool {
			return unit != nil && unit.Card != nil && !ctx.Engine.hasStealthFromOpponent(ctx.Source.OwnerID, unit)
		})) > 0
}

func (Card2321111CounterWindHoleScroll) ResolveCounter(ctx *CounterContext) { ctx.ReflectSpell() }
