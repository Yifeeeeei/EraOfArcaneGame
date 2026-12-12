package game

import (
	"strings"

	"eraofarcane/cards"
	"eraofarcane/model"
)

func firstSelected(selected []string) string {
	if len(selected) == 0 {
		return ""
	}
	return selected[0]
}

func candidateInfo(card *CardInstance, zone string, side string) map[string]any {
	info := cardToInfo(card)
	info["zone"] = zone
	info["side"] = side
	return info
}

func (e *Engine) fieldSkillCandidateInfo(skill *CardInstance, zone, side string) map[string]any {
	info := candidateInfo(skill, zone, side)
	if isCombatSpellCard(skill.Card) {
		info["power"] = e.currentSpellPower(skill)
	}
	return info
}

func (e *Engine) friendlyUnits(playerID int, includeHero bool, predicate func(*CardInstance) bool) []map[string]any {
	return e.unitCandidates(playerID, "own", includeHero, predicate)
}

func (e *Engine) unitCandidates(seat int, side string, includeHero bool, predicate func(*CardInstance) bool) []map[string]any {
	ps := e.State.Players[seat]
	candidates := make([]map[string]any, 0)
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			unit := ps.Units[col][row]
			if unit == nil {
				continue
			}
			if !includeHero && unit.Card.IsHero() {
				continue
			}
			if predicate != nil && !predicate(unit) {
				continue
			}
			candidates = append(candidates, candidateInfo(unit, "unit", side))
		}
	}
	return candidates
}

func (e *Engine) enemyUnits(playerID int, includeHero bool, predicate func(*CardInstance) bool) []map[string]any {
	candidates := make([]map[string]any, 0)
	for _, seat := range e.enemySeats(playerID) {
		candidates = append(candidates, e.unitCandidates(seat, "enemy", includeHero, predicate)...)
	}
	return candidates
}

func (e *Engine) alliedUnits(playerID int, includeHero bool, predicate func(*CardInstance) bool) []map[string]any {
	candidates := e.friendlyUnits(playerID, includeHero, predicate)
	for _, seat := range e.teamSeats(playerID) {
		if seat != playerID {
			candidates = append(candidates, e.unitCandidates(seat, "ally", includeHero, predicate)...)
		}
	}
	return candidates
}

func (e *Engine) friendlyHandCards(playerID int, predicate func(*CardInstance) bool) []map[string]any {
	ps := e.State.Players[playerID]
	candidates := make([]map[string]any, 0, len(ps.Hand))
	for _, card := range ps.Hand {
		if card == nil {
			continue
		}
		if predicate != nil && !predicate(card) {
			continue
		}
		candidates = append(candidates, candidateInfo(card, "hand", "own"))
	}
	return candidates
}

func (e *Engine) friendlyEquipment(playerID int, predicate func(*CardInstance) bool) []map[string]any {
	ps := e.State.Players[playerID]
	candidates := make([]map[string]any, 0)
	for _, card := range ps.Equipment {
		if card == nil {
			continue
		}
		if predicate != nil && !predicate(card) {
			continue
		}
		candidates = append(candidates, candidateInfo(card, "equipment", "own"))
	}
	return candidates
}

func (e *Engine) enemyEquipment(playerID int, predicate func(*CardInstance) bool) []map[string]any {
	candidates := make([]map[string]any, 0)
	for _, seat := range e.enemySeats(playerID) {
		for _, card := range e.State.Players[seat].Equipment {
			if card == nil || e.isTeamGame() && card.IsSetCounter {
				continue
			}
			if predicate != nil && !predicate(card) {
				continue
			}
			candidates = append(candidates, candidateInfo(card, "equipment", "enemy"))
		}
	}
	return candidates
}

func (e *Engine) friendlySkills(playerID int, predicate func(*CardInstance) bool) []map[string]any {
	ps := e.State.Players[playerID]
	candidates := make([]map[string]any, 0)
	for _, skill := range ps.Skills {
		if skill == nil || cardImmuneToOtherEffects(skill) {
			continue
		}
		if predicate != nil && !predicate(skill) {
			continue
		}
		candidates = append(candidates, e.fieldSkillCandidateInfo(skill, "skill", "own"))
	}
	return candidates
}

