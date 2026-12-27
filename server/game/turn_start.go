package game

import (
	"fmt"
)

// handleMulligan handles the mulligan (redraw) action
func (e *Engine) handleMulligan(playerID int, action ActionMessage) error {
	if e.State.Phase != PhaseMulligan {
		return fmt.Errorf("not in mulligan phase")
	}
	if e.State.MulliganDone[playerID] {
		return fmt.Errorf("already submitted mulligan")
	}

	ps := e.State.Players[playerID]
	keep, ok := action.Data["keep"].(bool)
	if !ok {
		return fmt.Errorf("请选择保留手牌或全部重抽")
	}

	if !keep {
		// Redraw to the same starting hand size. Raven starts with one extra card,
		// so its mulligan should also redraw that extra card.
		ps.Deck = append(ps.Deck, ps.Hand...)
		ps.Hand = make([]*CardInstance, 0)
		e.shuffleCards(ps.Deck)
		drawn := e.drawCards(playerID, e.initialHandSizeForPlayer(ps))
		ps.redrawsRemaining--
		e.emit(GameEvent{
			Type:   "mulligan_redraw",
			Player: playerID,
			Data: map[string]any{
				"cards": cardsToInfo(drawn),
				"count": len(drawn),
			},
		})
		if ps.redrawsRemaining > 0 {
			// Another seat may still submit from the original snapshot. This
			// seat must see its new hand before spending the next redraw.
			ps.lastRedrawRevision = e.revision + 1
			return nil
		}
	}

	ps.redrawsRemaining = 0
	e.State.MulliganDone[playerID] = true

	e.emit(GameEvent{
		Type:   "mulligan_done",
		Player: playerID,
		Data:   map[string]any{"player": playerID},
	})

	for _, seat := range e.livingSeats() {
		if !e.State.MulliganDone[seat] {
			return nil
		}
	}
	e.startGame()
	return nil
}

// startGame begins the actual game
func (e *Engine) startGame() { e.startGameAt(1) }

// Authored openings must use the same round for triggers, events and state.
func (e *Engine) startGameAt(round int) {
	e.State.CurrentTurn = e.State.FirstPlayer
	e.State.TurnNumber = round
	e.State.IsFirstTurn = round == 1

	e.emit(GameEvent{
		Type:   "game_start",
		Player: -1,
		Data: map[string]any{
			"first_player": e.State.FirstPlayer,
		},
	})

	e.startTurn()
}

// startTurn begins a new turn for the current player
func (e *Engine) startTurn() {
	e.clearDamageTakenThisTurn()
	for _, owner := range e.State.Players {
		if owner == nil {
			continue
		}
		// Both sides can draw on either turn. TurnNumber alone only counts
		// rounds, so the second player's turn must start a fresh count too.
		owner.archiveTurnDraws(e.isOwnTurn(owner.PlayerID))
		owner.DrawCountThisTurn = 0
		clear(owner.DrawnTurn)
		owner.drewAtTurnStart = false
		for _, card := range e.getAllFieldCards(owner) {
			if seat := card.Statuses[scatterAwayUntilPlayerStartStatus]; seat > 0 && e.isOwnTurn(seat-1) {
				delete(card.Statuses, scatterAwayUntilPlayerStartStatus)
			}
		}
	}

	if e.isTeamGame() {
		e.startTeamTurn()
		return
	}
	e.State.Phase = PhaseTurnStart
	if e.adventure != nil {
		e.startAdventureTurn()
	}
	ps := e.State.Players[e.State.CurrentTurn]
	clearSpellCastTracking(ps)
	e.clearGraveyardTurnTracking()
	ps.DiscardedHandCountThisTurn = 0

	// Elements are cleared at the end of their owner's turn. Start turn should
	// not be the rule point that removes remaining elements.
	e.applyTurnStartTemporaryModifiers(ps)

	e.runResolution("turn start",
		func() { e.resolveTurnStartObservers(ps.PlayerID) },
		func() {
			e.continuePreDrawTurnStartEffects(ps, e.ruleSources(ps), 0, e.continueStartTurnAfterPreDraw)
		},
		// End the draw step even if no card was drawn. Complete its choices
		// and deaths before collecting the surviving player's prayers.
		e.settleTurnDeaths,
		func() { e.continueStartTurnAfterDraw(ps) },
		func() { e.triggerPrayerAbilities(ps.PlayerID) },
		func() {
			e.State.Phase = PhaseMain
			if e.adventure != nil {
				e.adventureMainPhase()
			}
		},
	)
}

