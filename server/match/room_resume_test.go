package match

import (
	"errors"
	"testing"

	"eraofarcane/game"
)

func TestResumePlayerAfterRoomNumberReuse(t *testing.T) {
	original := &Room{ID: "4814", Mode: game.ModeTeams, IsStarted: true}
	original.Players[3] = &RoomPlayer{ID: "saved", Name: "Original", Ready: true}
	seat, err := original.ResumePlayer("saved", nil)
	if err != nil || !seat.Reconnected || seat.Slot != 3 || !seat.IsCurrent() {
		t.Fatalf("failed to restore original team seat: %v", err)
	}
	if player := original.Players[3]; player.Name != "Original" || !player.Ready {
		t.Fatal("restored seat lost its identity or readiness")
	}
	original.closed = true
	if _, err := original.ResumePlayer("saved", nil); !errors.Is(err, ErrSeatExpired) {
		t.Fatalf("closed room accepted a late resume: %v", err)
	}

	reused := &Room{ID: original.ID, Mode: game.ModeDuel}
	bot := &RoomPlayer{ID: "bot", IsBot: true, IsConnected: true}
	reused.Players[1] = bot
	for _, id := range []string{"saved", "bot", ""} {
		if _, err := reused.ResumePlayer(id, nil); !errors.Is(err, ErrSeatExpired) {
			t.Fatalf("expected expired seat for %q in replacement room, got %v", id, err)
		}
		if reused.Players[0] != nil || reused.Players[1] != bot {
			t.Fatal("resume changed the replacement room")
		}
	}
}
