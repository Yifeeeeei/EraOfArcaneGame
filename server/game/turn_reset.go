package game

func (e *Engine) resetCards(ps *PlayerState) {
	e.resetCardOrientations(ps)
	e.refreshTurnAbilityUses(ps)
}

func (e *Engine) resetCardOrientations(ps *PlayerState) {
	for _, card := range e.ruleSources(ps) {
		e.resetCard(card)
	}
}

func (e *Engine) refreshTurnAbilityUses(ps *PlayerState) {
	for _, card := range e.ruleSources(ps) {
		card.UsedThisTurn = 0
	}
}

func (e *Engine) refreshElements(ps *PlayerState) {
	for elem := range ps.Elements {
		ps.Elements[elem] = 0
	}
}
