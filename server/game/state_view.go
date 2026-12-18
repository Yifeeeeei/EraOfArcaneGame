package game

func (e *Engine) pendingSpellAffectedPositions(spell *SpellCast) []map[string]int {
	if e == nil || spell == nil || spell.Skill == nil {
		return []map[string]int{}
	}
	defenderID := e.spellDefenderID(spell.AttackerID, spell.Skill, spell.Target)
	positions := make([]map[string]int, 0, 9+len(spell.ExtraTargets))
	seen := make(map[[3]int]bool)
	addPosition := func(ownerID, col, row int) {
		if !e.validSeat(ownerID) || !validGridPosition(col, row) || e.isTeamGame() && ownerID != defenderID {
			return
		}
		key := [3]int{ownerID, col, row}
		if seen[key] {
			return
		}
		seen[key] = true
		positions = append(positions, map[string]int{"owner_id": ownerID, "col": col, "row": row})
	}

	if spell.Target.Type == "unit" && spell.Target.Position.Valid() {
		if affected, ok := e.customSpellAffectedUnits(defenderID, spell.Skill, spell.Target); ok {
			for _, unit := range affected {
				if unit != nil && unit.Position != nil {
					addPosition(unit.OwnerID, unit.Position.Col, unit.Position.Row)
				}
			}
		} else {
			col := spell.Target.Position.Col
			row := spell.Target.Position.Row
			switch e.spellAreaForTarget(spell.Skill, spell.Target) {
			case SpellAreaSquare:
				origin := squareAreaOrigin(spell.Target)
				startCol, startRow := origin.Col, origin.Row
				for areaCol := startCol; areaCol < startCol+2; areaCol++ {
					for areaRow := startRow; areaRow < startRow+2; areaRow++ {
						addPosition(defenderID, areaCol, areaRow)
					}
				}
			case SpellAreaAll:
				for areaCol := 0; areaCol < 3; areaCol++ {
					for areaRow := 0; areaRow < 3; areaRow++ {
						addPosition(defenderID, areaCol, areaRow)
					}
				}
			case SpellAreaColumn:
				for areaRow := 0; areaRow < 3; areaRow++ {
					addPosition(defenderID, col, areaRow)
				}
			case SpellAreaFrontRow:
				if frontRow := e.State.Players[defenderID].GetFrontRow(); frontRow >= 0 {
					for areaCol := 0; areaCol < 3; areaCol++ {
						addPosition(defenderID, areaCol, frontRow)
					}
				}
			case SpellAreaSplashCross:
				for _, delta := range []struct{ col, row int }{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
					addPosition(defenderID, col+delta.col, row+delta.row)
				}
			default:
				addPosition(defenderID, col, row)
			}
		}
	}

	for _, extraTarget := range e.spellTargetsOnBoard(spell.AttackerID, spell.Target, spell.ExtraTargets) {
		if extraTarget.Type != "unit" || !extraTarget.Position.Valid() {
			continue
		}
		ownerID := defenderID
		if extraTarget.OwnerID != nil {
			ownerID = *extraTarget.OwnerID
		}
		addPosition(ownerID, extraTarget.Position.Col, extraTarget.Position.Row)
	}
	return positions
}

// GetStateForPlayer returns a filtered game state visible to the specified player
func (e *Engine) GetStateForPlayer(playerID int) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stateForPlayerLocked(playerID)
}

func (e *Engine) stateForPlayerLocked(playerID int) map[string]any {

	state := e.State
	opponentID := e.opponentID(playerID)
	ps := state.Players[playerID]
	op := state.Players[opponentID]

	info := map[string]any{
		"game_id":              state.GameID,
		"tutorial":             e.tutorialInfo(playerID),
		"revision":             e.revision,
		"decision_player":      e.decisionPlayer(),
		"mulligan_done":        append([]bool(nil), state.MulliganDone...),
		"phase":                state.Phase.String(),
		"current_turn":         state.CurrentTurn,
		"first_player":         state.FirstPlayer,
		"turn_order":           map[string]string{"you": turnOrderLabel(playerID, state.FirstPlayer), "opponent": turnOrderLabel(opponentID, state.FirstPlayer)},
		"turn_number":          state.TurnNumber,
		"winner":               state.Winner,
		"draw_offer_by":        state.DrawOfferBy,
		"red_moon_active":      e.anyRedMoonActive(),
		"hero_consume_limited": e.openingHeroConsumeLimited(playerID, ps.Hero),
		"you":                  e.playerStateToInfo(ps, true),
		"opponent":             e.playerStateToInfo(op, false),
		"pending_spell":        e.pendingSpellInfo(),
		"pending_action": func() any {
			if state.PendingAction != nil && state.PendingAction.PlayerID == playerID {
				pending := map[string]any{
					"type":          state.PendingAction.Type,
					"decision_id":   state.PendingAction.DecisionID,
					"ui":            pendingActionUI(state.PendingAction),
					"player_id":     state.PendingAction.PlayerID,
					"prompt":        state.PendingAction.Prompt,
					"candidates":    state.PendingAction.Candidates,
					"min_select":    state.PendingAction.MinSelect,
					"max_select":    state.PendingAction.MaxSelect,
					"context":       state.PendingAction.Context,
					"cost":          state.PendingAction.Cost,
					"can_overexert": state.PendingAction.CanOverexert,
				}
				if len(state.PendingAction.CostOptions) > 1 {
					pending["cost_options"] = state.PendingAction.CostOptions
				}
				return pending
			}
			return nil
		}(),
	}
	if e.adventure != nil {
		info["adventure"] = e.adventureInfo(playerID)
	}
	e.addTeamStateInfo(info, playerID)
	return info
}

