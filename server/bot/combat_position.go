package bot

import (
	"eraofarcane/game"
)

type combatPosition struct {
	state
	options      map[string]game.DecisionCard
	available    map[string]int
	enemyDefense int
}

func findCard(cards []*card, cardNumber string) *card {
	for _, c := range cards {
		if c != nil && c.Number == cardNumber {
			return c
		}
	}
	return nil
}

func (d combatPosition) payable(cost map[string]int) bool {
	_, ok := payment(d.state, d.available, cost)
	return ok
}

func publicDefensePower(s state) int {
	if s.EnemyDefensePower != nil {
		return *s.EnemyDefensePower
	}
	available := plus(s.Opponent.Elements, nil)
	for _, c := range s.Opponent.field() {
		if c != nil && !c.Horizontal && c.Statuses["眩晕"] == 0 {
			available = plus(available, c.Gain)
		}
	}
	return publicDefense(s.Opponent, available)
}