type turnStartObserver interface {
	OnTurnStartFor(*EffectContext, int)
}

func (e *Engine) resolveTurnStartObservers(playerID int) {
	var steps []func()
	var group []orderedTrigger
	for _, seat := range e.livingSeats() {
		for _, card := range e.ruleSources(e.State.Players[seat]) {
			if observer, ok := cardBehavior(card).(turnStartObserver); ok {
				resolve := func() {
					if e.liveSeat(playerID) && e.cardStillOnField(card) && !e.hasEffectiveStatus(card, StatusPetrify) {
						observer.OnTurnStartFor(e.skillContext(seat, card), playerID)
					}
				}
				if e.manualTriggerOrder() {
					if !card.IsSetCounter && !e.hasEffectiveStatus(card, StatusPetrify) && turnStartForEligible(e.skillContext(seat, card), playerID) {
						group = append(group, orderedTrigger{source: card, label: "回合开始", run: resolve})
					}
				} else {
					steps = append(steps, resolve)
				}
			}
		}
	}
	if len(group) > 0 {
		e.runTriggerGroup("回合开始", group)
		return
	}
	e.runResolution("turn start observers", steps...)
}

func (e *Engine) continueStartTurnAfterPreDraw(ps *PlayerState) {
	if ps == nil {
		return
	}
	if ps.SkipNextDraw {
		ps.SkipNextDraw = false
		e.emit(GameEvent{
			Type:   "effect_trigger",
			Player: ps.PlayerID,
			Data: map[string]any{
				"effect": "skip_draw",
			},
		})
	} else {
		e.drawCardsThen(ps.PlayerID, 1, func(drawn []*CardInstance) {
			if len(drawn) > 0 {
				ps.drewAtTurnStart = true
				// Notify opponent about the draw (without card info)
				e.emit(GameEvent{
					Type:   "opponent_draw",
					Player: e.opponentID(ps.PlayerID),
					Data: map[string]any{
						"count": 1,
					},
				})
			}
		})
	}
}

func (e *Engine) continueStartTurnAfterDraw(ps *PlayerState) {
	if ps == nil {
		return
	}
	e.emit(GameEvent{
		Type:   "turn_start",
		Player: -1,
		Data: map[string]any{
			"current_player": ps.PlayerID,
			"turn_number":    e.State.TurnNumber,
			"elements":       ps.Elements,
		},
	})

	if e.manualTriggerOrder() {
		e.triggerFieldEffectsWithData(TriggerOnTurnStart, ps.PlayerID, nil, nil)
		return
	}
	// Trigger 回合开始 effects for all cards on the current player's field
	for _, card := range e.ruleSources(ps) {
		e.triggerEffects(TriggerOnTurnStart, card, nil, nil)
	}
}

func (e *Engine) continuePreDrawTurnStartEffects(ps *PlayerState, cards []*CardInstance, start int, after func(*PlayerState)) {
	if ps == nil {
		return
	}
	if start == 0 && e.manualTriggerOrder() {
		e.runResolution("pre-draw triggers", func() {
			e.triggerFieldEffectsWithData(TriggerBeforeDraw, ps.PlayerID, nil, map[string]any{"timing": "pre_draw"})
		}, func() { after(ps) })
		return
	}
	for i := start; i < len(cards); i++ {
		card := cards[i]
		if card == nil || card.Card == nil || e.hasEffectiveStatus(card, StatusPetrify) {
			continue
		}
		if !e.cardStillOnField(card) {
			continue
		}
		behavior, ok := globalRegistry.GetBehavior(card.Card.Number).(BeforeDrawBehavior)
		if !ok || !behavior.HasActiveBeforeDraw(card) {
			continue
		}
		ctx := &EffectContext{
			Engine:     e,
			Source:     card,
			PlayerID:   ps.PlayerID,
			OpponentID: e.opponentID(ps.PlayerID),
			ExtraData:  map[string]any{"timing": "pre_draw"},
		}
		_ = behavior.OnBeforeDraw(ctx)
		if e.State.PendingAction != nil {
			next := i + 1
			e.continueAfterPendingAction(func() {
				e.continuePreDrawTurnStartEffects(ps, cards, next, after)
			})
			return
		}
	}
	after(ps)
}

