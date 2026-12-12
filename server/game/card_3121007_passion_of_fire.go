package game

import (
	"eraofarcane/model"
)

type Card3121007PassionOfFire struct{ AlwaysActive }

func (Card3121007PassionOfFire) ID() string { return "3121007" }

func (Card3121007PassionOfFire) Name() string { return "激情之火" }

func (Card3121007PassionOfFire) HasActiveSpellHit(card *CardInstance) bool {
	return abilityDurationActive(card)
}

func (Card3121007PassionOfFire) MatchesSpellHit(ctx *EffectContext) bool {
	event := ctx.SpellEvent()
	if !isFireCombatSpell(event.Spell) || !isFriendlySpellHit(ctx) {
		return false
	}
	return true
}

func (b Card3121007PassionOfFire) OnSpellHit(ctx *EffectContext) error {
	if !b.MatchesSpellHit(ctx) {
		return nil
	}
	return DrawCards(1)(ctx)
}

func isFireCombatSpell(card *CardInstance) bool {
	return card != nil && isCombatSpellCard(card.Card) && card.Card.Category == model.ElementFire
}
