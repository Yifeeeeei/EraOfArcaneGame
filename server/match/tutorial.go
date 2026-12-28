package match

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"time"
)

type tutorialSeat struct {
	owner, lesson string
	deck          *model.Deck
	leaveToken    string // unique to the last connection, even after disconnect
}

// TutorialPlayerPrefix also identifies seats written by older cloud builds.
const TutorialPlayerPrefix = "learner_"

func (rm *RoomManager) CreateTutorialRoom(lesson string) (*Room, string, string, error) {
	human, opponent, err := game.LessonDecks(lesson)
	if err != nil {
		return nil, "", "", err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, "", "", err
	}
	owner := TutorialPlayerPrefix + hex.EncodeToString(token[:])
	seat := &tutorialSeat{owner: owner, lesson: lesson, deck: human}
	r := rm.createConfiguredRoom(game.ModeDuel, false, seat, &RoomPlayer{
		ID: "lesson_opponent", Name: game.TutorialOpponentName(lesson, cards.PlayableCardDB[opponent.HeroID].Name), Deck: opponent, IsConnected: true, IsBot: true,
	})
	if r == nil {
		return nil, "", "", ErrRoomCapacity
	}
	r.LogRoomEvent("tutorial_room_created", map[string]any{"lesson_id": lesson})
	return r, owner, human.ToDeckCode(), nil
}

func (r *Room) IsTutorial() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tutorial != nil
}

// CloseTutorial discards only the requesting learner's session. Disconnects
// alone keep it alive for refresh. A delayed request may see a reused number.
func (rm *RoomManager) CloseTutorial(id, playerID, account, leaveToken string) {
	room := rm.GetRoom(id)
	if room == nil {
		return
	}
	room.seatMu.Lock()
	defer room.seatMu.Unlock()
	room.mu.Lock()
	owned := room.tutorial != nil && room.tutorial.owner == playerID && room.owner == account &&
		leaveToken != "" && room.tutorial.leaveToken == leaveToken
	room.mu.Unlock()
	if owned {
		rm.removeRoom(room)
	}
}

func (r *Room) startTutorial() {
	r.mu.Lock()
	if r.closed || r.isFinished || r.botCancel != nil || r.Engine == nil {
		r.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.botCancel = cancel
	done := make(chan struct{})
	r.botDone = done
	r.mu.Unlock()
	go func() { defer close(done); r.runTutorial(ctx, 450*time.Millisecond) }()
}

func (r *Room) runTutorial(ctx context.Context, delay time.Duration) {
	ticker := time.NewTicker(delay)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		r.mu.Lock()
		engine := r.Engine
		present := r.Players[0] != nil && r.Players[0].IsConnected
		r.mu.Unlock()
		if engine == nil || !present {
			continue
		}
		action := engine.NextTutorialOpponentAction()
		if action == nil {
			continue
		}
		if _, _, err := engine.HandleActionWithRevision(1, *action); err != nil {
			engine.PauseTutorial("教学对手行动无法完成，请重新开始")
			r.LogRoomEvent("tutorial_action_error", map[string]any{"error": err.Error(), "action": action.Action})
			r.BroadcastState()
			return
		}
		r.BroadcastState()
	}
}
