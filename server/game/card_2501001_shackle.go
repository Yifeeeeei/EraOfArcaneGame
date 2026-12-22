package game

import "errors"

type Card2501001Shackle struct{ AlwaysActive }

func (Card2501001Shackle) ID() string { return "2501001" }

func (Card2501001Shackle) Name() string { return "桎梏" }

func (Card2501001Shackle) ValidateItemUse(*EffectContext) error {
	return errors.New("桎梏仅在起始手牌以外抽到时触发，无法主动使用")
}

func (Card2501001Shackle) OnSelfDraw(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil {
		return nil
	}
	if initial, _ := ctx.ExtraData["initial_hand"].(bool); initial {
		return nil
	}
	e := ctx.Engine
	// A draw observer such as Thunder Drum can still be waiting for its
	// reveal choice. Keep this card in hand until that choice resolves.
	e.runResolution("shackle draw", func() {
		card, i := e.State.Players[ctx.PlayerID].FindHandCard(ctx.Source.InstanceID)
		if card != ctx.Source {
			return
		}
		// The public discard reveals the shackle. An opening copy stays hidden.
		e.discardHandCardAt(ctx.PlayerID, i)
		e.SetPendingAction(ctx.PlayerID, "shackle_draw", "桎梏:是否再抽1张牌",
			[]map[string]any{{"instance_id": "draw", "name": "抽1张牌", "zone": "choice"}}, 0, 1,
			func(selected []string) {
				if firstSelected(selected) == "draw" {
					e.drawCards(ctx.PlayerID, 1)
				}
			})
	})
	return nil
}
