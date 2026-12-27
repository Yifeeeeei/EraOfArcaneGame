package game

import "slices"

// A search shows the printed face once. In particular, do not put the card
// in RevealedHand: that would reveal how long it stays in hand and could
// identify a later face-down play. Do not serialize statuses or instance IDs.
func searchCardFace(card *CardInstance) map[string]any {
	c := card.Card
	return map[string]any{
		"number": c.Number, "name": c.Name, "type": c.Type,
		"category": c.Category, "tag": c.Tag, "output_path": c.OutputPath,
	}
}

// A delayed search can resolve after the source has moved. Compare IDs too:
// moving to another zone may leave the effect holding the old field object.
func (e *Engine) publicSearchSource(source *CardInstance) bool {
	if source == nil || source.Card == nil || source.IsSetCounter {
		return false
	}
	same := func(c *CardInstance) bool { return c != nil && c.InstanceID == source.InstanceID }
	for _, p := range e.State.Players {
		if p == nil {
			continue
		}
		if !p.RevealedHand[source.InstanceID] && slices.ContainsFunc(p.Hand, same) {
			return false
		}
		for _, cards := range [][]*CardInstance{p.Deck, p.SkillPool, p.Exile, p.ExtraDeck} {
			if slices.ContainsFunc(cards, same) {
				return false
			}
		}
		for _, item := range p.Equipment {
			if same(item) && item.IsSetCounter {
				return false
			}
		}
	}
	return true
}

// Call after moving the card and finalizing the deck order. A reveal,
// counter or forced discard may change the hand before the next choice.
func (e *Engine) notifyCardSearchedThen(playerID int, card *CardInstance, after func(), source ...*CardInstance) {
	if card == nil || card.Card == nil {
		return
	}
	face := searchCardFace(card)
	// The public log opens a read-only card, even if its image is unavailable.
	face["description"] = card.Card.Description
	face["elements_cost"] = card.Card.ElementsCost
	face["elements_expense"] = card.Card.ElementsExpense
	face["elements_gain"] = card.Card.ElementsGain
	face["life"] = card.Card.Life
	face["attack"] = card.Card.Attack
	face["power"] = card.Card.Power
	data := map[string]any{"player": playerID, "card": face}
	origin := e.effectSource.state()
	if len(source) != 0 {
		origin = source[0]
	}
	if e.publicSearchSource(origin) {
		data["source"] = searchCardFace(origin)
	}
	e.emit(GameEvent{Type: "search_reveal", Player: -1, Data: data})
	e.recordDraw(playerID, card, true, after, func() {
		e.enforceImmediateHandLimitAfterHandGain(playerID)
	})
}
