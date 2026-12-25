package game

// spellDeclarationPreview applies only deterministic changes that precede the
// power calculation. Use the result as the spell in a role quote, never as
// the idle card or a committed spell. No mastery events or choices run here.
func (e *Engine) spellDeclarationPreview(card *CardInstance, purpose skillPurpose) *CardInstance {
	if card == nil || !isCombatSpellCard(card.Card) || !e.liveSeat(card.OwnerID) ||
		purpose != skillPurposeAttack {
		return card
	}
	ps := e.State.Players[card.OwnerID]
	firstAttack := false
	for _, source := range e.getAllFieldCards(ps) {
		if e.coralBellyReady(source) && e.acceptsCardEffect(source, card) {
			firstAttack = true
			break
		}
	}
	if !firstAttack {
		return card
	}
	physical := physicalSpellSource(card)
	if physical.Card.IsSkill() {
		if e.findSkill(ps, physical.InstanceID) != physical || e.validateSkillForPurpose(card, purpose) != nil {
			return card
		}
	} else if e.validateHandSpellScrollForPurpose(card, purpose) != nil {
		return card
	}
	preview := *card
	preview.PowerBonus += coralBellyFirstAttackPower
	return &preview
}