func (e *Engine) friendlySkillsIncludingBound(playerID int, predicate func(*CardInstance) bool) []map[string]any {
	ps := e.State.Players[playerID]
	candidates := e.friendlySkills(playerID, predicate)
	for _, card := range e.getAllFieldCards(ps) {
		if card == nil {
			continue
		}
		for _, skill := range card.BoundSkills {
			if skill == nil {
				continue
			}
			if predicate != nil && !predicate(skill) {
				continue
			}
			candidates = append(candidates, e.fieldSkillCandidateInfo(skill, "bound_skill", "own"))
		}
	}
	return candidates
}

func (e *Engine) enemySkills(playerID int, predicate func(*CardInstance) bool) []map[string]any {
	candidates := make([]map[string]any, 0)
	for _, seat := range e.enemySeats(playerID) {
		ps := e.State.Players[seat]
		for _, skill := range e.ruleSources(ps) {
			if skill == nil || skill.Card == nil || !skill.Card.IsSkill() || cardImmuneToOtherEffects(skill) {
				continue
			}
			if predicate != nil && !predicate(skill) {
				continue
			}
			zone := "bound_skill"
			if findSkillSlotCard(ps, skill.InstanceID) != nil {
				zone = "skill"
			}
			candidates = append(candidates, e.fieldSkillCandidateInfo(skill, zone, "enemy"))
		}
	}
	return candidates
}

func (e *Engine) friendlyDeckCards(playerID int, predicate func(*CardInstance) bool) []map[string]any {
	ps := e.State.Players[playerID]
	candidates := make([]map[string]any, 0)
	for _, card := range ps.Deck {
		if card == nil {
			continue
		}
		if !canFlipOrSearchCard(card) {
			continue
		}
		if predicate != nil && !predicate(card) {
			continue
		}
		candidates = append(candidates, candidateInfo(card, "deck", "own"))
	}
	return candidates
}

func (e *Engine) findFriendlyCandidate(playerID int, instanceID string) (*CardInstance, string) {
	ps := e.State.Players[playerID]
	for _, card := range ps.Hand {
		if card != nil && card.InstanceID == instanceID {
			return card, "hand"
		}
	}
	for _, card := range ps.Equipment {
		if card != nil && card.InstanceID == instanceID {
			return card, "equipment"
		}
	}
	for _, card := range ps.Skills {
		if card != nil && card.InstanceID == instanceID {
			return card, "skill"
		}
	}
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			unit := ps.Units[col][row]
			if unit != nil && unit.InstanceID == instanceID {
				return unit, "unit"
			}
		}
	}
	return nil, ""
}

func (e *Engine) findUnitByInstanceID(instanceID string) *CardInstance {
	for _, ps := range e.State.Players {
		if unit := e.findUnitOnGrid(ps, instanceID); unit != nil {
			return unit
		}
	}
	return nil
}

func (e *Engine) findCardByInstanceID(instanceID string) *CardInstance {
	for i := range e.State.Players {
		if card := e.findCardInstance(e.State.Players[i], instanceID); card != nil {
			return card
		}
	}
	return nil
}

func (e *Engine) discardFriendlyCandidate(playerID int, instanceID string) bool {
	ps := e.State.Players[playerID]
	for i, card := range ps.Hand {
		if card != nil && card.InstanceID == instanceID {
			return e.discardHandCardAt(playerID, i) != nil
		}
	}
	for i, card := range ps.Equipment {
		if card != nil && card.InstanceID == instanceID {
			e.moveEquipmentToGraveyard(playerID, i, card)
			return true
		}
	}
	for i, card := range ps.Skills {
		if card != nil && card.InstanceID == instanceID {
			ps.Skills[i] = nil
			e.addToGraveyard(playerID, e.leaveBattlefield(card))
			e.notifyCardStateChanges(CardStateChange{Card: card, LeftField: true})
			e.queueDeathTriggersWithData(card, playerID, nil)
			return true
		}
	}
	return false
}

func (e *Engine) destroyEnemyEquipment(playerID int, instanceID string) bool {
	for _, seat := range e.enemySeats(playerID) {
		for i, card := range e.State.Players[seat].Equipment {
			if card != nil && card.InstanceID == instanceID {
				e.moveEquipmentToGraveyard(seat, i, card)
				return true
			}
		}
	}
	return false
}

func (e *Engine) findEnemySkill(playerID int, id string) *CardInstance {
	for _, seat := range e.enemySeats(playerID) {
		if card := e.findSkill(e.State.Players[seat], id); card != nil {
			return card
		}
	}
	return nil
}

func (e *Engine) searchDeckToHand(playerID int, instanceID string) bool {
	return e.searchDeckCardToHand(playerID, instanceID) != nil
}

