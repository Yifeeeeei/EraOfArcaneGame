package game

const enteredGraveyardTurnStatus = "entered_graveyard_turn"

// Only heroes observe the opponent's graveyard here. Discards, milling
// and item use all reach this point, even when no use trigger fires.
type EnemyGraveyardHero interface {
	HasActiveEnemyGraveyardEntry(*CardInstance) bool
	OnEnemyGraveyardEntry(*EffectContext)
}

func (e *Engine) addToGraveyard(playerID int, card *CardInstance) {
	if e == nil || card == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return
	}
	ps := e.State.Players[playerID]
	if ps == nil {
		return
	}
	if card.Statuses == nil {
		card.Statuses = make(map[string]int)
	}
	card.Statuses[enteredGraveyardTurnStatus] = e.State.TurnNumber
	card.graveyardFromDeath = false
	ps.Graveyard = append(ps.Graveyard, card)
	e.State.CardEnteredGraveyardThisTurn = true
	for owner, observer := range e.State.Players {
		if !e.isEnemy(owner, playerID) || !e.liveSeat(owner) {
			continue
		}
		hero := observer.Hero
		h, ok := cardBehavior(hero).(EnemyGraveyardHero)
		if !ok || !h.HasActiveEnemyGraveyardEntry(hero) || e.hasEffectiveStatus(hero, StatusPetrify) {
			continue
		}
		h.OnEnemyGraveyardEntry(&EffectContext{
			Engine: e, PlayerID: owner, OpponentID: playerID, Source: hero, Target: card,
		})
	}
}

func (e *Engine) clearGraveyardTurnTracking() {
	if e == nil {
		return
	}
	e.State.CardEnteredGraveyardThisTurn = false
	for _, ps := range e.State.Players {
		if ps == nil {
			continue
		}
		for _, card := range ps.Graveyard {
			if card != nil && card.Statuses != nil {
				delete(card.Statuses, enteredGraveyardTurnStatus)
			}
		}
	}
}
