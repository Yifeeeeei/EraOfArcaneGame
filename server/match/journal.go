package match

import (
	"encoding/json"
	"eraofarcane/game"
	"errors"
	"log"
	"strings"
)

type JournalSeat struct {
	Slot                       int
	User, PlayerID, Name, Deck string
	BotProfile                 string
}

type Journal interface {
	Interrupt(id string) error
	Begin(room string, mode game.MatchMode, seats []JournalSeat, start *ReplayStart) (string, error)
	Record(id string, seq uint64, slot int, command json.RawMessage, requestID string, revision uint64, result *game.GameEvent, check *ReplayCheck, usage *game.MatchUsage) error
	SaveViews(id string, views []ViewReplay) error
	LoadDuel(id string, seq uint64) (*DuelHistory, error)
}

func (rm *RoomManager) SetJournal(j Journal) { rm.journal = j }

func (r *Room) BindOwner(user string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.owner = user
}

func (r *Room) AccountPlayer(user string, spectator bool) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tutorial != nil || r.adventure != nil {
		if r.owner != user || spectator {
			return "", ErrSeatExpired
		}
		if r.tutorial != nil {
			return r.tutorial.owner, nil
		}
		return r.adventure.owner, nil
	}
	if spectator {
		return "viewer:" + user, nil
	}
	return "user:" + user, nil
}

func (r *Room) saveStart(start *ReplayStart) error {
	seats := make([]JournalSeat, 0, r.Capacity())
	for i, p := range r.Players[:r.Capacity()] {
		seat := JournalSeat{Slot: i, PlayerID: p.ID, Name: p.Name}
		if p.Deck != nil {
			seat.Deck = p.Deck.ToDeckCode()
		}
		if p.IsBot {
			seat.BotProfile = p.botProfile
		} else {
			seat.User = r.owner
			if seat.User == "" {
				seat.User = strings.TrimPrefix(p.ID, "user:")
			}
		}
		seats = append(seats, seat)
	}
	id, err := r.journal.Begin(r.ID, r.Mode, seats, start)
	if err != nil {
		return err
	}
	r.matchID = id
	if r.tutorial == nil && !r.TestMode {
		for _, s := range seats {
			if s.User != "" {
				r.viewRecorders[s.Slot] = &viewRecorder{slot: s.Slot, bot: r.Mode != game.ModeTeams && r.Players[1-s.Slot].IsBot, partial: start != nil && start.SourceID != ""}
			}
		}
	}
	r.replayable = start != nil
	if start != nil {
		r.sequence = start.SourceSeq
	}
	if r.receipts == nil {
		r.receipts = make(map[requestKey]receipt)
	}
	return nil
}

type requestKey struct {
	slot int
	id   string
}
type receipt struct {
	revision uint64
	err      error
}

// seatMu serializes commands, including clock expirations. Record the outcome
// and the command together before acknowledging the request.
func (r *Room) recordAction(engine *game.Engine, slot int, action game.ActionMessage) (uint64, bool, error) {
	key := requestKey{slot, action.RequestID}
	if len(key.id) > 128 {
		return 0, false, errors.New("操作编号过长")
	}
	if previous, ok := r.receipts[key]; ok {
		return previous.revision, false, previous.err
	}
	// Handlers can enrich Data during resolution. Persist the incoming command.
	command, err := json.Marshal(action)
	if err != nil {
		return 0, false, err
	}
	for _, recorder := range r.viewRecorders {
		if recorder != nil && recorder.steps == 0 {
			r.captureViews(engine, nil, false)
			break
		}
	}
	r.mu.Lock()
	r.collectViews = r.tutorial == nil && !r.TestMode
	r.mu.Unlock()
	rev, executed, err := engine.HandleActionWithRevision(slot, action)
	r.mu.Lock()
	events := r.cues
	r.cues = nil
	r.cueBytes = 0
	r.collectViews = false
	r.mu.Unlock()
	if !executed && err != nil {
		return rev, false, err
	}
	r.mu.Lock()
	result := r.result
	r.result = nil
	r.mu.Unlock()
	r.sequence++
	var check *ReplayCheck
	if r.replayable {
		digest, digestErr := engine.AdventureReplayDigest()
		if digestErr != nil {
			log.Fatal("match replay digest failed: ", digestErr)
		}
		check = &ReplayCheck{Digest: digest, Rejected: err != nil}
	}
	var usage *game.MatchUsage
	if result != nil {
		usage = engine.TakeStatistics()
		if usage != nil {
			usage.AutomaticReason = action.AutomaticReason
			for i := range usage.Seats {
				if player := r.Players[i]; player != nil && player.IsBot {
					usage.Seats[i].PluginID, usage.Seats[i].PluginVersion = player.opponent.Plugin()
				}
			}
		}
	}
	if saveErr := r.journal.Record(r.matchID, r.sequence, slot, command, key.id, rev, result, check, usage); saveErr != nil {
		// An in-memory action cannot be rolled back. Fail closed and let startup
		// mark unfinished matches interrupted rather than continuing a divergent game.
		log.Fatal("match journal failed: ", saveErr)
	}
	// The authoritative command and result have already committed. Optional
	// replay storage must never turn an accepted action into a server exit.
	views := r.captureViews(engine, events, result != nil)
	if len(views) > 0 {
		if viewErr := r.journal.SaveViews(r.matchID, views); viewErr != nil {
			log.Printf("replay unavailable for finished match %s: %v", r.matchID, viewErr)
		} else {
			r.mu.Lock()
			for _, v := range views {
				r.savedViews[v.Slot] = true
			}
			r.mu.Unlock()
		}
	}
	if key.id != "" {
		r.receipts[key] = receipt{rev, err}
	}
	return rev, executed, err
}
