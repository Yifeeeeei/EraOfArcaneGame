package game

import "eraofarcane/model"

type Card1011101CollectorCoralFenlo struct{ AlwaysActive }

func (Card1011101CollectorCoralFenlo) ID() string   { return "1011101" }
func (Card1011101CollectorCoralFenlo) Name() string { return "收藏家 珊瑚 芬洛" }

func (c Card1011101CollectorCoralFenlo) OnCardEnter(ctx *EffectContext) error {
	equipped, _ := ctx.ExtraData["equipped"].(bool)
	player, ok := ctx.ExtraData["entered_player"].(int)
	if equipped && ok {
		c.onOwnItem(ctx, player)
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
	ps := e.State.Players[ctx.PlayerID]
	var candidates []map[string]any
	for _, card := range ps.Deck {
		// This rearranges the deck. It leaves the chosen item to be drawn normally.
		if card != nil && card.Card.IsItem() {
			candidates = append(candidates, candidateInfo(card, "deck", "own"))
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingAction(ctx.PlayerID, "collector_item_to_top", "收藏家 珊瑚 芬洛:选择1张道具牌放到牌库顶", candidates, 1, 1, func(selected []string) {
		e.moveDeckCardToTop(ctx.PlayerID, func(card *CardInstance) bool {
			return card.InstanceID == firstSelected(selected) && card.Card.IsItem()
		})
	})
	return nil
}
