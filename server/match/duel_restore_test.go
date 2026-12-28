package match

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"eraofarcane/cards"
	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
)

func duelTestServer(t *testing.T, dir string, limit int) *RoomManager {
	t.Helper()
	t.Setenv("ARCANE_ROOM_LOG_DIR", t.TempDir())
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	rm := NewRoomManager()
	if err := rm.ConfigureDuelSaves(dir, limit); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for id := range rm.rooms {
			rm.RemoveRoom(id)
		}
	})
	return rm
}

func TestLegacyRecordedExtraZone(t *testing.T) {
	duelTestServer(t, t.TempDir(), 2)
	d, err := bot.Deck()
	if err != nil {
		t.Fatal(err)
	}
	d.ExtraDeck = []string{"4011001"}
	if d.Validate(cards.PlayableCardDB) == nil || !validRecordedDeck(*d) || len(d.ExtraDeck) != 1 || d.ExtraDeck[0] != "4011001" {
		t.Fatal("legacy extra zone must be preserved for replay only")
	}
	d.ExtraDeck = []string{"1909999"}
	if validRecordedDeck(*d) {
		t.Fatal("unknown extra card")
	}
	d.ExtraDeck = nil
	d.MainDeck[0] = "1501001"
	if validRecordedDeck(*d) {
		t.Fatal("invalid main deck")
	}
}

func startRecordedDuel(t *testing.T, rm *RoomManager, id string, test bool) (*Room, []PlayerSeat) {
	t.Helper()
	return startRecordedDuelWithProfiles(t, rm, id, test, [2]string{})
}

