package game

type Card1311001Roc struct{ AlwaysActive }

func (Card1311001Roc) ID() string { return "1311001" }

func (Card1311001Roc) Name() string { return "大鹏" }

func (Card1311001Roc) OnEnter(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	top := ps.Deck[:min(8, len(ps.Deck))]
	if len(top) > 0 {
		// Expose only printed faces. A persistent instance ID could identify
		// the same card after the shuffle or a later face-down play.
		faces := make([]map[string]any, 0, len(top))
		for _, card := range top {
			if card != nil && card.Card != nil {
				faces = append(faces, searchCardFace(card))
			}
		}
		data := map[string]any{"player": ctx.PlayerID, "cards": faces}
		if ctx.Engine.publicSearchSource(ctx.Source) {
			data["source"] = searchCardFace(ctx.Source)
		}
		ctx.Engine.emit(GameEvent{Type: "deck_reveal", Player: -1, Data: data})
	}
	drawn := make([]*CardInstance, 0)
	remaining := make([]*CardInstance, 0, len(ps.Deck))
	for i, card := range ps.Deck {
		if i < len(top) && card != nil && card.Card != nil && totalCost(card.Card.ElementsCost) < 3 {
			drawn = append(drawn, card)
			continue
		}
		remaining = append(remaining, card)
	}
	ps.Deck = remaining
	ctx.Engine.appendCardsToHand(ctx.PlayerID, drawn)
	for _, card := range drawn {
		if ps.DiscardAtTurnEnd == nil {
			ps.DiscardAtTurnEnd = make(map[string]bool)
		}
		ps.DiscardAtTurnEnd[card.InstanceID] = true
		ctx.Engine.notifyCardDrawn(ctx.PlayerID, card)
	}
	ctx.Engine.shuffleDeck(ctx.PlayerID)
	ctx.Engine.runResolution("roc draw cleanup", func() { ctx.Engine.enforceImmediateHandLimitAfterHandGain(ctx.PlayerID) })
	return nil
}
