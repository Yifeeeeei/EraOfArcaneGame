package match

import (
	"encoding/json"
	"testing"

	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
)

type forkJournal struct {
	Journal
	history DuelHistory
	branch  *ReplayStart
}

func (j *forkJournal) Begin(room string, _ game.MatchMode, seats []JournalSeat, start *ReplayStart) (string, error) {
	if start.SourceID != "" {
		j.branch = start
		return "branch", nil
	}
	j.history.Room, j.history.Setup = room, start.Setup
	copy(j.history.Seats[:], seats)
	return "source", nil
}

func (j *forkJournal) Record(id string, _ uint64, slot int, cmd json.RawMessage, _ string, rev uint64, _ *game.GameEvent, check *ReplayCheck, usage *game.MatchUsage) error {
	if id == "source" {
		j.history.Steps = append(j.history.Steps, ReplayStep{Slot: slot, Command: cmd, Revision: rev, Check: *check})
	}
	return nil
}

func (j *forkJournal) SaveViews(string, []ViewReplay) error { return nil }

func (j *forkJournal) LoadDuel(_ string, seq uint64) (*DuelHistory, error) {
	h := j.history
	h.Steps = h.Steps[:seq]
	return &h, nil
}

func TestCloudForkAtAction(t *testing.T) {
	testCloudForkProfiles(t, [2]string{})
}

func TestCloudForkExternalAgent(t *testing.T) {
	testCloudForkProfiles(t, [2]string{"codex", ""})
}

func testCloudForkProfiles(t *testing.T, profiles [2]string) {
	rm := duelTestServer(t, t.TempDir(), 0)
	j := &forkJournal{}
	rm.SetJournal(j)
	source := rm.CreateRoom()
	var players [2]PlayerSeat
	for i, id := range []string{"user:alice", "user:bob"} {
		deck, err := bot.Deck()
		if err != nil {
			t.Fatal(err)
		}
		players[i], err = source.JoinRoomWithAgent(id, id, deck, -1, profiles[i], nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := players[i].SetReady(true); err != nil {
			t.Fatal(err)
		}
	}
	if err := source.StartGame(); err != nil {
		t.Fatal(err)
	}
	for _, p := range players {
		clockAction(t, p, "mulligan", map[string]any{"keep": true})
	}
	turn := source.Engine.ClockState().Turn
	cmd := game.ActionMessage{Action: "consume", RequestID: "retry"}
	if _, executed, err := players[turn].HandleAction(cmd); !executed || err == nil {
		t.Fatal("expected a recorded rejection")
	}
	digest := duelDigest(t, source)
	clockAction(t, players[turn], "surrender", nil)
	if _, err := rm.ForkDuel("source", 4); err == nil {
		t.Fatal("forked a completed state")
	}
	j.history.Steps[1].Check.Digest[0] ^= 1
	if _, err := rm.ForkDuel("source", 3); err == nil || j.branch != nil {
		t.Fatal("published a mismatched replay")
	}
	j.history.Steps[1].Check.Digest[0] ^= 1
	result, err := rm.ForkDuel("source", 3)
	if err != nil {
		t.Fatal(err)
	}
	room := rm.GetRoom(result.Room)
	if room == nil || room == source || room.sequence != 3 || duelDigest(t, room) != digest || j.branch.SourceSeq != 3 {
		t.Fatal("wrong branch")
	}
	if j.branch.Setup.AgentProfiles != profiles {
		t.Fatal("branch setup lost controller identities")
	}
	for i, p := range room.Players[:2] {
		if p.IsBot || p.agentProfile != profiles[i] {
			t.Fatal("incorrect restored controller", i)
		}
		if _, err := room.ResumePlayerWithAgent(p.ID, "changed", nil); err == nil {
			t.Fatal("accepted changed controller")
		}
		players[i], err = room.JoinRoomWithAgent(p.ID, p.Name, nil, -1, profiles[i], nil)
		if err != nil {
			t.Fatal(err)
		}
		players[i].FinishRestoreJoin()
	}
	if _, executed, err := players[turn].HandleAction(cmd); executed || err == nil || room.sequence != 3 {
		t.Fatal("inherited request executed twice")
	}
	clockAction(t, players[1-turn], "surrender", nil)
	if room.sequence != 4 || len(j.history.Steps) != 4 || !source.isFinished {
		t.Fatal("branch did not continue independently")
	}
}
