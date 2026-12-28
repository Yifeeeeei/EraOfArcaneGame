package game

import "eraofarcane/model"

// Callers that inspect drawn cards must use drawCardsThen: an optional
// replacement can finish only after the player's choice has resolved.
func (e *Engine) drawCards(playerID int, n int) []*CardInstance {
	var result []*CardInstance
	e.drawCardsThen(playerID, n, func(drawn []*CardInstance) { result = drawn })
	return result
}
func (e *Engine) drawCardsThen(playerID int, n int, complete func([]*CardInstance)) {
	if n <= 0 {
		if complete != nil {
			complete(nil)
		}
		return
	}
	ps := e.State.Players[playerID]
	parent := e.triggerBatch
	drawn := ps.DrawCards(n)
	for _, card := range drawn {
		e.notifyCardDrawn(playerID, card)
	}
	finish := func(extra []*CardInstance) {
		for _, card := range extra {
			e.notifyCardDrawn(playerID, card)
		}
		drawn = append(drawn, extra...)
		if e.shouldImmediatelyEnforceHandLimit(playerID) {
			// Wait for all draws in this group. Only the enclosing batch can
			// defer them; a new batch opened by a draw owns its own follow-ups.
			check := func() { e.enforceImmediateHandLimitAfterHandGain(playerID) }
			if parent != nil && parent == e.triggerBatch && parent.spell == e.State.PendingSpell && len(parent.later) > 0 {
				parent.later = append(parent.later, check)
			} else {
				e.runResolution("draw hand limit", check)
			}
		}
		if complete != nil {
			complete(drawn)
		}
	}
	if len(drawn) < n && len(ps.Deck) == 0 {
		for _, source := range e.getAllFieldCards(ps) {
			if source == nil || e.hasEffectiveStatus(source, StatusPetrify) {
				continue
			}
			if behavior, ok := cardBehavior(source).(EmptyDeckDrawBehavior); ok && behavior.HasActiveEmptyDeckDraw(source) {
				behavior.DrawFromEmptyDeck(e.skillContext(playerID, source), n-len(drawn), finish)
				return
			}
		}
	}
	finish(nil)
}

func (e *Engine) addCardToHand(playerID int, card *CardInstance) bool {
	return e.addCardsToHand(playerID, []*CardInstance{card}) > 0
}

func (e *Engine) addCardsToHand(playerID int, cards []*CardInstance) int {
	added := e.appendCardsToHand(playerID, cards)
	if added > 0 {
		e.enforceImmediateHandLimitAfterHandGain(playerID)
	}
	return added
}

func (e *Engine) appendCardsToHand(playerID int, cards []*CardInstance) int {
	if playerID < 0 || playerID >= len(e.State.Players) {
		return 0
	}
	ps := e.State.Players[playerID]
	if ps == nil {
		return 0
	}
	added := 0
	for _, card := range cards {
		if card == nil {
			continue
		}
		e.countCard(playerID, card, "hand")
		ps.Hand = append(ps.Hand, card)
		added++
	}
	return added
}

func (e *Engine) enforceImmediateHandLimitAfterHandGain(playerID int) bool {
	if !e.shouldImmediatelyEnforceHandLimit(playerID) {
		return false
	}
	return e.promptDiscardToHandLimit(playerID, nil)
}

func (e *Engine) millTopDeckCards(playerID int, n int) []*CardInstance {
	if n <= 0 {
		return nil
	}
	ps := e.State.Players[playerID]
	if ps == nil {
		return nil
	}
	count := min(n, len(ps.Deck))
	milled := make([]*CardInstance, 0, count)
	for i := 0; i < count; i++ {
		card := ps.Deck[0]
		ps.Deck = ps.Deck[1:]
		e.addToGraveyard(playerID, card)
		milled = append(milled, card)
		e.emit(GameEvent{Type: "discard", Player: playerID, Data: map[string]any{"card": cardToInfo(card)}})
	}
	return milled
}

func (e *Engine) notifyCardDrawn(playerID int, card *CardInstance) {
	e.recordDraw(playerID, card, false)
}

// Search is a draw with a specific private log entry. All observers see the
// same draw, so the player can order search and draw effects together.
func (e *Engine) recordDraw(playerID int, card *CardInstance, searched bool, after ...func()) {
	if e.State.Phase != PhaseMulligan {
		e.countCard(playerID, card, "hand")
	}
	if card == nil {
		return
	}
	ps := e.State.Players[playerID]
	if ps.DrawnTurn == nil {
		ps.DrawnTurn = make(map[string]int)
	}
	if cardRevealsOnDraw(card) {
		ps.RevealedHand[card.InstanceID] = true
	}
	ps.DrawnTurn[card.InstanceID] = e.State.TurnNumber
	ps.DrawCountThisTurn++
	for _, seat := range e.enemySeats(playerID) {
		opponent := e.State.Players[seat]
		for _, modifier := range opponent.TempModifiers {
			if modifier.Type == TempModRoyalTax {
				opponent.Elements[model.ElementArcane] += modifier.Amount
			}
		}
	}
	eventType := "draw_card"
	if searched {
		eventType = "search_card"
	}
	e.emit(GameEvent{
		Type:   eventType,
		Player: playerID,
		Data:   map[string]any{"card": cardToInfo(card)},
	})
	data := map[string]any{
		"drawn_card":           card,
		"drawn_player":         playerID,
		"searched":             searched,
		"draw_count_this_turn": ps.DrawCountThisTurn,
		"initial_hand":         e.State.Phase == PhaseWaitingPlayers || e.State.Phase == PhaseMulligan,
	}
	if h, ok := cardBehavior(card).(OnSelfDrawBehavior); ok && h.HasActiveDraw(card) {
		// A reveal must see the drawn card before its own effect can discard it.
		selfDraw := func() {
			_ = h.OnSelfDraw(&EffectContext{
				Engine:     e,
				Source:     card,
				PlayerID:   playerID,
				OpponentID: e.opponentID(playerID),
				ExtraData:  data,
			})
		}
		after = append([]func(){selfDraw}, after...)
	}
	e.triggerAllFields(TriggerOnDraw, playerID, card, data, after...)
}
