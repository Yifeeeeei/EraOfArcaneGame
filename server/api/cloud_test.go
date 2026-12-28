package api

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"os"
	"testing"
)

// Opt-in integration test against the local Compose stack.
func TestCloudMatch(t *testing.T) {
	if os.Getenv("ARCANE_SMOKE") != "1" {
		t.Skip("set ARCANE_SMOKE=1 to test Compose")
	}
	const base = "http://localhost:8080"
	call := func(path string, body string, cookie *http.Cookie, status int) (*http.Cookie, map[string]any) {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req, _ := http.NewRequest(method, base+path, bytes.NewBufferString(body))
		req.Header.Set("Origin", base)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var data map[string]any
		json.NewDecoder(resp.Body).Decode(&data)
		if resp.StatusCode != status {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, data)
		}
		if len(resp.Cookies()) > 0 {
			return resp.Cookies()[0], data
		}
		return nil, data
	}
	call("/api/room/create", "{}", nil, 401)
	register := func() *http.Cookie {
		body := fmt.Sprintf(`{"username":"smoke_%x","password":"%x"}`, rand.Text()[:5], rand.Text())
		cookie, _ := call("/api/account/register", body, nil, 200)
		call("/api/account/register", body, nil, 409)
		login, _ := call("/api/account/login", body, nil, 200)
		if !cookie.HttpOnly {
			t.Fatal("missing HttpOnly")
		}
		return login
	}
	first, second := register(), register()
	if os.Getenv("ARCANE_GUEST") == "1" {
		var guest map[string]any
		second, guest = call("/api/account/guest", "{}", nil, 200)
		if guest["guest"] != true || second.MaxAge != 86400 {
			t.Fatal("invalid guest session")
		}
		_, me := call("/api/account/me", "", second, 200)
		if me["username"] != guest["username"] || me["guest"] != true {
			t.Fatal(me)
		}
	}
	call("/api/account/decks", "", second, 404)
	req, _ := http.NewRequest("PUT", base+"/api/account/decks", bytes.NewBufferString(`{"version":1,"decks":[{"id":"sample","name":"sample","code":"demo"}]}`))
	req.AddCookie(first)
	req.Header.Set("Origin", base)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.Status)
	}
	call("/api/account/decks", "", second, 404)
	_, backup := call("/api/account/decks", "", first, 200)
	if len(backup["decks"].([]any)) != 1 {
		t.Fatal(backup)
	}
	call("/api/test-room/create", "{}", first, 403)
	joinAt := func(id, playerID string, cookie *http.Cookie, resume bool, slot int) (*websocket.Conn, string) {
		t.Helper()
		header := http.Header{"Origin": {base}, "Cookie": {cookie.String()}}
		ws, _, err := websocket.DefaultDialer.Dial("ws://localhost:8080/ws?join=frame&room="+id, header)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		err = ws.WriteJSON(map[string]any{"type": "join", "player_id": playerID, "player_name": "test", "deck_code": testDeckCode, "resume": resume})
		if err != nil {
			t.Fatal(err)
		}
		msg := readMessage(t, ws)
		if slot < 0 {
			if msg["code"] != "seat_expired" {
				t.Fatal(msg)
			}
			return ws, ""
		}
		if msg["type"] != "joined" || msg["data"].(map[string]any)["slot"] != float64(slot) {
			t.Fatal(msg)
		}
		token, _ := msg["data"].(map[string]any)["tutorial_leave_token"].(string)
		return ws, token
	}
	_, lesson := call("/api/tutorial/create", "{}", first, 200)
	lessonID, player := lesson["room_id"].(string), lesson["player_id"].(string)
	learner, token := joinAt(lessonID, player, first, false, 0)
	pr163ReadStateSync(t, learner)
	_, me := call("/api/account/me", "", first, 200)
	if len(me["matches"].([]any)) != 0 {
		t.Fatal("tutorial leaked into account history")
	}
	body := fmt.Sprintf(`{"room_id":%q,"player_id":%q,"tutorial_leave_token":%q}`, lessonID, player, token)
	call("/api/tutorial/leave", body, nil, 401)
	call("/api/tutorial/leave", body, first, 200)
	joinAt(lessonID, player, first, true, -1)
	const archive = "/api/account/replays"
	_, afterLesson := call(archive, "", first, 200)
	if len(afterLesson["records"].([]any)) != 0 {
		t.Fatal("tutorial leaked into replay history")
	}

	_, room := call("/api/room/create", `{"disconnect_seconds":90}`, first, 200)
	id := room["room_id"].(string)
	join := func(cookie *http.Cookie, resume bool, slot int) *websocket.Conn {
		t.Helper()
		ws, _ := joinAt(id, "same_untrusted_id", cookie, resume, slot)
		return ws
	}
	a, b := join(first, false, 0), join(second, false, 1)
	sendAction(t, a, "room_ready", map[string]any{"ready": true})
	sendAction(t, b, "room_ready", map[string]any{"ready": true})
	pr163ReadStateSync(t, b)
	sendAction(t, b, "mulligan", map[string]any{"keep": true})
	pr163ReadStateSync(t, b)
	b.Close()
	outsider := register()
	join(outsider, true, -1)
	resumed := join(second, true, 1)
	pr163ReadStateSync(t, resumed)
	for _, user := range []*http.Cookie{first, second} {
		_, data := call("/api/account/me", "", user, 200)
		if data["matches"].([]any)[0].(map[string]any)["status"] != "active" {
			t.Fatal(data)
		}
	}
	if os.Getenv("ARCANE_INTERRUPT") == "1" {
		return
	}
	if err := resumed.WriteJSON(map[string]any{"action": "surrender", "request_id": "finish"}); err != nil {
		t.Fatal(err)
	}
	result := readMatchingMessage(t, resumed, func(m map[string]any) bool { return m["type"] == "action_result" })
	if result["ok"] != true {
		t.Fatal(result)
	}
	_, data := call("/api/account/me", "", first, 200)
	if data["matches"].([]any)[0].(map[string]any)["status"] != "finished" {
		t.Fatal(data)
	}
	_, list := call(archive+"?page=1&q="+id+"&result=胜利", "", first, 200)
	records := list["records"].([]any)
	if len(records) != 1 || records[0].(map[string]any)["gzip"] != nil {
		t.Fatal("unexpected archive list", list)
	}
	path := archive + "/" + records[0].(map[string]any)["id"].(string)[6:]
	call(path, "", nil, 401)
	call(path, "", outsider, 404)
	call(archive+"?page=0", "", first, 400)
	for i, cookie := range []*http.Cookie{first, second} {
		_, detail := call(path+"?slot=1", "", cookie, 200)
		meta := detail["meta"].(map[string]any)
		if meta["slot"] != float64(i) || meta["result"] != []string{"胜利", "失败"}[i] {
			t.Fatal(meta)
		}
		raw, err := base64.StdEncoding.DecodeString(detail["gzip"].(string))
		if err != nil {
			t.Fatal(err)
		}
		zip, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		var tape struct {
			Format int
			Frames []struct{ Patch any }
		}
		if err := json.NewDecoder(zip).Decode(&tape); err != nil {
			t.Fatal(err)
		}
		zip.Close()
		if tape.Format != 1 || len(tape.Frames) != 3 {
			t.Fatal("expected opening, keep and surrender", len(tape.Frames))
		}
		state := tape.Frames[0].Patch.([]any)[0].(map[string]any)
		if state["you"].(map[string]any)["hand"] == nil || state["opponent"].(map[string]any)["hand"] != nil || state["opponent"].(map[string]any)["deck_summary"] != nil {
			t.Fatal("unexpected private view")
		}
		if tape.Frames[2].Patch.(map[string]any)["phase"].([]any)[0] != "game_over" {
			t.Fatal("missing result")
		}
	}
}
