package match

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
)

// Only the server owns the initial decks and the action prefix. Replaying from
// the same seed also recreates pending callbacks that JSON snapshots would lose.
// All live commands, including timer actions, are serialized by Room.seatMu.
type duelJournal struct {
	store    *duelStore
	save     duelSave
	size     int
	disabled bool
}

func newDuelSetup(roomID string, options RoomOptions, first int, engine *game.Engine, seats [2]game.MatchSeat) DuelSetup {
	setup := DuelSetup{Version: duelVersion, GameID: roomID, Options: options, Seed: engine.ReplaySeed(), First: first}
	for i, seat := range seats {
		setup.Names[i] = seat.Name
		d := *seat.Deck
		d.MainDeck, d.SkillPool, d.ExtraDeck = slices.Clone(d.MainDeck), slices.Clone(d.SkillPool), slices.Clone(d.ExtraDeck)
		setup.Decks[i] = d
	}
	return setup
}

func (s *duelStore) start(roomID string, options RoomOptions, first int, engine *game.Engine, seats [2]game.MatchSeat) (*duelJournal, error) {
	setup := newDuelSetup(roomID, options, first, engine, seats)
	id, err := s.reserve(roomID)
	if err != nil {
		return nil, err
	}
	return &duelJournal{store: s, save: duelSave{ID: id, Setup: setup}}, nil
}

func (j *duelJournal) release() {
	if j != nil {
		j.store.release(j.save.ID)
	}
}

func (j *duelJournal) handle(e *game.Engine, seat int, action game.ActionMessage) (uint64, bool, error) {
	if j.disabled {
		return e.HandleActionWithRevision(seat, action)
	}
	// Some handlers enrich Data while resolving. Snapshot before handing it off.
	action.RequestID = ""
	command, marshalErr := json.Marshal(action)
	rev, executed, err := e.HandleActionWithRevision(seat, action)
	if !executed && (action.Action != "set_trigger_order" || err != nil) {
		return rev, executed, err
	}
	state := e.ClockState()
	j.size += len(command) + 64
	if marshalErr != nil || j.size > maxDuelSize {
		j.disabled = true
		log.Printf("[DuelSave %s] 无法继续记录，保留上个有效回合", j.save.ID)
		return rev, executed, err
	}
	j.save.Steps = append(j.save.Steps, duelStep{Seat: seat, Action: command, Rejected: err != nil})
	if state.Round > 0 && state.Kind != "" && state.Kind != "mulligan" {
		if saveErr := j.checkpoint(e, state); saveErr != nil {
			log.Printf("[DuelSave %s] 回合 %d 保存失败，保留上个有效存档: %v", j.save.ID, state.Round, saveErr)
		}
	}
	return rev, executed, err
}

func (j *duelJournal) checkpoint(e *game.Engine, state game.ClockState) error {
	s := &j.save
	second := state.Turn != s.Setup.First
	if n := len(s.Points); n > 0 && s.Points[n-1].Round == state.Round && s.Points[n-1].Second == second {
		return nil
	}
	check, err := duelCheck(e, s.Setup)
	if err != nil {
		// Do not silently take a later action in the turn as its beginning.
		j.disabled = true
		return err
	}
	s.Points = append(s.Points, duelPoint{Round: state.Round, Second: second, End: len(s.Steps), Check: check})
	s.SavedAt = time.Now().UTC()
	return j.store.write(s)
}

func duelCheck(e *game.Engine, setup DuelSetup) (string, error) {
	digest, err := e.AdventureReplayDigest()
	if err != nil {
		return "", err
	}
	return battleHash(setup, digest)
}

// Only for server-recorded duels. Old builds accepted any known card in the
// extra zone. Validate a copy so replay keeps every original instance ID.
func validRecordedDeck(deck model.Deck) bool {
	for _, id := range deck.ExtraDeck {
		if cards.PlayableCardDB[id] == nil {
			return false
		}
	}
	deck.ExtraDeck = nil
	return deck.Validate(cards.PlayableCardDB) == nil
}

