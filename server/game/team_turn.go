package game

import "fmt"

func (e *Engine) handleResumeTurn(seat int) error {
	if !e.isTeamGame() || e.State.Phase != PhaseMain || !e.isOwnTurn(seat) || !e.State.Players[seat].TurnReady {
		return fmt.Errorf("无法撤回结束出牌")
	}
	e.State.Players[seat].TurnReady = false
	return nil
}

func (e *Engine) advanceIfTeamReady() {
	if e.State.Phase != PhaseMain || e.State.PendingAction != nil || e.State.PendingSpell != nil {
		return
	}
	seats := e.teamSeats(e.State.CurrentTurn)
	if len(seats) == 0 {
		return
	}
	for _, seat := range seats {
		if !e.State.Players[seat].TurnReady {
			return
		}
	}
	e.endTeamTurn(seats)
}

func (e *Engine) teamPhase(seats []int, work func(*PlayerState)) []func() {
	steps := make([]func(), 0, len(seats))
	for _, seat := range seats {
		steps = append(steps, func() {
			if e.liveSeat(seat) {
				work(e.State.Players[seat])
			}
		})
	}
	return steps
}

func (e *Engine) startTeamTurn() {
	e.State.Phase = PhaseTurnStart
	e.clearGraveyardTurnTracking()
	seats := e.teamSeats(e.State.CurrentTurn)
	steps := e.teamPhase(seats, func(ps *PlayerState) {
		e.resolveTurnStartObservers(ps.PlayerID)
	})
	steps = append(steps, e.teamPhase(seats, func(ps *PlayerState) {
		clearSpellCastTracking(ps)
		ps.DiscardedHandCountThisTurn = 0
		e.applyTurnStartTemporaryModifiers(ps)
		e.continuePreDrawTurnStartEffects(ps, e.ruleSources(ps), 0, func(player *PlayerState) {
			if player.SkipNextDraw {
				player.SkipNextDraw = false
				e.emit(GameEvent{Type: "effect_trigger", Player: player.PlayerID, Data: map[string]any{"effect": "skip_draw"}})
			} else {
				e.drawCardsThen(player.PlayerID, 1, func(drawn []*CardInstance) {
					player.drewAtTurnStart = len(drawn) > 0
				})
			}
		})
	})...)
	steps = append(steps, e.teamPhase(seats, func(ps *PlayerState) {
		for _, card := range e.ruleSources(ps) {
			e.triggerEffects(TriggerOnTurnStart, card, nil, nil)
		}
	})...)
	steps = append(steps, e.teamPhase(seats, func(ps *PlayerState) {
		e.triggerPrayerAbilities(ps.PlayerID)
	})...)
	e.runResolution("team turn start", append(steps, func() {
		e.State.Phase = PhaseMain
		e.emit(GameEvent{Type: "turn_start", Player: -1, Data: map[string]any{
			"current_player": e.State.CurrentTurn, "team": e.State.Mode.Team(e.State.CurrentTurn), "turn_number": e.State.TurnNumber,
		}})
	})...)
}

func (e *Engine) endTeamTurn(seats []int) {
	e.State.Phase = PhaseTurnEnd
	steps := e.teamPhase(seats, func(ps *PlayerState) {
		e.triggerFieldEffectsWithData(TriggerOnTurnEndDeclaration, ps.PlayerID, nil, map[string]any{"ended_player": ps.PlayerID})
	})
	steps = append(steps, e.settleTurnDeaths)
	steps = append(steps, e.teamPhase(seats, func(ps *PlayerState) {
		e.promptDiscardToHandLimit(ps.PlayerID, nil)
	})...)
	steps = append(steps, e.teamPhase(seats, e.resetCardOrientations)...)
	steps = append(steps, e.teamPhase(seats, e.processEndOfTurnStatuses)...)
	steps = append(steps, e.teamPhase(seats, e.HandleShieldDecay)...)
	steps = append(steps, e.settleTurnDeaths, func() {
		for _, observer := range e.livingSeats() {
			ended := seats[0]
			if e.isOwnTurn(observer) {
				ended = observer
			}
			e.triggerFieldEffectsWithData(TriggerOnTurnEnd, observer, nil, map[string]any{"ended_player": ended})
		}
	}, e.settleTurnDeaths, func() {
		e.applyOpponentTurnEndTemporaryModifiers(seats[0])
	}, e.settleTurnDeaths)
	steps = append(steps, e.teamPhase(seats, e.finishEndTurnAfterOpponentTemp)...)
	steps = append(steps, e.settleTurnDeaths)
	steps = append(steps, e.teamPhase(seats, e.refreshEndingSeat)...)
	e.runResolution("team turn end", append(steps, e.advanceTurn)...)
}
