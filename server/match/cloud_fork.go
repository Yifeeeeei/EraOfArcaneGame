package match

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"eraofarcane/cards"
	"eraofarcane/game"
)

// ReplayStart is private journal data. GameID stays fixed across branches
// because recorded commands address card instances by that ID.
type ReplayStart struct {
	Setup                DuelSetup
	SourceID, SourceRoom string
	SourceSeq            uint64
}

type ReplayCheck struct {
	Digest   [32]byte
	Rejected bool
}

type ReplayStep struct {
	Slot     int
	Command  json.RawMessage
	Revision uint64
	Check    ReplayCheck
}

type DuelHistory struct {
	Room  string
	Setup DuelSetup
	Seats [2]JournalSeat
	Steps []ReplayStep
}

type ForkResult struct {
	Room     string `json:"room"`
	MatchID  string `json:"match_id"`
	Revision uint64 `json:"revision"`
}

// Only a fully verified prefix can become a room. The caller supplies a match
// UUID, never a room number, player identity, seed or replacement deck.
func (rm *RoomManager) ForkDuel(id string, seq uint64) (result ForkResult, err error) {
	if rm.journal == nil || seq == 0 {
		return result, errors.New("需要云端对局和正整数操作序号")
	}
	history, err := rm.journal.LoadDuel(id, seq)
	if err != nil {
		return result, err
	}
	if uint64(len(history.Steps)) != seq {
		return result, errors.New("操作序号越界或记录不完整")
	}
	room, err := replayCloudDuel(history)
	if err != nil {
		return result, err
	}
	start := &ReplayStart{Setup: history.Setup, SourceID: id, SourceRoom: history.Room, SourceSeq: seq}
	if _, err := rm.registerBranch(room, start); err != nil {
		return result, err
	}
	return ForkResult{Room: room.ID, MatchID: room.matchID, Revision: history.Steps[seq-1].Revision}, nil
}

func (r *Room) replayEngine(setup DuelSetup, seats [2]game.MatchSeat) (*game.Engine, error) {
	e := game.NewEngineWithSeed(setup.GameID, func(event game.GameEvent, slot int) {
		// No callbacks escape the private replay. Engine is assigned once
		// the last checkpoint has passed, before publishing the room.
		if r.Engine != nil {
			r.sendGameEvent(event, slot)
		}
	}, setup.Seed)
	return e, e.SetupDuelGame(seats, setup.First)
}

func replayCloudDuel(h *DuelHistory) (room *Room, err error) {
	defer func() {
		if recover() != nil {
			room, err = nil, errors.New("重放异常，未创建房间")
		}
	}()
	s := h.Setup
	if s.Version != duelVersion || s.First < 0 || s.First > 1 || s.GameID == "" ||
		len(RoomVersions(s.Options.Version)) == 0 || !slices.Contains(TurnDurations, s.Options.TurnSeconds) ||
		!slices.Contains(DisconnectDurations, s.Options.DisconnectSeconds) {
		return nil, errors.New("开局配置不兼容")
	}
	room = &Room{Mode: game.ModeDuel, Options: s.Options, IsStarted: true, restoreWaiting: true}
	room.receipts = make(map[requestKey]receipt)
	var seats [2]game.MatchSeat
	for i, p := range h.Seats {
		deck := &s.Decks[i]
		if p.Slot != i || p.User == "" || p.PlayerID != "user:"+p.User || p.Name != s.Names[i] ||
			p.Deck != deck.ToDeckCode() || deck.Validate(cards.PlayableCardDB) != nil || ValidateDeckVersion(deck, s.Options.Version) != nil {
			return nil, fmt.Errorf("席位 %d 的账号或卡组不匹配", i)
		}
		seats[i] = game.MatchSeat{Name: p.Name, Deck: deck}
		room.Players[i] = &RoomPlayer{ID: p.PlayerID, Name: p.Name, Deck: deck, Ready: true}
	}
	if h.Seats[0].User == h.Seats[1].User {
		return nil, errors.New("双方账号必须独立")
	}
	e, err := room.replayEngine(s, seats)
	if err != nil {
		return nil, err
	}
	for i, step := range h.Steps {
		var action game.ActionMessage
		if step.Slot < 0 || step.Slot > 1 || json.Unmarshal(step.Command, &action) != nil {
			return nil, fmt.Errorf("第 %d 步数据无效", i+1)
		}
		rev, executed, actionErr := e.HandleActionWithRevision(step.Slot, action)
		digest, err := e.AdventureReplayDigest()
		if (!executed && action.Action != "set_trigger_order") || (actionErr != nil) != step.Check.Rejected ||
			rev != step.Revision || err != nil || digest != step.Check.Digest {
			return nil, fmt.Errorf("第 %d 步与原局不符，未创建房间", i+1)
		}
		// The copied prefix retains its request IDs. A retry must not
		// execute again or violate the new match's unique constraint.
		if action.RequestID != "" {
			room.receipts[requestKey{step.Slot, action.RequestID}] = receipt{rev, actionErr}
		}
	}
	if e.State.Phase == game.PhaseGameOver {
		return nil, errors.New("该步已结算，请选择更早的操作")
	}
	room.Engine = e
	return room, nil
}
