package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card1111101SupremeQueenDailinCeltic struct{ AlwaysActive }

func (Card1111101SupremeQueenDailinCeltic) ID() string { return "1111101" }

func (Card1111101SupremeQueenDailinCeltic) Name() string { return "无上女王 黛琳 凯尔特" }

func (Card1111101SupremeQueenDailinCeltic) OnEnter(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || ctx.Source.Position == nil {
		return nil
	}
	markTemporaryDamageAndNegativeImmunity(ctx.Engine, ctx.Source)
	center := ctx.Source.Position
	zone := effectEntry{player: ctx.PlayerID, center: center}
	free := len(zone.positions(ctx.Engine, nil))
	maxSummons := free
	candidates := ctx.Engine.friendlyHandCards(ctx.PlayerID, func(card *CardInstance) bool {
		if card == nil || card.Card == nil || !card.Card.IsCompanion() || card.Card.Category != model.ElementFire {
			return false
		}
		entry := effectEntry{player: ctx.PlayerID, card: card, center: center}
		choices, _, ok := entry.options(ctx.Engine)
		if ok && len(choices) > 0 {
			// A devour payment may free one or more adjacent spaces.
			possible := free
			for _, choice := range choices {
				if choice["entry_opens_position"] == true {
					possible++
				}
			}
			maxSummons = max(maxSummons, possible)
		}
		return ok
	})
	if len(candidates) == 0 {
		return nil
	}
	if maxSummons > len(candidates) {
		maxSummons = len(candidates)
	}
	ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "supreme_queen_summon_cards",
		"无上女王 黛琳 凯尔特:选择火焰伙伴召唤到相邻位置", candidates, 0, maxSummons,
		nil, false, func(selected []string, _ map[string]any) error {
			ctx.Engine.continueSupremeQueenSummons(ctx, selected, 0)
			return nil
		})
	return nil
}

func markTemporaryDamageAndNegativeImmunity(e *Engine, card *CardInstance) {
	if e == nil || card == nil {
		return
	}
	card.Statuses[temporaryDamageAndNegativeImmunityUntilStatus] = e.turnOrdinal() + 1
}

func (e *Engine) continueSupremeQueenSummons(ctx *EffectContext, selected []string, index int) {
	if e == nil || ctx == nil || ctx.Source == nil || index >= len(selected) {
		return
	}
	card := e.findFriendlyHandCard(ctx.PlayerID, selected[index])
	if card == nil || card.Card == nil || !card.Card.IsCompanion() || card.Card.Category != model.ElementFire {
		e.continueSupremeQueenSummons(ctx, selected, index+1)
		return
	}
	if ctx.Source.Position == nil {
		return
	}
	if !e.chooseEffectEntry(ctx.PlayerID, card, nil, ctx.Source.Position, "supreme_queen_summon_position",
		fmt.Sprintf("无上女王 黛琳 凯尔特:选择%s的召唤位置", card.Card.Name), func(pos Position, materials []*CardInstance) error {
			if e.findFriendlyHandCard(ctx.PlayerID, card.InstanceID) != card {
				return fmt.Errorf("invalid queen summon card")
			}
			e.removeFriendlyHandCard(ctx.PlayerID, card.InstanceID)
			deaths := e.spendEntryDevour(ctx.PlayerID, materials)
			markTemporaryDamageAndNegativeImmunity(e, card)
			e.commitCompanionEntry(ctx.PlayerID, card, pos, true, nil, deaths...)
			e.runResolution("continue queen summons", func() {
				e.continueSupremeQueenSummons(ctx, selected, index+1)
			})
			return nil
		}) {
		// An earlier summon may already have spent this card's materials.
		e.continueSupremeQueenSummons(ctx, selected, index+1)
	}
}

func (e *Engine) removeFriendlyHandCard(playerID int, instanceID string) *CardInstance {
	if e == nil || instanceID == "" || playerID < 0 || playerID >= len(e.State.Players) {
		return nil
	}
	ps := e.State.Players[playerID]
	for i, card := range ps.Hand {
		if card != nil && card.InstanceID == instanceID {
			ps.Hand = append(ps.Hand[:i], ps.Hand[i+1:]...)
			delete(ps.RevealedHand, card.InstanceID)
			return card
		}
	}
	return nil
}
