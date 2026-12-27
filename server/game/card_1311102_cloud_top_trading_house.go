package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card1311102CloudTopTradingHouse struct{ AlwaysActive }

func (Card1311102CloudTopTradingHouse) ID() string   { return "1311102" }
func (Card1311102CloudTopTradingHouse) Name() string { return "云顶商行 克罗斯" }

func (Card1311102CloudTopTradingHouse) BoardAuraActive(ctx *EffectContext) bool {
	return len(ctx.Engine.State.Players[ctx.PlayerID].Deck) == 0
}

func (Card1311102CloudTopTradingHouse) DrawFromEmptyDeck(ctx *EffectContext, n int, complete func([]*CardInstance)) {
	maxDraw := min(n, len(ctx.Engine.State.Players[ctx.OpponentID].Deck))
	if maxDraw <= 0 {
		complete(nil)
		return
	}
	choices := make([]map[string]any, 0, maxDraw)
	counts := make(map[string]int, maxDraw)
	for count := 1; count <= maxDraw; count++ {
		id := fmt.Sprintf("draw:%d", count)
		counts[id] = count
		choices = append(choices, map[string]any{"instance_id": id, "name": fmt.Sprintf("从对手卡组抽%d张", count), "zone": "choice"})
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "cloud_top_optional_draw", "云顶商行 克罗斯:可以改从对手卡组抽牌", choices, 0, 1, func(selected []string) {
		complete(ctx.Engine.drawCardsFromOpponentDeckAsNeutral(ctx.PlayerID, counts[firstSelected(selected)]))
	})
}
func (e *Engine) drawCardsFromOpponentDeckAsNeutral(playerID int, n int) []*CardInstance {
	if e == nil || n <= 0 || playerID < 0 || playerID >= len(e.State.Players) {
		return nil
	}
	ps := e.State.Players[playerID]
	opponent := e.State.Players[e.opponentID(playerID)]
	drawn := make([]*CardInstance, 0, n)
	for i := 0; i < n && len(opponent.Deck) > 0; i++ {
		card := opponent.Deck[0]
		opponent.Deck = opponent.Deck[1:]
		card.OwnerID = playerID
		card.Statuses[StatusEntryCostNeutralAmount] = totalElementCost(card.Card.ElementsCost)
		setElementsGain(card, map[string]int{model.ElementArcane: totalElementCost(card.Card.ElementsGain)})
		card.ElementsGainBonus = make(map[string]int)
		ps.Hand = append(ps.Hand, card)
		drawn = append(drawn, card)
	}
	if len(drawn) > 0 {
		e.emit(GameEvent{
			Type:   "cloud_top_trading_house_draw",
			Player: -1,
			Data: map[string]any{
				"player": playerID,
				"count":  len(drawn),
			},
		})
	}
	return drawn
}
