package game

const moonlitSpiritAuraSpentStatus = "月霞光环已失效"

type Card1521101MoonlitSpirit struct{ AlwaysActive }

func (Card1521101MoonlitSpirit) ID() string { return "1521101" }

func (Card1521101MoonlitSpirit) Name() string { return "月霞之灵" }

func (b Card1521101MoonlitSpirit) BoardAuraActive(ctx *EffectContext) bool {
	return b.HasActiveSpellStatModifier(ctx.Source)
}

func (Card1521101MoonlitSpirit) HasActiveSpellStatModifier(card *CardInstance) bool {
	return card != nil && card.Statuses[moonlitSpiritAuraSpentStatus] <= 0
}

func (Card1521101MoonlitSpirit) ModifySpellStats(ctx *EffectContext, stats *SpellStats) {
	if ctx == nil || ctx.Target == nil || !isCombatSpellCard(ctx.Target.Card) {
		return
	}
	stats.PowerBonus += 2
}

func (Card1521101MoonlitSpirit) MatchesSpellCast(ctx *EffectContext) bool {
	if ctx == nil || ctx.Source == nil || ctx.Source.Statuses[moonlitSpiritAuraSpentStatus] > 0 {
		return false
	}
	event := ctx.SpellEvent()
	if !event.CasterKnown || event.Caster != ctx.PlayerID || event.Purpose != skillPurposeAttack ||
		event.Spell == nil || !isCombatSpellCard(event.Spell.Card) {
		return false
	}
	return true
}

func (b Card1521101MoonlitSpirit) OnSpellCast(ctx *EffectContext) error {
	if !b.MatchesSpellCast(ctx) {
		return nil
	}
	spell := ctx.Engine.State.PendingSpell
	if spell == nil || spell.Skill != ctx.SpellEvent().Spell {
		return nil
	}
	// Keep the aura for this whole attack, including a late boost. Only the
	// instance that witnessed the attack loses its aura when it resolves.
	spirit := ctx.Source
	spell.afterResolution = append(spell.afterResolution, func() {
		if ctx.Engine.cardStillOnField(spirit) {
			spirit.Statuses[moonlitSpiritAuraSpentStatus] = 1
		}
	})
	return nil
}

var _ SpellStatModifier = Card1521101MoonlitSpirit{}

var _ OnSpellCastBehavior = Card1521101MoonlitSpirit{}
