package api

import (
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/match"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestCatalogMatchesPlayablePoolAndRevalidates(t *testing.T) {
	server, _ := setupTestServer(t)
	defer server.Close()
	mux := server.Config.Handler
	request := httptest.NewRequest(http.MethodGet, "/api/cards", nil)
	result := httptest.NewRecorder()
	mux.ServeHTTP(result, request)
	var catalog map[string]struct {
		Number  string `json:"number"`
		Version string `json:"version_name"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog) != len(cards.PlayableCardDB) {
		t.Fatal("catalog size differs from active card pool")
	}
	for id, definition := range cards.PlayableCardDB {
		if catalog[id].Number != id || catalog[id].Version != definition.VersionName {
			t.Fatalf("wrong card or version for %s", id)
		}
	}
	tag := result.Header().Get("ETag")
	request.Header.Set("If-None-Match", tag)
	result = httptest.NewRecorder()
	mux.ServeHTTP(result, request)
	if tag == "" || result.Code != http.StatusNotModified || result.Body.Len() != 0 {
		t.Fatalf("expected revalidation, got %d and %d bytes", result.Code, result.Body.Len())
	}

	request = httptest.NewRequest("POST", "/api/deck/validate", strings.NewReader(`{"deck_code":"`+testDeckCode+`"}`))
	result = httptest.NewRecorder()
	mux.ServeHTTP(result, request)
	var deck struct {
		Versions []string `json:"supported_versions"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &deck); err != nil || !slices.Equal(deck.Versions, cards.SupportedVersionNames) {
		t.Fatalf("deck validation omitted supported versions: %s", result.Body.String())
	}
}

func TestDisablingPlaytestRoutesPreservesNormalRooms(t *testing.T) {
	mux := http.NewServeMux()
	manager := match.NewRoomManager()
	SetupRoutesWithOptions(mux, manager, RouteOptions{TestRooms: false})
	for _, path := range []string{"create", "add-card", "elements", "card-state", "state"} {
		result := httptest.NewRecorder()
		mux.ServeHTTP(result, httptest.NewRequest("POST", "/api/test-room/"+path, nil))
		if result.Code != http.StatusForbidden || len(manager.ListRooms()) > 0 {
			t.Fatalf("test-room route %s returned %d", path, result.Code)
		}
	}
	result := httptest.NewRecorder()
	mux.ServeHTTP(result, httptest.NewRequest("POST", "/api/room/create", nil))
	if result.Code != http.StatusOK || len(manager.ListRooms()) != 1 {
		t.Fatalf("ordinary room unavailable: %s", result.Body.String())
	}
}

func TestRoomOptionsAreValidatedBeforeCreation(t *testing.T) {
	server, manager := setupTestServer(t)
	defer server.Close()
	solo := httptest.NewRequest("POST", "/api/solo/create", strings.NewReader(`{"profile":"royal-fire-aggro-v1"} {}`))
	result := httptest.NewRecorder()
	server.Config.Handler.ServeHTTP(result, solo)
	if result.Code != http.StatusBadRequest || len(manager.ListRooms()) != 0 {
		t.Fatalf("invalid options created a solo room or returned %d", result.Code)
	}
	for _, body := range []string{`{} {}`, `{} trailing`, `{"mode":"` + strings.Repeat("x", 1<<20) + `"}`} {
		req := httptest.NewRequest("POST", "/api/room/create", strings.NewReader(body))
		rec := httptest.NewRecorder()
		server.Config.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || len(manager.ListRooms()) != 0 {
			t.Fatalf("unexpected room creation or status %d", rec.Code)
		}
	}
}
