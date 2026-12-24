package game

import "fmt"

type MatchMode string

const (
	ModeDuel  MatchMode = "1v1"
	ModeTeams MatchMode = "2v2"
)

func (mode MatchMode) Seats() int {
	if mode == ModeTeams {
		return 4
	}
	return 2
}

func (mode MatchMode) Team(seat int) int {
	if mode == ModeTeams {
		return seat / 2
	}
	return seat
}

func (e *Engine) isTeamGame() bool { return e.State.Mode == ModeTeams }

func (e *Engine) validSeat(id int) bool {
	return id >= 0 && id < len(e.State.Players)
}

func (e *Engine) liveSeat(id int) bool {
	return e.validSeat(id) && e.State.Players[id] != nil && !e.State.Players[id].Defeated
}

func (e *Engine) sameTeam(a, b int) bool {
	return e.validSeat(a) && e.validSeat(b) && e.State.Mode.Team(a) == e.State.Mode.Team(b)
}

func (e *Engine) isEnemy(a, b int) bool {
	return e.validSeat(a) && e.validSeat(b) && !e.sameTeam(a, b)
}

func (e *Engine) isOwnTurn(id int) bool { return e.sameTeam(id, e.State.CurrentTurn) }

func (e *Engine) mayPlay(id int) bool {
	return e.liveSeat(id) && e.isOwnTurn(id) && !e.State.Players[id].TurnReady
}

// Only independent own-seat choices may follow another seat's action.
func (e *Engine) canRebaseIndependentAction(seat int, action ActionMessage, expected uint64) bool {
	if expected >= e.revision {
		return false
	}
	if action.Action == "mulligan" {
		return e.State.Phase == PhaseMulligan && !e.State.MulliganDone[seat] &&
			e.lastMulliganRevision == e.revision && expected >= e.mulliganBaseRevision &&
			expected >= e.State.Players[seat].lastRedrawRevision
	}
	if !e.isTeamGame() {
		return false
	}
	last := e.lastTeamMain
	if e.State.Phase != PhaseMain || e.State.PendingAction != nil || e.State.PendingSpell != nil ||
		!e.isOwnTurn(seat) || last.revision != e.revision || last.seat == seat || !e.sameTeam(seat, last.seat) {
		return false
	}
	switch action.Action {
	case "end_turn", "resume_turn":
		return expected+1 == e.revision
	case "consume":
		if !e.mayPlay(seat) {
			return false
		}
		switch last.action {
		case "end_turn", "resume_turn":
			return expected+1 == e.revision
		case "consume":
			// Only a plain tap can span several consecutive revisions.
			if expected < last.unchangedSince || (expected+1 != e.revision && len(action.Data) != 1) {
				return false
			}
			id, _ := action.Data["instance_id"].(string)
			card := e.findCardOnField(e.State.Players[seat], id)
			return id != "" && card != nil && !card.IsSetCounter && e.canConsumeCard(card)
		default:
			return false
		}
	case "summon":
		// Never infer payment, sacrifices or targets for an older draft.
		if last.action != "consume" || expected+1 != e.revision || expected < last.unchangedSince ||
			len(action.Data) != 4 || action.Data["payment"] == nil {
			return false
		}
		plan, err := e.prepareSummon(seat, action)
		return err == nil && len(plan.devour) == 0 && exactTeamPayment(action.Data["payment"], plan.payment)
	default:
		return false
	}
}

