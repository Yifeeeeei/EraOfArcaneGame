package match

import (
	"encoding/json"
	"eraofarcane/game"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRoomLoggerWritesJSONL(t *testing.T) {
	roomLogDir := t.TempDir()
	t.Setenv("ARCANE_ROOM_LOG_DIR", roomLogDir)
	manager := NewRoomManager()
	room := manager.CreateTestRoom()
	defer manager.RemoveRoom(room.ID)
	room.LogRoomEvent("test_event", map[string]any{"ok": true})
	if err := room.Logger.Close(); err != nil {
		t.Fatalf("close room log: %v", err)
	}

	files, err := filepath.Glob(filepath.Join(roomLogDir, "room-"+room.ID+"-*.jsonl"))
	if err != nil {
		t.Fatalf("glob room log: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected one room log file, got %d", len(files))
	}

	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatalf("read room log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected room_created and test_event lines, got %q", string(data))
	}

	var entry roomLogEntry
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
		t.Fatalf("last log line should be valid json: %v", err)
	}
	if entry.Kind != "test_event" || entry.RoomID != room.ID || !entry.TestMode {
		t.Fatalf("unexpected entry: %+v", entry)
	}
}

func TestRoomLogDiagnosticsOmitPrivateFields(t *testing.T) {
	t.Setenv("ARCANE_ROOM_LOG_DIR", t.TempDir())
	manager := NewRoomManager()
	room := manager.CreateRoom()
	defer manager.RemoveRoom(room.ID)
	const secret = "private-join-token"
	data := map[string]any{
		"level": "warn", "message": "submit_pending_without_action",
		"player_id": secret, "stack": secret, "url": secret,
		"hand": strings.Repeat(secret, 2000), "keep": true,
	}
	action := game.ActionMessage{Action: "mulligan", RequestID: secret, Data: data}
	room.LogPlayerEvent("player_joined", 0, secret, map[string]any{"name": secret})
	room.LogClientAction(0, secret, action)
	room.LogClientLog(0, secret, data)
	room.LogActionError(0, secret, action, errors.New("rejected "+secret))
	room.LogMalformedClientMessage(0, secret, secret, errors.New("invalid message"))
	room.LogGameEvent(game.GameEvent{Type: "damage", Data: data}, -1)
	room.LogGameEvent(game.GameEvent{Type: "timeout", Data: map[string]any{"kind": "defense", "seat": 1}}, -1)
	for _, evt := range []game.GameEvent{
		{Type: "spell_cast", Player: -1, Data: map[string]any{"skill": map[string]any{"number": "3621101", "hand": secret}, "power": 7}},
		{Type: "spell_hit", Player: -1, Data: map[string]any{"skill": map[string]any{"number": "3421013"}, "damage": 3}},
	} {
		room.LogGameEvent(evt, -1)
		room.LogGameEvent(evt, 0)
	}
	room.Logger.logSync(0, data)
	raw, err := os.ReadFile(room.Logger.Path())
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 3000 || strings.Contains(string(raw), secret) || strings.Contains(string(raw), "snapshot") {
		t.Fatal("log contains a credential, raw payload or snapshot")
	}
	for _, want := range []string{"mulligan", "submit_pending_without_action", "invalid message", "rejected", "damage", "state_sync", `"kind":"defense"`, `"seat":1`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing diagnostic %q", want)
		}
	}
	for _, number := range []string{"3621101", "3421013"} {
		if strings.Count(string(raw), number) != 1 {
			t.Errorf("expected only public spell number %s", number)
		}
	}
	if action.RequestID != secret || action.Data["player_id"] != secret {
		t.Fatal("logging modified the action being processed")
	}
}

func TestRoomLogRetentionStartupAndDisabledMode(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ARCANE_ROOM_LOG_DIR", dir)
	write := func(name string, seconds int64) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(seconds, 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		return path
	}
	unrelated := []string{
		write("room-0001-20261201-000000-export.jsonl", 1),
		write("room-1111-20261301-000000.jsonl", 1),
		write("room-0001-other.jsonl", 1),
		write("backup.jsonl", 1),
		filepath.Join(dir, "room-0004-20261201-000000.jsonl"),
	}
	if err := os.Mkdir(unrelated[4], 0700); err != nil {
		t.Fatal(err)
	}
	old := write("room-9999-20261201-000000.jsonl", 10)
	latest := write("room-0001-20261201-000001-123.jsonl", 20)
	manager := NewRoomManager()
	if err := manager.ConfigureRoomLogs(0); err != nil {
		t.Fatal(err)
	}
	room := manager.CreateRoom()
	if room.Logger != nil {
		t.Fatal("logging should be disabled")
	}
	manager.RemoveRoom(room.ID)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("disabling logs should leave history intact", err)
	}
	if err := manager.ConfigureRoomLogs(1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old server log not pruned at startup")
	}
	for _, path := range append(unrelated, latest) {
		if _, err := os.Stat(path); err != nil {
			t.Fatal("removed unrelated or recent file", err)
		}
	}
}

func TestRoomLogRetentionRetriesFailuresWithoutSacrificingRecentFiles(t *testing.T) {
	store := roomLogStore{dir: t.TempDir(), limit: 2}
	var paths [6]string
	for i := range paths {
		path := filepath.Join(store.dir, fmt.Sprintf("room-%04d-20261201-000000.jsonl", i))
		paths[i] = path
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		stamp := time.Unix(int64(i+1)*10, 0)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	locked, denied := errors.New("file locked"), errors.New("access denied")
	err := store.prune(func(path string) error {
		switch path {
		case paths[0]:
			return locked
		case paths[2]:
			return denied
		}
		return os.Remove(path)
	})
	if !errors.Is(err, locked) || !errors.Is(err, denied) {
		t.Fatalf("both cleanup failures should be reported, got %v", err)
	}
	check := func(want ...int) {
		t.Helper()
		files, err := os.ReadDir(store.dir)
		if err != nil || len(files) != len(want) {
			t.Fatalf("expected %d files, found %d (%v)", len(want), len(files), err)
		}
		for i, index := range want {
			if files[i].Name() != filepath.Base(paths[index]) {
				t.Fatalf("unexpected remaining log %s", files[i].Name())
			}
		}
	}
	check(0, 2, 4, 5)
	if err := store.prune(os.Remove); err != nil {
		t.Fatal(err)
	}
	check(4, 5)
}

func TestRoomLogRetentionProtectsLiveRooms(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ARCANE_ROOM_LOG_DIR", dir)
	manager := NewRoomManager()
	if err := manager.ConfigureRoomLogs(2); err != nil {
		t.Fatal(err)
	}
	live := manager.CreateRoom()
	defer manager.RemoveRoom(live.ID)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			room := manager.CreateRoom()
			defer manager.RemoveRoom(room.ID)
			room.LogRoomEvent("test", map[string]any{"count": i})
		}()
	}
	wg.Wait()
	assertCount := func(want int) {
		t.Helper()
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != want {
			t.Fatalf("room directory has %d files, want %d (error %v)", len(files), want, err)
		}
	}
	assertCount(3)
	live.LogRoomEvent("still_active", nil)
	data, err := os.ReadFile(live.Logger.Path())
	if err != nil || !strings.Contains(string(data), "still_active") {
		t.Fatal("retention pruned an active room", err)
	}
	manager.RemoveRoom(live.ID)
	assertCount(2)
}