func startRecordedDuelWithProfiles(t *testing.T, rm *RoomManager, id string, test bool, profiles [2]string) (*Room, []PlayerSeat) {
	t.Helper()
	disconnect := 30
	r, err := rm.CreateMultiplayerRoom(RoomRequest{RoomID: id, TurnSeconds: 60, DisconnectSeconds: &disconnect}, test)
	if err != nil {
		t.Fatal(err)
	}
	seats := make([]PlayerSeat, 2)
	for i := range seats {
		deck, err := bot.Deck()
		if err != nil {
			t.Fatal(err)
		}
		seats[i], err = r.JoinRoomWithAgent(fmt.Sprintf("old-credential-%d", i), fmt.Sprintf("选手%d", i), deck, -1, profiles[i], func(game.GameEvent) {})
		if err != nil {
			t.Fatal(err)
		}
		if test {
			continue
		}
		if err := seats[i].SetReady(true); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.StartGame(); err != nil {
		t.Fatal(err)
	}
	return r, seats
}

func duelDigest(t *testing.T, r *Room) [32]byte {
	t.Helper()
	digest, err := r.Engine.AdventureReplayDigest()
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestDuelRestoreBranchAfterRestart(t *testing.T) {
	testDuelRestoreProfiles(t, [2]string{})
}

func TestDuelRestoreExternalAgents(t *testing.T) {
	testDuelRestoreProfiles(t, [2]string{"codex", "other-agent"})
}

func testDuelRestoreProfiles(t *testing.T, profiles [2]string) {
	dir := t.TempDir()
	old := duelTestServer(t, dir, 10)
	r, seats := startRecordedDuelWithProfiles(t, old, "1421", false, profiles)
	clockAction(t, seats[1], "mulligan", map[string]any{"keep": false})
	clockAction(t, seats[0], "mulligan", map[string]any{"keep": true})
	opening := duelDigest(t, r)
	a := r.Engine.ClockState().Turn
	b := 1 - a
	// Preferences change without advancing the revision. An error after
	// validation *does* advance it. A stale request must be excluded.
	if _, ok, err := seats[a].HandleAction(game.ActionMessage{Action: "set_trigger_order", Data: map[string]any{"manual": true}}); ok || err != nil {
		t.Fatal("manual order", err)
	}
	stale := uint64(0)
	if _, ok, err := seats[a].HandleAction(game.ActionMessage{Action: "consume", ExpectedRevision: &stale}); ok || err == nil {
		t.Fatal("expected a preflight failure")
	}
	if _, ok, err := seats[a].HandleAction(game.ActionMessage{Action: "consume"}); !ok || err == nil {
		t.Fatal("expected a rejected rule")
	}
	hero := r.Engine.State.Players[a].Hero.InstanceID
	if _, ok, err := seats[a].HandleAction(game.ActionMessage{Action: "consume", RequestID: "private-request", Data: map[string]any{"instance_id": hero}}); !ok || err != nil {
		t.Fatal("consume hero", err)
	}
	clockAction(t, seats[a], "end_turn", nil)
	afterFirst := duelDigest(t, r)
	clockAction(t, seats[b], "end_turn", nil)
	roundTwo := duelDigest(t, r)
	clockAction(t, seats[b], "surrender", nil)
	old.RemoveRoom(r.ID)

	list, err := ListDuelSaves(dir)
	if err != nil || len(list) != 1 || list[0].RoomID != "1421" || list[0].First != a || list[0].Round != 2 || list[0].Second {
		t.Fatal("incorrect saved game", list, err)
	}
	id := list[0].ID
	rm := duelTestServer(t, dir, 10)
	reused, _ := startRecordedDuel(t, rm, r.ID, false)
	save, err := rm.duels.read(id)
	if err != nil || len(save.Steps) != 7 || len(save.Points) != 3 {
		t.Fatal("wrong replay boundaries", err)
	}
	original, _ := json.Marshal(save)
	if save.Setup.AgentProfiles != profiles {
		t.Fatal("controller metadata lost in save")
	}
	if profiles == [2]string{} && bytes.Contains(original, []byte("AgentProfiles")) {
		t.Fatal("legacy checkpoint encoding changed")
	}
	if bytes.Contains(original, []byte("old-credential")) || bytes.Contains(original, []byte("private-request")) {
		t.Fatal("credentials or request IDs retained")
	}
	if _, err := rm.RestoreDuel(id, 2, true); err == nil || len(rm.rooms) != 1 {
		t.Fatal("unplayed turn should not be published")
	}
	res, err := rm.RestoreDuel(id, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	room := rm.GetRoom(res.RoomID)
	if room == nil || room.ID == r.ID || rm.GetRoom(r.ID) != reused || room.Options != r.Options || res.Names != list[0].Names || duelDigest(t, room) != afterFirst {
		t.Fatal("wrong room, options, or state")
	}
	if res.Tokens[0] == "" || res.Tokens[0] == res.Tokens[1] {
		t.Fatal("missing or shared ticket")
	}
	info, _ := json.Marshal(room.RoomInfo())
	for _, token := range res.Tokens {
		if bytes.Contains(info, []byte(token)) {
			t.Fatal("ticket exposed in lobby")
		}
	}
	noSend := func(game.GameEvent) {}
	if _, err := room.ResumePlayer("old-credential-0", noSend); err == nil {
		t.Fatal("old login accepted")
	}
	if _, err := room.JoinRoom("outsider", "other", reused.Players[0].Deck, noSend); err == nil {
		t.Fatal("new player took a reserved seat")
	}
	var synced [2]int
	join := func(i int) PlayerSeat {
		p, err := room.ResumePlayerWithAgent(res.Tokens[i], profiles[i], func(ev game.GameEvent) {
			if ev.Type == "state_sync" && ev.Data["restore_waiting"] == nil && ev.Data["game_id"] == room.ID {
				synced[i]++
			}
		})
		if err != nil || p.Slot != i || p.AgentProfile != profiles[i] {
			t.Fatal("wrong seat", err)
		}
		return p
	}
	firstArrival := join(b)
	if firstArrival.FinishRestoreJoin() {
		t.Fatal("started on first arrival")
	}
	if _, ok, err := firstArrival.HandleAction(game.ActionMessage{Action: "end_turn"}); ok || err == nil {
		t.Fatal("action accepted during wait")
	}
	room.SendState(b, func(ev game.GameEvent) {
		if ev.Data["restore_waiting"] != true || ev.Data["game_id"] != room.ID || ev.Data["turn_clock"] != nil {
			t.Fatal("wrong public room ID or waiting status")
		}
	})
	firstArrival.Disconnect()
	other := join(a)
	back := join(b)
	if other.FinishRestoreJoin() || firstArrival.FinishRestoreJoin() || room.clock.timer != nil || room.reconnectTimers[b] != nil {
		t.Fatal("stale connection or unacknowledged handshake started clock")
	}
	if !back.FinishRestoreJoin() || synced != [2]int{1, 1} || room.clock.timer == nil || duelDigest(t, room) != afterFirst {
		t.Fatal("both players must start together")
	}
	clockAction(t, back, "end_turn", nil)
	if duelDigest(t, room) != roundTwo {
		t.Fatal("next draw or state differs")
	}
	branch := room.duel.save.ID
	if branch == id {
		t.Fatal("reused original save")
	}
	again, err := rm.RestoreDuel(branch, 2, false)
	if err != nil || duelDigest(t, rm.GetRoom(again.RoomID)) != roundTwo {
		t.Fatal("continuation not recoverable", err)
	}
	for i, token := range again.Tokens {
		seat, err := rm.GetRoom(again.RoomID).ResumePlayer(token, func(game.GameEvent) {})
		if err != nil || seat.AgentProfile != profiles[i] {
			t.Fatal("second restore did not inherit profile", i, err)
		}
	}
	unchanged, err := rm.duels.read(id)
	raw, _ := json.Marshal(unchanged)
	if err != nil || !bytes.Equal(raw, original) {
		t.Fatal("original save changed")
	}

	// An incompatible rule change at a later point should not prevent
	// restarting before it, but must never silently create a different board.
	save.Points[1].Check = "mismatch"
	if err := rm.duels.write(save); err != nil {
		t.Fatal(err)
	}
	n := len(rm.rooms)
	if _, err := rm.RestoreDuel(id, 1, true); err == nil || len(rm.rooms) != n {
		t.Fatal("corrupted state was published")
	}
	early, err := rm.RestoreDuel(id, 1, false)
	if err != nil || duelDigest(t, rm.GetRoom(early.RoomID)) != opening {
		t.Fatal("earlier point lost", err)
	}
}

func TestDuelSaveTimeoutAndRetention(t *testing.T) {
	dir := t.TempDir()
	rm := duelTestServer(t, dir, 1)
	synctest.Test(t, func(t *testing.T) {
		r, _ := startRecordedDuel(t, rm, "2400", false)
		defer rm.RemoveRoom(r.ID)
		advanceClock(60)
		advanceClock(60)
		want := duelDigest(t, r)
		res, err := rm.RestoreDuel(r.duel.save.ID, 1, true)
		if err != nil {
			t.Fatal(err)
		}
		branch := rm.GetRoom(res.RoomID)
		defer rm.RemoveRoom(branch.ID)
		if duelDigest(t, branch) != want {
			t.Fatal("timeout actions missing")
		}
		p, err := branch.ResumePlayer(res.Tokens[0], func(game.GameEvent) {})
		if err != nil {
			t.Fatal(err)
		}
		p.FinishRestoreJoin()
		p.Disconnect()
		advanceClock(130)
		if duelDigest(t, branch) != want || branch.isFinished {
			t.Fatal("timeout or forfeit before both players returned")
		}
	})
	sentinel := filepath.Join(dir, "unrelated.duel.gz")
	if err := os.WriteFile(sentinel, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		r, ps := startRecordedDuel(t, rm, "2400", false)
		for _, p := range ps {
			clockAction(t, p, "mulligan", map[string]any{"keep": true})
		}
		if all, err := ListDuelSaves(dir); err != nil || len(all) != 2 || all[0].ID == all[1].ID {
			t.Fatal("live save or previous game with same number lost", err)
		}
		rm.RemoveRoom(r.ID)
	}
	all, err := ListDuelSaves(dir)
	if err != nil || len(all) != 1 {
		t.Fatal("closed save limit not applied", err)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatal(err)
	}
	if _, err := rm.RestoreDuel("../"+all[0].ID, 1, false); err == nil {
		t.Fatal("invalid ID accepted")
	}
}

func TestDuelSaveDisabledAndTestGames(t *testing.T) {
	dir := t.TempDir()
	for _, limit := range []int{0, 1} {
		rm := duelTestServer(t, dir, limit)
		r, _ := startRecordedDuel(t, rm, "8596", limit > 0)
		if r.duel != nil {
			t.Fatal("unexpected journal")
		}
	}
	if list, err := ListDuelSaves(dir); err != nil || len(list) > 0 {
		t.Fatal("unexpected saves", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "server"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "server"))
	if err := NewRoomManager().ConfigureDuelSaves("../web/private", 1); err == nil {
		t.Fatal("allowed publishing private saves")
	}
}