func (e *Engine) searchDeckCardToHand(playerID int, instanceID string) *CardInstance {
	return e.searchDeckCardToHandThen(playerID, instanceID, nil)
}

func (e *Engine) searchDeckCardToHandThen(playerID int, instanceID string, afterSearch func(*CardInstance)) *CardInstance {
	ps := e.State.Players[playerID]
	for i, card := range ps.Deck {
		if card != nil && card.InstanceID == instanceID && canFlipOrSearchCard(card) {
			ps.Deck = append(ps.Deck[:i], ps.Deck[i+1:]...)
			e.appendCardsToHand(playerID, []*CardInstance{card})
			e.shuffleDeck(playerID)
			e.emit(GameEvent{Type: "search_card", Player: playerID, Data: map[string]any{"card": cardToInfo(card)}})
			e.notifyCardSearchedThen(playerID, card, func() {
				if afterSearch != nil {
					afterSearch(card)
				}
				e.enforceImmediateHandLimitAfterHandGain(playerID)
			})
			return card
		}
	}
	return nil
}

func (e *Engine) flipDeckMatchesToHand(playerID int, count int, limit int, predicate func(*CardInstance) bool) []*CardInstance {
	return e.flipDeckMatchesToHandThen(playerID, count, limit, predicate, nil)
}

func (e *Engine) flipDeckMatchesToHandThen(playerID int, count int, limit int, predicate func(*CardInstance) bool, afterFlip func([]*CardInstance)) []*CardInstance {
	if count <= 0 {
		return nil
	}
	ps := e.State.Players[playerID]
	lookLimit := len(ps.Deck)
	if limit > 0 && limit < lookLimit {
		lookLimit = limit
	}
	drawn := make([]*CardInstance, 0, count)
	remaining := make([]*CardInstance, 0, len(ps.Deck))
	for i, card := range ps.Deck {
		withinLook := i < lookLimit
		if withinLook && len(drawn) < count && canFlipOrSearchCard(card) && (predicate == nil || predicate(card)) {
			drawn = append(drawn, card)
			continue
		}
		remaining = append(remaining, card)
	}
	ps.Deck = remaining
	e.appendCardsToHand(playerID, drawn)
	for _, card := range drawn {
		e.notifyCardDrawn(playerID, card)
	}
	if afterFlip != nil {
		afterFlip(drawn)
	}
	if e.State.PendingAction != nil {
		e.continueAfterPendingAction(func() {
			e.enforceImmediateHandLimitAfterHandGain(playerID)
		})
	} else {
		e.enforceImmediateHandLimitAfterHandGain(playerID)
	}
	e.shuffleDeck(playerID)
	e.emit(GameEvent{
		Type:   "flip_deck",
		Player: playerID,
		Data: map[string]any{
			"cards": cardsToInfo(drawn),
			"count": len(drawn),
			"limit": limit,
		},
	})
	return drawn
}

func canFlipOrSearchCard(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if b, ok := cardBehavior(card).(DeckSearchPermissionBehavior); ok {
		return b.CanBeFlippedOrSearched(card)
	}
	return true
}

func (e *Engine) drawFirstDeckMatch(playerID int, predicate func(*CardInstance) bool) *CardInstance {
	ps := e.State.Players[playerID]
	for i, card := range ps.Deck {
		if card == nil || !canFlipOrSearchCard(card) || (predicate != nil && !predicate(card)) {
			continue
		}
		ps.Deck = append(ps.Deck[:i], ps.Deck[i+1:]...)
		e.appendCardsToHand(playerID, []*CardInstance{card})
		e.emit(GameEvent{Type: "search_card", Player: playerID, Data: map[string]any{"card": cardToInfo(card)}})
		e.notifyCardSearched(playerID, card)
		e.enforceImmediateHandLimitAfterHandGain(playerID)
		return card
	}
	return nil
}

func (e *Engine) moveGraveyardCardToDeckTop(playerID int, instanceID string) bool {
	ps := e.State.Players[playerID]
	for i, card := range ps.Graveyard {
		if card == nil || card.InstanceID != instanceID {
			continue
		}
		ps.Graveyard = append(ps.Graveyard[:i], ps.Graveyard[i+1:]...)
		card.IsHorizontal = true
		delete(card.Statuses, enteredGraveyardTurnStatus)
		ps.Deck = append([]*CardInstance{card}, ps.Deck...)
		e.emit(GameEvent{Type: "effect_trigger", Player: playerID, Data: map[string]any{
			"effect": "graveyard_to_deck_top",
			"card":   cardToInfo(card),
		}})
		return true
	}
	return false
}

