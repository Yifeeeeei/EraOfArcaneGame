package game

// Call after moving the card and finalizing the deck order. A reveal,
// counter or forced discard may change the hand before the next choice.
func (e *Engine) notifyCardSearchedThen(playerID int, card *CardInstance, after func()) {
	e.recordDraw(playerID, card, true)
	e.runResolution("after card searched", after, func() {
		e.enforceImmediateHandLimitAfterHandGain(playerID)
	})
}