// RestoreDuel runs only in the local operator process/queue. Never join an
// existing room or use its current occupants as the restored game owners.
func (rm *RoomManager) RestoreDuel(id string, round int, second bool) (DuelReturn, error) {
	var result DuelReturn
	rm.mu.RLock()
	store := rm.duels
	rm.mu.RUnlock()
	if store == nil {
		return result, errors.New("服务器未开启对局存档")
	}
	save, err := store.read(id)
	if err != nil {
		return result, err
	}
	index := slices.IndexFunc(save.Points, func(p duelPoint) bool { return p.Round == round && p.Second == second })
	if index < 0 {
		return result, errors.New("存档中没有指定的回合或先后手")
	}
	save.Points = slices.Clone(save.Points[:index+1])
	save.Steps = slices.Clone(save.Steps[:save.Points[index].End])
	setup := save.Setup
	room := &Room{Mode: game.ModeDuel, Options: setup.Options, restoreWaiting: true, IsStarted: true}
	var seats [2]game.MatchSeat
	for i, name := range setup.Names {
		deck := &setup.Decks[i]
		if !validRecordedDeck(*deck) || ValidateDeckVersion(deck, setup.Options.Version) != nil {
			return DuelReturn{}, fmt.Errorf("席位 %d 原卡组与当前版本不兼容", i+1)
		}
		seats[i] = game.MatchSeat{Name: name, Deck: deck}
		token := "p_" + rand.Text()
		room.Players[i] = &RoomPlayer{ID: token, Name: name, Deck: deck, Ready: true}
		result.Names[i], result.Tokens[i] = name, token
	}
	j := &duelJournal{store: store, save: *save}
	room.duel = j
	if err := room.replayDuel(seats); err != nil {
		return DuelReturn{}, err
	}
	if _, err = rm.registerRoom(room); err != nil {
		return DuelReturn{}, err
	}
	result.RoomID = room.ID
	return result, nil
}

func (r *Room) replayDuel(seats [2]game.MatchSeat) (replayErr error) {
	j := r.duel
	s := &j.save
	// Old or damaged commands may hit a rule the current engine cannot run.
	// Discard this unpublished engine without interrupting other matches.
	defer func() {
		if recover() != nil {
			replayErr = errors.New("重放遇到异常，请选择更早的回合或检查服务端版本")
		}
	}()
	e, err := r.replayEngine(s.Setup, seats)
	if err != nil {
		return err
	}
	next := 0
	for i, step := range s.Steps {
		var action game.ActionMessage
		if step.Seat < 0 || step.Seat > 1 || json.Unmarshal(step.Action, &action) != nil {
			return fmt.Errorf("存档第 %d 步数据无效", i+1)
		}
		_, executed, err := e.HandleActionWithRevision(step.Seat, action)
		if (!executed && action.Action != "set_trigger_order") || (err != nil) != step.Rejected {
			return fmt.Errorf("第 %d 步与原局执行结果不同，请选择更早的回合", i+1)
		}
		j.size += len(step.Action) + 64
		p := s.Points[next]
		if p.End != i+1 {
			continue
		}
		state := e.ClockState()
		check, err := duelCheck(e, s.Setup)
		if err != nil || check != p.Check || state.Round != p.Round || (state.Turn != s.Setup.First) != p.Second || state.Kind == "" {
			return fmt.Errorf("第 %d 回合状态与原局不符，请选择更早的回合或检查服务端版本", p.Round)
		}
		next++
	}
	if next != len(s.Points) {
		return errors.New("对局存档的回合记录不完整")
	}
	r.Engine = e
	return nil
}

// Only publish the branch after its own save is durable. Never truncate or
// append new decisions to the original match.
func (j *duelJournal) fork(roomID string) error {
	id, err := j.store.reserve(roomID)
	if err != nil {
		return err
	}
	j.save.ID, j.save.SavedAt = id, time.Now().UTC()
	if err := j.store.write(&j.save); err != nil {
		j.release()
		return err
	}
	return nil
}

// A socket only counts after the joined handshake succeeded. Neither the
// decision clock nor a disconnect forfeit can start while a seat is missing.
func (r *Room) finishRestoreJoin(player *RoomPlayer) bool {
	r.seatMu.Lock()
	defer r.seatMu.Unlock()
	r.mu.Lock()
	if !r.restoreWaiting || r.currentSlotLocked(player) < 0 {
		r.mu.Unlock()
		return false
	}
	player.restoreJoined = true
	for _, p := range r.Players[:2] {
		if !p.IsConnected || !p.restoreJoined {
			r.mu.Unlock()
			return false
		}
	}
	r.restoreWaiting = false
	r.mu.Unlock()
	r.BroadcastState()
	return true
}
