// Package bottest provides static test fixtures, never a production fallback.
package bottest

import (
	"context"
	"encoding/json"

	"eraofarcane/plugin"
	"net/http"
	"net/http/httptest"
	"testing"
)

func Install(t *testing.T, ids ...string) {
	t.Helper()
	InstallWithHandler(t, nil, ids...)
}

func InstallWithHandler(t *testing.T, decide http.HandlerFunc, ids ...string) {
	t.Helper()
	var rows []map[string]string
	for _, id := range append([]string{ProfileID}, ids...) {
		name, d := Fixture(id)
		rows = append(rows, map[string]string{"id": id, "name": name, "heroNumber": d.HeroID, "deck_code": d.ToDeckCode()})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/health":
			w.Write([]byte(`{"ok":true}`))
		case "/v1/manifest":
			w.Write([]byte(`{"id":"official-ai","version":"1.0.0","protocol":1,"capabilities":[{"type":"ai-opponent","version":1,"balance_versions":["1.0"]}]}`))
		case "/v1/ai/opponents":
			json.NewEncoder(w).Encode(rows)
		case "/v1/ai/decide":
			if decide != nil {
				decide(w, r)
				return
			}
			var q struct{ Revision uint64 }
			json.NewDecoder(r.Body).Decode(&q)
			json.NewEncoder(w).Encode(map[string]any{"revision": q.Revision, "version": "1.0.0", "action": map[string]any{"action": "mulligan", "data": map[string]bool{"keep": true}}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() { plugin.Reload(context.Background(), plugin.Config{}, "1.0"); srv.Close() })
	if err := plugin.Reload(t.Context(), plugin.Config{Plugins: []plugin.Service{{ID: "official-ai", Endpoint: srv.URL}}}, "1.0"); err != nil || len(plugin.Profiles()) != len(rows) {
		t.Fatalf("test catalog: %v, %d", err, len(plugin.Profiles()))
	}
}
