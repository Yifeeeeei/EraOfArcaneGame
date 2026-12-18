package match

import (
	"encoding/json"
	"eraofarcane/game"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type RoomLogger struct {
	mu       sync.Mutex
	store    *roomLogStore
	file     *os.File
	path     string
	roomID   string
	testMode bool
}

// Diagnostics are separate from the player's saved replay. No client identity,
// join credential, hand/deck, raw network message or state snapshot belongs here.
type roomLogEntry struct {
	Timestamp string              `json:"timestamp"`
	RoomID    string              `json:"room_id"`
	TestMode  bool                `json:"test_mode,omitempty"`
	Kind      string              `json:"kind"`
	Player    *int                `json:"player,omitempty"`
	Target    *int                `json:"target,omitempty"`
	Action    *game.ActionMessage `json:"action,omitempty"`
	Event     *game.GameEvent     `json:"event,omitempty"`
	Error     string              `json:"error,omitempty"`
	Data      map[string]any      `json:"data,omitempty"`
}

func currentRoomLogDir() string {
	if env := os.Getenv("ARCANE_ROOM_LOG_DIR"); env != "" {
		return env
	}
	if dir, ok := findModuleDir(); ok {
		return filepath.Join(dir, "logs", "rooms")
	}
	return filepath.Join("logs", "rooms")
}

func findModuleDir() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func (l *RoomLogger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

func (l *RoomLogger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.store.close(l.file)
	l.file = nil
	return err
}

func (l *RoomLogger) Write(kind string, entry roomLogEntry) {
	if l == nil {
		return
	}
	entry.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	entry.RoomID = l.roomID
	entry.TestMode = l.testMode
	entry.Kind = kind

	data, err := json.Marshal(entry)
	if err != nil {
		log.Printf("[RoomLog %s] marshal %s failed: %v", l.roomID, kind, err)
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	if _, err := l.file.Write(append(data, '\n')); err != nil {
		log.Printf("[RoomLog %s] write %s failed: %v", l.roomID, kind, err)
	}
}

func (l *RoomLogger) logSync(player int, view map[string]any) {
	if l == nil {
		return
	}
	l.Write("state_sync", roomLogEntry{Player: intPtr(player), Data: map[string]any{
		"revision": view["revision"], "turn_number": view["turn_number"],
		"phase": view["phase"], "decision_player": view["decision_player"],
	}})
}

func (r *Room) LogRoomEvent(kind string, data map[string]any) {
	r.Logger.Write(kind, roomLogEntry{Data: data})
}

func (r *Room) LogPlayerEvent(kind string, player int, _ string, data map[string]any) {
	if _, ok := data["name"]; ok {
		data = nil
	}
	r.Logger.Write(kind, roomLogEntry{Player: intPtr(player), Data: data})
}

// Only keep bounded diagnostic fields. In particular, a client can attach
// arbitrary nested data to an action even when the server will reject it.
func logFields(data map[string]any, keys ...string) map[string]any {
	var fields map[string]any
	for _, key := range keys {
		value := data[key]
		switch v := value.(type) {
		case int, uint64, float64, bool:
		case string:
			if len(v) > 96 {
				continue
			}
		default:
			continue
		}
		if fields == nil {
			fields = make(map[string]any)
		}
		fields[key] = value
	}
	return fields
}

func logAction(action game.ActionMessage) *game.ActionMessage {
	if len(action.Action) > 64 {
		action.Action = "(invalid)"
	}
	action.RequestID = ""
	action.Data = logFields(action.Data, "instance_id", "skill_id", "window_id", "ability_type", "col", "row", "keep", "accept")
	return &action
}

func (r *Room) LogClientAction(player int, _ string, action game.ActionMessage) {
	r.Logger.Write("client_action", roomLogEntry{Player: intPtr(player), Action: logAction(action)})
}

func (r *Room) LogClientLog(player int, _ string, data map[string]any) {
	fields := logFields(data, "level", "message", "client_build", "count", "power", "has_spell", "attacker_id", "defender_id")
	r.Logger.Write("client_log", roomLogEntry{Player: intPtr(player), Data: fields})
}

func logError(err error, playerID string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if playerID != "" {
		msg = strings.ReplaceAll(msg, playerID, "(redacted)")
	}
	if len(msg) > 512 {
		return "(long error)"
	}
	return msg
}

func (r *Room) LogActionError(player int, playerID string, action game.ActionMessage, err error) {
	r.Logger.Write("action_error", roomLogEntry{Player: intPtr(player), Action: logAction(action), Error: logError(err, playerID)})
}

func (r *Room) LogMalformedClientMessage(player int, playerID string, raw string, err error) {
	r.Logger.Write("malformed_client_message", roomLogEntry{
		Player: intPtr(player), Data: map[string]any{"bytes": len(raw)}, Error: logError(err, playerID),
	})
}

func (r *Room) LogGameEvent(event game.GameEvent, targetPlayer int) {
	fields := logFields(event.Data, "winner", "amount", "turn_number", "power", "damage", "phase", "slot", "seat", "kind")
	// Keep public spell numbers for matching casts to hits without persisting card payloads.
	if targetPlayer == -1 && event.Player == -1 && (event.Type == "spell_cast" || event.Type == "spell_hit") {
		skill, _ := event.Data["skill"].(map[string]any)
		if number, _ := skill["number"].(string); len(number) == 7 && strings.Trim(number, "0123456789") == "" {
			if fields == nil {
				fields = make(map[string]any)
			}
			fields["card_number"] = number
		}
	}
	event.Data = fields
	r.Logger.Write("game_event", roomLogEntry{
		Player: intPtr(event.Player), Target: intPtr(targetPlayer), Event: &event,
	})
}