func (e *Engine) moveGraveyardCardToHand(playerID int, instanceID string) bool {
	ps := e.State.Players[playerID]
	for i, card := range ps.Graveyard {
		if card == nil || card.InstanceID != instanceID {
			continue
		}
		ps.Graveyard = append(ps.Graveyard[:i], ps.Graveyard[i+1:]...)
		card.IsHorizontal = true
		delete(card.Statuses, enteredGraveyardTurnStatus)
		e.addCardToHand(playerID, card)
		e.emit(GameEvent{Type: "effect_trigger", Player: playerID, Data: map[string]any{
			"effect": "graveyard_to_hand",
			"card":   cardToInfo(card),
		}})
		return true
	}
	return false
}

func resetCardForPublicSpecialZone(card *CardInstance) {
	if card == nil || card.Card == nil {
		return
	}
	if card.printedCard != nil {
		card.Card = card.printedCard
		card.printedCard = nil
	}
	card.fieldLife = nil
	card.copySource = nil
	card.publicCopyDonorID = ""
	card.learnPayment = nil
	card.usePayment = nil
	card.arcaneOnenessReveal = nil
	card.mindSeaRange = ""
	card.mindSeaRangeTurn = 0
	card.graveyardFromDeath = false
	card.spellTapPowerBonus = 0
	card.spellSacrificeAttack = 0
	card.spellSacrificePower = 0
	card.CurrentLife = card.Card.Life
	card.CurrentAttack = card.Card.Attack
	card.DamageTakenThisTurn = 0
	card.IsHorizontal = false
	card.Statuses = make(map[string]int)
	card.ElementsGainBonus = make(map[string]int)
	card.ElementsGainSet = nil
	card.PowerBonus = 0
	card.AttackBonus = 0
	card.TurnAttackBonus = 0
	card.IsSetCounter = false
	card.Position = nil
	card.SlotIndex = -1
	card.EnterTurn = 0
	card.BoundSkills = nil
	card.UnderCards = nil
	card.AttachedBehaviors = nil
	card.UsedThisTurn = 0
	card.UltimateUsed = false
	card.UsesRemaining = 0
}

func (e *Engine) shuffleDeck(playerID int) {
	deck := e.State.Players[playerID].Deck
	e.shuffleCards(deck)
	e.triggerRoseProphetAfterOpponentShuffle(playerID)
}

func (e *Engine) hasAnyEquipment(playerID int) bool {
	for _, card := range e.State.Players[playerID].Equipment {
		if card != nil {
			return true
		}
	}
	return false
}

func resetCard(card *CardInstance) {
	if card != nil {
		card.IsHorizontal = false
	}
}

func isNonHeroFireCard(card *CardInstance) bool {
	return card != nil && !card.Card.IsHero() && card.Card.Category == model.ElementFire
}

func isFireCompanionWithCostAboveFour(card *CardInstance) bool {
	return card != nil && card.Card.IsCompanion() && card.Card.Category == model.ElementFire && totalElementCost(card.Card.ElementsCost) >= 4
}

func isFireCompanion(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.IsCompanion() && card.Card.Category == model.ElementFire
}

func isEarthCompanionWithCostAboveFive(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.IsCompanion() && card.Card.Category == model.ElementEarth && totalElementCost(card.Card.ElementsCost) > 5
}

func isLightSpirit(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.IsCompanion() && card.Card.Category == model.ElementLight && hasCardTag(card.Card, "精灵")
}

func isShadowCompanionWithDeathrattle(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.IsCompanion() && card.Card.Category == model.ElementShadow && cardHasActiveDeathrattle(card)
}

func isAirEquipment(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.IsItem() && card.Card.Category == model.ElementAir && cards.IsEquipment(card.Card.Number)
}

func hasCardTag(card *model.Card, tag string) bool {
	return card != nil && strings.Contains(card.Tag, tag)
}

func (e *Engine) isLowCostCombatSpell(ps *PlayerState, card *CardInstance) bool {
	return card != nil && isCombatSpellCard(card.Card) && totalElementCost(e.effectiveSkillUseCost(ps, card)) < 3
}

func totalElementCost(cost map[string]int) int {
	total := 0
	for _, amount := range cost {
		if amount > 0 {
			total += amount
		}
	}
	return total
}