func (e *Engine) livingSeats() []int {
	ids := make([]int, 0, len(e.State.Players))
	for id := range e.State.Players {
		if e.liveSeat(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (e *Engine) teamSeats(id int) []int {
	var ids []int
	for _, other := range e.livingSeats() {
		if e.sameTeam(id, other) {
			ids = append(ids, other)
		}
	}
	return ids
}

func (e *Engine) enemySeats(id int) []int {
	var ids []int
	for _, other := range e.livingSeats() {
		if e.isEnemy(id, other) {
			ids = append(ids, other)
		}
	}
	return ids
}

// A default opponent is used for singular, untargeted rules and the 1v1
// protocol. An explicit target or event participant takes precedence.
func (e *Engine) opponentID(id int) int {
	if !e.isTeamGame() {
		return 1 - id
	}
	for _, seat := range e.enemySeats(id) {
		return seat
	}
	for seat := range e.State.Players {
		if e.isEnemy(id, seat) {
			return seat
		}
	}
	return -1
}

func (e *Engine) eventOpponent(seat int, target *CardInstance, data map[string]any) int {
	if e.isTeamGame() {
		if target != nil && e.isEnemy(seat, target.OwnerID) {
			return target.OwnerID
		}
		for _, key := range []string{"attacker", "attacker_player", "defender", "cast_player", "ended_player", "damaged_player", "entered_player", "used_player", "drawn_player"} {
			if id := intFromData(data, key, -1); e.isEnemy(seat, id) {
				return id
			}
		}
		if target, ok := data["target"].(SpellTarget); ok {
			if owner := e.targetBoard(seat, target); e.isEnemy(seat, owner) {
				return owner
			}
		}
	}
	return e.opponentID(seat)
}

func (e *Engine) targetSeat(playerID int, data map[string]any) (int, error) {
	raw, specified := data["target_owner"]
	if !specified {
		if e.isTeamGame() {
			return -1, fmt.Errorf("请选择目标所在的棋盘")
		}
		return e.opponentID(playerID), nil
	}
	id := intFromData(data, "target_owner", -1)
	fraction, isJSONNumber := raw.(float64)
	if !e.liveSeat(id) || (isJSONNumber && fraction != float64(id)) {
		return -1, fmt.Errorf("invalid target seat")
	}
	return id, nil
}

func (e *Engine) setDeclaredTargetSeat(player int, data map[string]any, target *SpellTarget) error {
	if target.Type != "unit" && target.Type != "area" && target.Type != "hero" {
		return nil
	}
	if _, declared := data["target_owner"]; !declared && (!e.isTeamGame() || target.Type == "hero") {
		return nil
	}
	id, err := e.targetSeat(player, data)
	if err != nil {
		return err
	}
	target.OwnerID = &id
	return nil
}

func (e *Engine) targetBoard(player int, target SpellTarget) int {
	if target.OwnerID != nil {
		return *target.OwnerID
	}
	if target.Type == "hero" {
		return player
	}
	return e.opponentID(player)
}

// An attack's expansions and its primary target share one battlefield in 2v2.
func (e *Engine) spellTargetsOnBoard(player int, main SpellTarget, extra []SpellTarget) []SpellTarget {
	if !e.isTeamGame() || len(extra) == 0 {
		return extra
	}
	board := e.targetBoard(player, main)
	sameBoard := make([]SpellTarget, 0, len(extra))
	for _, target := range extra {
		if target.OwnerID != nil && *target.OwnerID != board {
			continue
		}
		target.OwnerID = &board
		sameBoard = append(sameBoard, target)
	}
	return sameBoard
}

// Field observers receive an event at most once. Put the acting or affected
// seat first when the resolution already uses it as the ordering anchor.
func (e *Engine) triggerAllFields(trigger EffectTrigger, first int, source *CardInstance, data map[string]any, after ...func()) {
	if e.manualTriggerOrder() {
		e.orderTriggerSteps(triggerLabel(trigger), e.allFieldTriggers(trigger, first, source, data), false, after...)
		return
	}
	if e.liveSeat(first) {
		e.triggerFieldEffectsWithData(trigger, first, source, data)
	}
	for _, id := range e.livingSeats() {
		if id != first {
			e.triggerFieldEffectsWithData(trigger, id, source, data)
		}
	}
	if e.adventure != nil {
		for _, entry := range e.adventureTriggers(trigger, source, data) {
			entry.run()
		}
	}
	if len(after) > 0 {
		e.runResolution("after triggers", after...)
	}
}

func (e *Engine) seatCandidates(viewer int, seats []int) []map[string]any {
	result := make([]map[string]any, 0, len(seats))
	for _, seat := range seats {
		side := "enemy"
		if seat == viewer {
			side = "own"
		} else if e.sameTeam(seat, viewer) {
			side = "ally"
		}
		result = append(result, map[string]any{
			"instance_id": fmt.Sprintf("player:%d", seat), "name": e.State.Players[seat].PlayerName,
			"zone": "player", "side": side, "player_id": seat,
		})
	}
	return result
}

func selectedSeat(candidates []map[string]any, id string) int {
	for _, candidate := range candidates {
		if candidate["instance_id"] == id {
			return intFromData(candidate, "player_id", -1)
		}
	}
	return -1
}
