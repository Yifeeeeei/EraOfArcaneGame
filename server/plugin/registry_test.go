package plugin_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/internal/bottest"
	"eraofarcane/plugin"
)

func TestDiscoveryAndPinnedSeat(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	t.Setenv("PLUGIN_TEST", "test-secret")
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("missing operator token")
		}
		switch r.URL.Path {
		case "/v1/health":
			io.WriteString(w, `{"ok":true}`)
		case "/v1/manifest":
			io.WriteString(w, `{"id":"example","protocol":1,"version":"1.2.3","capabilities":[{"type":"ai-opponent","version":1,"balance_versions":["1.0"]}]}`)
		case "/v1/ai/opponents":
			json.NewEncoder(w).Encode([]map[string]string{
				{"id": "broken", "name": "invalid", "deck_code": "unknown"},
				{"id": "pilot", "name": "example", "heroNumber": "4111002", "deck_code": bottest.DeckCode, "recipe": "王权纷争/示例", "title": "测试对手"},
				{"id": "base", "name": "standard", "heroNumber": "4111002", "deck_code": strings.Replace(bottest.DeckCode, "3121109", "3121001", 1)},
			})
		case "/v1/ai/decide":
			body, _ := io.ReadAll(r.Body)
			if strings.Contains(string(body), "private") || !strings.Contains(string(body), `"profile":"pilot"`) {
				t.Error("unexpected observation")
			}
			io.WriteString(w, `{"version":"1.2.3","revision":3,"action":{"action":"end_turn","expected_revision":8,"request_id":"unsafe"},"memory":{"x":1}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer svc.Close()
	cfg := plugin.Config{Plugins: []plugin.Service{{ID: "example", Endpoint: svc.URL, TokenEnv: "PLUGIN_TEST"}}}
	if err := plugin.Reload(ctx, cfg, "2.0"); err != nil || len(plugin.Profiles()) != 0 {
		t.Fatal("accepted wrong balance")
	}
	if err := plugin.Reload(ctx, cfg, "1.0"); err != nil || len(plugin.Profiles()) != 2 {
		t.Fatal("wrong catalog", err)
	}
	p, err := plugin.Lookup("example/pilot")
	if err != nil {
		t.Fatal(err)
	}
	if p.SupportsBase || p.Recipe != "王权纷争/示例" || p.Title != "测试对手" || !plugin.Profiles()[1].SupportsBase {
		t.Fatalf("bad public metadata: %+v", plugin.Profiles())
	}
	raw, _ := json.Marshal(plugin.Profiles())
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "deck_code") || strings.Contains(string(raw), svc.URL) {
		t.Fatal("private metadata leaked")
	}
	if err = plugin.Reload(ctx, plugin.Config{}, "1.0"); err != nil {
		t.Fatal(err)
	}
	if _, err = plugin.Lookup(p.ID); err == nil {
		t.Fatal("disabled opponent still registered")
	}
	session := p.Session()
	obs := game.DecisionObservation{State: json.RawMessage(`{"game_id":"private","pending_action":{"candidates":[{"zone":"player","name":"private","player_id":1},{"zone":"area","name":"private · square","target_owner":1}]},"revision":3,"phase":"main","decision_player":0,"you":{"player_id":0,"player_name":"private"},"opponent":{"player_id":1,"player_name":"private"}}`)}
	action, act, err := session.Decide(ctx, obs)
	if err != nil || !act || action.Action != "end_turn" || action.RequestID != "" || action.ExpectedRevision == nil || *action.ExpectedRevision != 3 {
		t.Fatal("old seat failed", err)
	}
	obs.State = json.RawMessage(`{"revision":4,"phase":"main","decision_player":0,"you":{"player_id":0}}`)
	if _, _, err = session.Decide(ctx, obs); err == nil {
		t.Fatal("accepted stale response")
	}
}
