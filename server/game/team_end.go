package game

import "fmt"

func (e *Engine) checkTeamWinCondition() {
	if e.State.PendingAction != nil || e.State.PendingSpell != nil {
		return
	}
	for _, seat := range e.livingSeats() {
		if hero := e.State.Players[seat].Hero; hero != nil && hero.CurrentLife <= 0 {
			e.eliminateSeat(seat, "hero_killed")
		}
	}
	e.finishIfTeamEliminated()
}

func (e *Engine) eliminateSeat(seat int, reason string) {
	ps := e.State.Players[seat]
	for _, card := range e.getAllFieldCards(ps) {
		if card == ps.Hero {
			continue
		}
		e.exileCard(seat, card)
	}
	if ps.Hero != nil {
		ps.Hero = e.leaveBattlefield(ps.Hero)
		ps.Hero.CurrentLife = 0
	}
	ps.Units = [3][3]*CardInstance{}
	ps.Defeated = true
	ps.Elements = map[string]int{}
	ps.StrictArcane, ps.Shield = 0, 0
	persistent := ps.TempModifiers[:0]
	for _, modifier := range ps.TempModifiers {
		if modifier.Type == TempModGameSkillPowerBonus || modifier.Type == TempModGameSkillAttackBonus {
			persistent = append(persistent, modifier)
		}
	}
	ps.TempModifiers = persistent
	e.emit(GameEvent{Type: "player_defeated", Player: -1, Data: map[string]any{
		"player": seat, "team": e.State.Mode.Team(seat), "reason": reason,
	}})
}

func (e *Engine) finishIfTeamEliminated() {
	a := len(e.teamSeats(0))
	b := len(e.teamSeats(2))
	switch {
	case a == 0 && b == 0:
		e.finishGame(-2, "both_teams_defeated", -1)
	case a == 0:
		e.finishGame(1, "team_defeated", -1)
	case b == 0:
		e.finishGame(0, "team_defeated", -1)
	}
}

func (e *Engine) forfeitTeamSeat(seat int) {
	e.eliminateSeat(seat, "surrender")
	e.finishIfTeamEliminated()
	if e.State.Phase == PhaseGameOver {
		return
	}
	if e.State.Phase == PhaseMulligan {
		for _, id := range e.livingSeats() {
			if !e.State.MulliganDone[id] {
				return
			}
		}
		e.startGame()
		return
	}
	e.refreshCurrentPendingAction()
	if spell := e.State.PendingSpell; spell != nil && e.State.Phase == PhaseDefenseWindow {
		if spell.AttackerID == seat {
			e.cancelPendingSpell(seat, spell.Skill, "player_defeated")
		} else if e.defenseSeat(spell) == seat {
			_ = e.handleNoDefend(seat, ActionMessage{})
		}
	}
	e.advanceIfTeamReady()
}

func (e *Engine) respondToTeamDrawOffer(seat int, accept bool) error {
	if e.State.DrawOfferBy < 0 || e.teamDrawVotes[seat] {
		return fmt.Errorf("no draw offer to respond to")
	}
	if !accept {
		e.State.DrawOfferBy = -1
		e.teamDrawVotes = nil
		e.emit(GameEvent{Type: "draw_offer_declined", Player: -1, Data: map[string]any{"player": seat}})
		return nil
	}
	e.teamDrawVotes[seat] = true
	for _, id := range e.livingSeats() {
		if !e.teamDrawVotes[id] {
			return nil
		}
	}
	e.finishGame(-2, "draw_agreement", seat)
	return nil
}

func (e *Engine) voteTeamSurrender(seat int) error {
	if !e.isTeamGame() {
		return fmt.Errorf("team surrender requires a team match")
	}
	if err := e.ensureMatchActionPlayer(seat); err != nil {
		return err
	}
	if e.teamSurrenderVotes == nil {
		e.teamSurrenderVotes = map[int]bool{}
	}
	e.teamSurrenderVotes[seat] = !e.teamSurrenderVotes[seat]
	for _, ally := range e.teamSeats(seat) {
		if !e.teamSurrenderVotes[ally] {
			return nil
		}
	}
	e.finishGame(1-e.State.Mode.Team(seat), "team_surrender", seat)
	return nil
}