// GetStateForSpectator returns the public game state without either player's
// hidden hand, skill-pool, or deck contents.
func (e *Engine) GetStateForSpectator() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()

	state := e.State
	info := map[string]any{
		"game_id":         state.GameID,
		"revision":        e.revision,
		"decision_player": e.decisionPlayer(),
		"mulligan_done":   append([]bool(nil), state.MulliganDone...),
		"phase":           state.Phase.String(),
		"current_turn":    state.CurrentTurn,
		"first_player":    state.FirstPlayer,
		"turn_order":      map[string]string{"you": turnOrderLabel(0, state.FirstPlayer), "opponent": turnOrderLabel(1, state.FirstPlayer)},
		"turn_number":     state.TurnNumber,
		"winner":          state.Winner,
		"draw_offer_by":   state.DrawOfferBy,
		"red_moon_active": e.anyRedMoonActive(),
		"is_spectator":    true,
		"you":             e.playerStateToInfo(state.Players[0], false),
		"opponent":        e.playerStateToInfo(state.Players[e.opponentID(0)], false),
		"pending_spell":   e.pendingSpellInfo(),
		"pending_action": func() any {
			if state.PendingAction != nil {
				return map[string]any{
					"kind":      "choice",
					"player_id": state.PendingAction.PlayerID,
					"prompt":    "等待玩家完成选择",
				}
			}
			return nil
		}(),
	}
	e.addTeamStateInfo(info, -1)
	return info
}

func (e *Engine) pendingSpellInfo() any {
	spell := e.State.PendingSpell
	if spell == nil || spell.Skill == nil {
		return nil
	}
	defendedPlayer := e.spellDefenderID(spell.AttackerID, spell.Skill, spell.Target)
	units := e.spellHitUnits(spell.AttackerID, defendedPlayer, spell.Skill, spell.Target, spell.ExtraTargets)
	attack := e.spellHitAttack(spell.AttackerID, defendedPlayer, spell.Skill, spell.Target, spell.BoostSkills, units)
	// One-shot power bonuses have already been spent. The declared
	// contributions survive on the cast, not on the field card.
	declared := func(card *CardInstance) map[string]any {
		view := e.cardToInfo(card)
		if view != nil {
			for _, source := range spell.PowerSources {
				if source.InstanceID == card.InstanceID {
					view["power"] = source.Power
					delete(view, "next_attack_power")
					break
				}
			}
		}
		return view
	}
	main := declared(spell.Skill)
	main["attack"], main["current_attack"] = attack, attack
	boosts := make([]map[string]any, len(spell.BoostSkills))
	for i, card := range spell.BoostSkills {
		boosts[i] = declared(card)
	}
	info := map[string]any{
		"attacker":           spell.AttackerID,
		"skill":              main,
		"target":             spell.Target,
		"power":              spell.TotalPower,
		"attack":             attack,
		"power_sources":      append([]SpellPowerSource(nil), spell.PowerSources...),
		"boost_skills":       boosts,
		"extra_targets":      append([]SpellTarget(nil), e.spellTargetsOnBoard(spell.AttackerID, spell.Target, spell.ExtraTargets)...),
		"affected_positions": e.pendingSpellAffectedPositions(spell),
	}
	if e.isTeamGame() {
		defender := e.defenseSeat(spell)
		info["target_player"] = e.spellDefenderID(spell.AttackerID, spell.Skill, spell.Target)
		info["defender"] = defender
		info["can_delegate"] = e.alternateDefender(spell, defender) >= 0
		if spell.defense != nil {
			info["window_id"] = spell.defense.id
			info["battle_id"] = spell.defense.battleID
		}
	}
	return info
}

func (e *Engine) addTeamStateInfo(info map[string]any, seat int) {
	if !e.isTeamGame() {
		return
	}
	players := make([]map[string]any, 0, len(e.State.Players))
	for _, ps := range e.State.Players {
		players = append(players, e.playerStateToInfo(ps, false))
	}
	info["mode"] = ModeTeams
	info["players"] = players
	info["active_team"] = e.State.Mode.Team(e.State.CurrentTurn)
	info["first_team"] = e.State.Mode.Team(e.State.FirstPlayer)
	info["winning_team"] = e.State.Winner
	info["can_act"] = e.State.Phase == PhaseMain && e.mayPlay(seat)
	if e.validSeat(seat) {
		info["your_team"] = e.State.Mode.Team(seat)
		info["you_voted_draw"] = e.teamDrawVotes[seat]
		info["team_reaction_ids"] = e.availableTeamReactions(seat)
		info["you_voted_team_surrender"] = e.teamSurrenderVotes[seat]
		votes := 0
		for _, ally := range e.teamSeats(seat) {
			if e.teamSurrenderVotes[ally] {
				votes++
			}
		}
		info["team_surrender_votes"] = votes
		info["turn_order"] = map[string]string{
			"you":      turnOrderLabel(e.State.Mode.Team(seat), e.State.Mode.Team(e.State.FirstPlayer)),
			"opponent": turnOrderLabel(1-e.State.Mode.Team(seat), e.State.Mode.Team(e.State.FirstPlayer)),
		}
	}
}

func (e *Engine) anyRedMoonActive() bool {
	for _, seat := range e.livingSeats() {
		if e.redMoonActive(seat) {
			return true
		}
	}
	return false
}