func (e *Engine) triggerPrayerAbilities(playerID int) {
	ps := e.State.Players[playerID]
	if ps == nil {
		return
	}
	if e.manualTriggerOrder() {
		var prayers []orderedTrigger
		available := func(card *CardInstance) bool {
			return cardHasActivePrayer(card) && !card.IsSetCounter && e.cardStillOnField(card) && !e.hasEffectiveStatus(card, StatusPetrify)
		}
		for _, card := range e.ruleSources(ps) {
			if !available(card) {
				continue
			}
			prayers = append(prayers, orderedTrigger{source: card, label: "祈咒", run: func() {
				if available(card) {
					e.runResolution("duel prayer", func() { e.executePrayerAbility(playerID, card) }, e.settleTurnDeaths)
				}
			}})
		}
		e.orderTriggerSteps("祈咒", prayers, true)
		return
	}
	e.continuePrayerAbilities(playerID, e.ruleSources(ps), 0)
}

func (e *Engine) continuePrayerAbilities(playerID int, cards []*CardInstance, start int) {
	for i := start; i < len(cards); i++ {
		card := cards[i]
		if !cardHasActivePrayer(card) || !e.cardStillOnField(card) || e.hasEffectiveStatus(card, StatusPetrify) {
			continue
		}
		next := i + 1
		if !e.isTeamGame() {
			// An earlier prayer can cause damage, including via additional
			// draws. Settle the whole effect before the next prayer can heal.
			e.runResolution("duel prayer",
				func() { e.executePrayerAbility(playerID, card) },
				e.settleTurnDeaths,
				func() { e.continuePrayerAbilities(playerID, cards, next) },
			)
			return
		}
		if e.executePrayerAbility(playerID, card); e.State.PendingAction != nil {
			e.continueAfterPendingAction(func() {
				e.continuePrayerAbilities(playerID, cards, next)
			})
			return
		}
	}
}

func (e *Engine) executePrayerAbility(playerID int, card *CardInstance) {
	behavior := cardBehavior(card)
	prayer, ok := behavior.(PrayerAbility)
	if !ok || !prayer.HasActivePerTurn(card) {
		return
	}
	ctx := &EffectContext{
		Engine:     e,
		Source:     card,
		PlayerID:   playerID,
		OpponentID: e.opponentID(playerID),
		ExtraData:  map[string]any{"prayer": true},
	}
	run := func() {
		e.emit(GameEvent{
			Type:   "effect_trigger",
			Player: -1,
			Data: map[string]any{
				"effect": "prayer",
				"card":   cardToInfo(card),
				"player": playerID,
			},
		})
		if err := prayer.OnPerTurn(ctx); err != nil {
			e.emit(GameEvent{
				Type:   "effect_trigger",
				Player: playerID,
				Data: map[string]any{
					"effect": "prayer_error",
					"card":   cardToInfo(card),
					"error":  err.Error(),
				},
			})
		}
	}
	if optional, ok := behavior.(OptionalPrayerAbility); ok && optional.IsPrayerOptional(card) {
		e.SetPendingAction(playerID, "optional_prayer", "是否发动祈咒: "+card.Card.Name, []map[string]any{candidateInfo(card, "card", "own")}, 0, 1, func(selected []string) {
			if len(selected) > 0 {
				run()
			}
		})
		return
	}
	run()
}

func (e *Engine) clearDamageTakenThisTurn() {
	for _, ps := range e.State.Players {
		if ps == nil {
			continue
		}
		ps.friendlyUnitDamageThisTurn = 0
		for _, card := range e.getAllFieldCards(ps) {
			if card != nil {
				card.DamageTakenThisTurn = 0
			}
		}
		for _, card := range ps.Graveyard {
			if card != nil {
				card.DamageTakenThisTurn = 0
			}
		}
	}
}

func (e *Engine) rollFriendlyUnitDamageHistory() {
	for _, ps := range e.State.Players {
		if ps == nil {
			continue
		}
		ps.FriendlyUnitDamagedLastTurn = ps.FriendlyUnitDamagedThisTurn
		ps.FriendlyUnitDamagedThisTurn = false
		ps.HeroDamageTakenLastTurn = ps.HeroDamageTakenThisTurn
		ps.HeroDamageTakenThisTurn = 0
	}
}
