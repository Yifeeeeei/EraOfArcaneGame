package game

import (
	"eraofarcane/model"
	"sort"
)

type Card1011101CollectorCoralFenlo struct{ AlwaysActive }

func (Card1011101CollectorCoralFenlo) ID() string   { return "1011101" }
func (Card1011101CollectorCoralFenlo) Name() string { return "收藏家 珊瑚 芬洛" }

func (Card1011101CollectorCoralFenlo) MatchesCardEntry(ctx *EffectContext) bool {
	equipped, _ := ctx.ExtraData["equipped"].(bool)
	player, ok := ctx.ExtraData["entered_player"].(int)
	return equipped && ok && player == ctx.PlayerID && ctx.Target != nil && ctx.Target.Card.IsItem() && triggeredTurnAvailable(ctx.Source)
}

func (c Card1011101CollectorCoralFenlo) OnCardEnter(ctx *EffectContext) error {
	if c.MatchesCardEntry(ctx) {
		c.onOwnItem(ctx, ctx.PlayerID)
	}
	return nil
}

func (c Card1011101CollectorCoralFenlo) OnItemCommitted(ctx *EffectContext) {
	c.onOwnItem(ctx, ctx.PlayerID)
}

func (Card1011101CollectorCoralFenlo) onOwnItem(ctx *EffectContext, player int) {
	if ctx.PlayerID == player && ctx.Target != nil && ctx.Target.Card.IsItem() && useTriggeredTurn(ctx.Source) {
		ctx.Engine.State.Players[player].GainElements(map[string]int{model.ElementArcane: 1})
	}
}

func (Card1011101CollectorCoralFenlo) OnDeath(ctx *EffectContext) error {
	e := ctx.Engine
	e.runResolution("collector topdeck", func() {
		promptCollectorItemToTop(e, ctx.PlayerID)
	}, func() {
		promptCollectorItemToTop(e, ctx.OpponentID)
	})
	return nil
}

func promptCollectorItemToTop(e *Engine, playerID int) {
	if !e.liveSeat(playerID) {
		return
	}
	var candidates []map[string]any
	for _, card := range e.State.Players[playerID].Deck {
		// The selected item stays in the deck for the next normal draw.
		if card != nil && card.Card.IsItem() {
			candidates = append(candidates, candidateInfo(card, "deck", "own"))
		}
	}
	if len(candidates) == 0 {
		return
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i]["instance_id"].(string) < candidates[j]["instance_id"].(string)
	})
	e.SetPendingAction(playerID, "collector_item_to_top", "收藏家 珊瑚 芬洛:选择1张道具牌放到牌库顶", candidates, 1, 1, func(selected []string) {
		e.moveDeckCardToTop(playerID, func(card *CardInstance) bool {
			return card.InstanceID == firstSelected(selected) && card.Card.IsItem()
		}, false)
	})
}
