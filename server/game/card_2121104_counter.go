package game

import (
	"fmt"

	"eraofarcane/model"
)

func (Card2121104FireRebirthScroll) CounterTriggers() []EffectTrigger {
	return []EffectTrigger{TriggerOnTurnEnd}
}

func (Card2121104FireRebirthScroll) CanTriggerCounter(ctx *CounterContext) bool {
	return ctx.Event.Trigger == TriggerOnTurnEnd && ctx.EventIsEnemy() &&
		len(ctx.Engine.rebirthScrollReviveCandidates(ctx.Source.OwnerID)) > 0
}

type Card2121104FireRebirthScroll struct{ AlwaysActive }

func (Card2121104FireRebirthScroll) ID() string { return "2121104" }

func (Card2121104FireRebirthScroll) Name() string { return "浴火重生卷轴" }

func (Card2121104FireRebirthScroll) OnTurnEnd(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil {
		return nil
	}
	// Only a paid reveal resolves this counter; a set card is never a passive
	// turn-end effect. The revived companion, rather than the scroll, is free.
	if ctx.Source.IsSetCounter || intFromData(ctx.ExtraData, "ended_player", ctx.Engine.State.CurrentTurn) != ctx.OpponentID {
		return nil
	}
	candidates := ctx.Engine.rebirthScrollReviveCandidates(ctx.PlayerID)
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) == 1 {
		ctx.Engine.promptFireRebirthScrollPosition(ctx.PlayerID, ctx.Source, candidates[0].InstanceID)
		return nil
	}
	choices := make([]map[string]any, 0, len(candidates))
	for _, card := range candidates {
		info := cardToInfo(card)
		info["zone"] = "graveyard"
		info["side"] = "own"
		choices = append(choices, info)
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "fire_rebirth_scroll",
		"浴火重生卷轴:选择1个本回合死亡的友方火焰伙伴复活", choices, 1, 1,
		func(selected []string) {
			ctx.Engine.promptFireRebirthScrollPosition(ctx.PlayerID, ctx.Source, firstSelected(selected))
		})
	return nil
}

var _ OnTurnEndBehavior = Card2121104FireRebirthScroll{}

func (e *Engine) promptFireRebirthScrollPosition(playerID int, source *CardInstance, instanceID string) {
	card := e.State.Players[playerID].graveyardCard(instanceID)
	if !e.recentFireRebirthCandidate(card) {
		return
	}
	// The counter has already paid and is discarded before the player answers.
	e.chooseEffectEntry(playerID, card, nil, nil, "fire_rebirth_scroll_position",
		"浴火重生卷轴:选择复活位置", func(pos Position, materials []*CardInstance) error {
			if !e.recentFireRebirthCandidate(card) {
				return fmt.Errorf("浴火重生卷轴的复活目标已经失效")
			}
			if err := e.commitRevival(playerID, revival{card: card}, pos, materials, nil); err != nil {
				return err
			}
			card.IsHorizontal = false
			e.emit(GameEvent{
				Type:   "fire_rebirth_scroll_revive",
				Player: -1,
				Data: map[string]any{
					"player":   playerID,
					"source":   cardToInfo(source),
					"revived":  instanceID,
					"position": pos,
					"count":    1,
				},
			})
			return nil
		})
}

func (e *Engine) recentFireRebirthCandidate(card *CardInstance) bool {
	return revivableCompanion(card) && card.Card.Category == model.ElementFire &&
		card.graveyardFromDeath && card.Statuses[enteredGraveyardTurnStatus] == e.State.TurnNumber
}

func (e *Engine) rebirthScrollReviveCandidates(playerID int) []*CardInstance {
	if e == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return nil
	}
	ps := e.State.Players[playerID]
	candidates := make([]*CardInstance, 0)
	for _, card := range ps.Graveyard {
		if e.recentFireRebirthCandidate(card) && e.canEffectEntry(playerID, card, nil, nil) {
			candidates = append(candidates, card)
		}
	}
	return candidates
}
