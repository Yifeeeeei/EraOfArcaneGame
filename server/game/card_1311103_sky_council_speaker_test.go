package game

import (
	"testing"

	"eraofarcane/model"
)

func setupCouncilSpeaker(t *testing.T, hand int) (*Engine, *CardInstance) {
	t.Helper()
	e := setupReportedBugEngine(t)
	opponent := e.State.Players[1]
	for range hand {
		opponent.Hand = append(opponent.Hand, e.newCardInstance(baseCard(t, "1021001"), 1, 1))
	}
	return e, e.newCardInstance(baseCard(t, "1311103"), 0, 1)
}

func TestCouncilSpeakerSummonChecksExistingHand(t *testing.T) {
	for _, tc := range []struct {
		name   string
		hand   int
		manual bool
	}{
		{"at reduced limit", 4, false},
		{"at old limit", 5, false},
		{"already over old limit", 6, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, speaker := setupCouncilSpeaker(t, tc.hand)
			e.SetManualTriggerOrder(0, tc.manual)
			owner, opponent := e.State.Players[0], e.State.Players[1]
			owner.Hand = []*CardInstance{speaker}
			owner.Elements[model.ElementAir] = 5

			if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: map[string]any{
				"instance_id": speaker.InstanceID, "col": 0, "row": 0,
			}}); err != nil {
				t.Fatal(err)
			}
			if owner.Units[0][0] != speaker || e.handLimitForPlayer(opponent) != 4 {
				t.Fatal("speaker did not enter with its hand-limit aura")
			}
			if excess := tc.hand - 4; excess > 0 {
				p := e.State.PendingAction
				if p == nil || p.PlayerID != 1 || p.Type != "discard" || p.MinSelect != excess ||
					p.MaxSelect != excess || len(p.Candidates) != tc.hand {
					t.Fatalf("expected immediate choice of %d from the existing hand, got %+v", excess, p)
				}
				var ids []string
				for _, card := range opponent.Hand[4:] {
					ids = append(ids, card.InstanceID)
				}
				resolvePendingSelection(t, e, 1, ids...)
			}
			if e.State.PendingAction != nil || e.State.Phase != PhaseMain || e.State.CurrentTurn != 0 ||
				len(opponent.Hand) != 4 || len(opponent.Graveyard) != tc.hand-4 || opponent.DiscardedHandCountThisTurn != tc.hand-4 {
				t.Fatalf("unexpected state after summon: phase=%s pending=%+v hand=%d graveyard=%d", e.State.Phase,
					e.State.PendingAction, len(opponent.Hand), len(opponent.Graveyard))
			}
		})
	}
}

func TestCouncilSpeakerRevivalRechecksHandLimit(t *testing.T) {
	e, speaker := setupCouncilSpeaker(t, 5)
	owner, opponent := e.State.Players[0], e.State.Players[1]
	owner.Graveyard = []*CardInstance{speaker}
	if !e.reviveCompanionFromGraveyardAtOneLife(0, speaker.InstanceID) {
		t.Fatal("could not revive speaker")
	}
	if p := e.State.PendingAction; p == nil || p.PlayerID != 1 || p.Type != "discard" || p.MinSelect != 1 {
		t.Fatalf("expected discard on revival, got %+v", p)
	}
	resolvePendingSelection(t, e, 1, opponent.Hand[0].InstanceID)
	if len(opponent.Hand) != 4 || e.State.PendingAction != nil {
		t.Fatal("revival should enforce the limit exactly once")
	}
}

func TestCouncilSpeakerAuraPrecedesEntryReactions(t *testing.T) {
	for _, manual := range []bool{false, true} {
		e, speaker := setupCouncilSpeaker(t, 5)
		e.SetManualTriggerOrder(0, manual)
		opponent := e.State.Players[1]
		// The opposing Inferno General petrifies the new companion on entry.
		placeUnit(baseCard(t, "1111002"), 1, 0, 0, e)
		e.commitCompanionEntry(0, speaker, Position{}, false, nil)
		if p := e.State.PendingAction; p == nil || p.Type != "discard" || p.PlayerID != 1 || speaker.Statuses[StatusPetrify] > 0 {
			t.Fatalf("manual=%t: aura must apply before entry reactions even without on-enter abilities", manual)
		}
		resolvePendingSelection(t, e, 1, opponent.Hand[0].InstanceID)
		if speaker.Statuses[StatusPetrify] == 0 || e.handLimitForPlayer(opponent) != 5 || len(opponent.Hand) != 4 || e.State.PendingAction != nil {
			t.Fatalf("manual=%t: entry reaction did not resume after discard", manual)
		}
	}
}
