package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"eraofarcane/internal/bottest"
)

func TestSoloWins(t *testing.T) {
	dsn := os.Getenv("ARCANE_SOLO_TEST_DSN")
	if dsn == "" {
		t.Skip("set ARCANE_SOLO_TEST_DSN to run against a local PostgreSQL instance")
	}
	server, _ := setupTestServer(t)
	defer server.Close()
	bottest.Install(t, bottest.ThunderlightProfileID)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // keep the session's temporary tables
	_, err = db.Exec(`
		CREATE TEMP TABLE matches(id int, mode text, status text, result jsonb);
		CREATE TEMP TABLE seats(match_id int, slot int, username text, player_id text, name text, bot_profile text);
		CREATE TEMP TABLE match_stat_seats(match_id int, slot int, bot_profile text, bot_source text);
		INSERT INTO pg_temp.match_stat_seats VALUES (3,1,'old-service/duelist','plugin');
		INSERT INTO pg_temp.matches VALUES
			(1,'1v1','finished','{"winner":0}'),
			(2,'1v1','finished','{"winner":1}'),
			(3,'1v1','finished','{"winner":0}'),
			(4,'1v1','finished','{"winner":-2}'),
			(5,'2v2','finished','{"winner":0}'),
			(6,'1v1','interrupted',NULL),
			(7,'1v1','finished','{"winner":1}'),
			(8,'1v1','finished','{"winner":0}'),
			(9,'1v1','finished','{"winner":0}'),
			(10,'1v1','finished','{"winner":0}');
		INSERT INTO pg_temp.seats
			SELECT id,CASE WHEN id=2 THEN 1 ELSE 0 END,CASE WHEN id=3 THEN 'b' ELSE 'a' END,
				'user:1','同名玩家',NULL FROM pg_temp.matches;
		INSERT INTO pg_temp.seats VALUES
			(1,1,NULL,'bot_1','AI · 雷光气 · 索兰德',NULL),
			(2,0,NULL,'bot_2','旧名称','tournament-fire-v1'),
			(3,1,NULL,'bot_3','AI · 雷光气 · 索兰德',NULL),
			(8,1,'c','user:c','AI · 幻梦水 · 沃尔波特（强化）',NULL),
			(9,1,NULL,'bot_9','AI · 雷光气 · 索兰德','royal-thunderlight-midrange-v1'),
			(10,1,NULL,'bot_10','AI · 雷光气 · 索兰德','service/duelist');
		INSERT INTO pg_temp.seats
			SELECT id,1,NULL,'bot_x','AI','royal-big-earth-v1' FROM pg_temp.matches WHERE id BETWEEN 4 AND 7;`)
	if err != nil {
		t.Fatal(err)
	}
	c := &Cloud{db: db}
	for user, want := range map[string][]string{
		"a": {"royal-thunderlight-midrange-v1", "service/duelist", "tournament-fire-v1"},
		"b": {"old-service/duelist"},
		"c": {},
	} {
		req := httptest.NewRequest("GET", "/api/account/solo-wins", nil)
		w := httptest.NewRecorder()
		c.soloWins(w, req.WithContext(context.WithValue(req.Context(), identityKey{}, user)))
		var result struct{ Wins []string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !slices.Equal(result.Wins, want) {
			t.Errorf("user %s: got %d %s, want %v", user, w.Code, w.Body.String(), want)
		}
	}
}
