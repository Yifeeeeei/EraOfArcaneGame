package game

// spellDeclarationPreview applies only deterministic changes that precede the
// power calculation. Use the result as the spell in a role quote, never as
// the idle card or a committed spell. No mastery events or choices run here.
func (e *Engine) spellDeclarationPreview(card *CardInstance, purpose skillPurpose) *CardInstance {
	if card == nil || !isCombatSpellCard(card.Card) || !e.liveSeat(card.OwnerID) ||
		(purpose != skillPurposeAttack && purpose != skillPurposeDefend && !isBoostPurpose(purpose)) {
		return card
	}
	ps := e.State.Players[card.OwnerID]
	mastery, ok := masteryBehavior(card)
	// Copies advance the physical copying skill, never the borrowed spell.
	advance := ok && card.copySource == nil && card.Card.IsSkill() && card.Statuses[StatusMastery] < mastery.MasteryMax()
	firstAttack := false
	if purpose == skillPurposeAttack {
		for _, source := range e.getAllFieldCards(ps) {
			if e.coralBellyReady(source) && e.acceptsCardEffect(source, card) {
				firstAttack = true
				break
			}
		}
	}
	if !advance && !firstAttack {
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
	if advance {
		preview.Statuses = copyStatuses(card.Statuses)
		preview.Statuses[StatusMastery]++
		// Apply only pure stat changes. Never call OnMastery in a view.
		if b, ok := mastery.(interface{ ApplyMasteryStats(*CardInstance, int) }); ok {
			b.ApplyMasteryStats(&preview, preview.Statuses[StatusMastery])
		}
	}
	if firstAttack {
		preview.PowerBonus += coralBellyFirstAttackPower
	}
	return &preview
}
