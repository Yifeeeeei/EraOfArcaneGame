package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"eraofarcane/cards"
	"eraofarcane/game"
	bot "eraofarcane/internal/bottest"
	"eraofarcane/model"
)

func TestStatsDeckZones(t *testing.T) {
	s, _ := setupTestServer(t)
	defer s.Close()
	d, err := model.ParseDeckCode(testDeckCode + " // 4011001 1021001")
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Validate(cards.PlayableCardDB); err == nil {
		t.Fatal("invalid legacy extra zone accepted for new games")
	}
	d.ExtraDeck = nil
	d.MainDeck[0] = "4011001"
	if err = d.Validate(cards.PlayableCardDB); err == nil {
		t.Fatal("hero in main deck accepted")
	}
	t.Log("main deck rejected:", err)
}

func TestPublicStatsFilters(t *testing.T) {
	s, _ := setupTestServer(t)
	defer s.Close()
	for _, raw := range []string{"username=alice", "player_id=one", "room=1", "days=2", "side=other", "mode=3v3", "card=own:0", "card=own:4311003&card=own:4311003", "order=first&order=second", "profile=unknown", "side=pvp&source=external", "side=bot&source=other", "side=bot&source=external&profile=bad%20id", "group=raw", "card=own:4311003&card=enemy:4311003&card=used:4311003&card=without:4311003"} {
		q, _ := url.ParseQuery(raw)
		if _, ok := parseStats(q); ok {
			t.Errorf("accepted %s", raw)
		}
	}
}

// Run against a disposable Postgres instance. All tables are temporary and
// the single connection is closed before returning. Never use production.
func TestStatPostgres(t *testing.T) {
	dsn := os.Getenv("ARCANE_TEST_STATS_DSN")
	if dsn == "" {
		t.Skip("set ARCANE_TEST_STATS_DSN")
	}
	s, _ := setupTestServer(t)
	defer s.Close()
	t.Setenv("ARCANE_STAT_MIN", "10")
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	c := &Cloud{db: db, buildID: "test"}
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TEMP TABLE matches(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),mode text,status text,started timestamptz,result jsonb);
 CREATE TEMP TABLE seats(match_id uuid,slot int,deck text,player_id text);
 CREATE TEMP TABLE duel_replays(match_id uuid,source_id uuid);` + strings.ReplaceAll(statSchema, "CREATE TABLE IF NOT EXISTS", "CREATE TEMP TABLE IF NOT EXISTS"))
	cut := time.Now().UTC().Truncate(time.Hour*24).AddDate(0, 0, -1)
	run := func(raw string) statReport {
		t.Helper()
		q, _ := url.ParseQuery(raw)
		f, ok := parseStats(q)
		if !ok {
			t.Fatal(raw)
		}
		stmt, args := f.query(cut)
		v, e := c.aggregate(ctx, cut, stmt, args)
		if e != nil {
			t.Fatal(raw, e)
		}
		b, _ := json.Marshal(v)
		for _, k := range []string{"SECRET", "match_id", "slot", "player_id", "username", "deck_hash", "build"} {
			if strings.Contains(string(b), k) {
				t.Fatal(k)
			}
		}
		return v
	}
	seed := func(kind string) {
		t.Helper()
		var id string
		date := cut.Add(-time.Hour)
		if kind == "recent" {
			date = cut
		}
		var ended any = date
		u := &game.MatchUsage{Turns: 5, Seats: []game.SeatUsage{{Cards: map[string]*game.CardUsage{"3321002": {Learn: 1, Cast: 2, First: 3}}}, {}}}
		if kind == "plugin" {
			u.Seats[1].Bot = true
			u.Seats[1].Profile = "example/pilot"
			u.Seats[1].PluginID = "example"
			u.Seats[1].PluginVersion = "1.2.3"
		}
		if kind == "bot" {
			u.Seats[1].Bot = true
			u.Seats[1].Profile = bot.ProfileID
		}
		if kind == "external" || kind == "collision" {
			u.Seats[1].Bot = true
			u.Seats[1].External = true
			u.Seats[1].Profile = "codex"
			if kind == "collision" {
				u.Seats[1].Profile = bot.ProfileID
			}
		}
		payload := c.statPayload(u)
		if kind == "legacy" {
			ended = nil
			payload = nil
		}
		if kind == "fork" {
			payload = nil
		}
		err := db.QueryRow(`INSERT INTO matches(mode,status,started,result,stat_ended,stat_payload) VALUES('1v1','finished',$1,'{"winner":0,"reason":"surrender"}',$2,$3) RETURNING id`, date, ended, payload).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO seats VALUES($1,0,$2,'user:SECRET'),($1,1,$3,'user:SECRET2')`, id, testDeckCode+" // 4011001 1021001", strings.ReplaceAll(testDeckCode, "3321002", "3321003"))
		if err = c.indexMatch(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for range 9 {
		seed("pvp")
	}
	seed("recent")
	seed("fork")
	if x := run(""); x.Games != 0 || len(x.Rows) != 0 {
		t.Fatal("small sample or recent data exposed")
	}
	seed("pvp")
	x := run("card=own:3321002&card=own:4311003&card=enemy:4311003")
	if x.Games != 10 || x.Seats != 10 || x.Win != 100 {
		t.Fatal(x)
	}
	if x := run("card=own:4011001"); x.Games != 0 {
		t.Fatal("extra hero counted")
	}
	if x := run("group=copies&card=own:1021001"); len(x.Rows) != 1 || x.Rows[0].Key != "2" {
		t.Fatal("extra copy counted", x)
	}
	found := false
	for _, r := range x.Rows {
		if r.Key == "3321002" {
			found = true
			if r.Metrics["mean"] != 2 || r.Metrics["first"] != 3 || r.Metrics["useWin"] != 100 || !slices.Contains(r.Low, "useWin") {
				t.Fatal(r)
			}
		}
	}
	if !found {
		t.Fatal("missing card")
	}
	for _, q := range []string{"group=opponent&card=enemy:4311003", "group=month", "group=version", "group=initiative", "group=copies&card=own:1021001", "card=used:3321002", "card=enemyUsed:3321002", "order=second", "days=7"} {
		if x := run(q); x.Games != 10 || len(x.Rows) == 0 {
			t.Fatal(q, x)
		}
	}
	for range 10 {
		seed("legacy")
		seed("bot")
	}
	if x := run("group=initiative"); x.Games != 10 || x.Seats != 20 || len(x.Rows) != 2 || x.Rows[0].Share != 50 || x.Rows[1].Share != 50 {
		t.Fatal("unknown initiative counted", x)
	}
	if x := run("version=legacy"); x.Games != 10 || x.Rows[0].Metrics["mean"] != 0 {
		t.Fatal(x)
	}
	if x := run("side=vsbot&profile=" + bot.ProfileID); x.Games != 10 || x.Win != 100 {
		t.Fatal(x)
	}
	if x := run("side=bot"); x.Games != 10 || x.Win != 0 {
		t.Fatal(x)
	}
	if x := run(""); x.Games != 20 || x.Seats != 40 {
		t.Fatal(x)
	}
	for range 10 {
		seed("external")
		seed("collision")
	}
	for _, tc := range []struct {
		q     string
		games int
		win   float64
	}{
		{"", 20, 50}, {"side=bot&source=builtin", 10, 0}, {"side=bot&source=external", 20, 0},
		{"side=vsbot&source=external&profile=CODEX&card=enemy:3321003", 10, 100},
		{"side=bot&profile=" + bot.ProfileID, 10, 0}, {"side=bot&source=external&profile=" + bot.ProfileID, 10, 0},
		{"side=vsbot&source=external&profile=other", 0, 0},
	} {
		if x := run(tc.q); x.Games != tc.games || x.Win != tc.win {
			t.Fatalf("%s: %d games win %v", tc.q, x.Games, x.Win)
		}
	}
	// One rare inclusion must not be reconstructible through the complement.
	exec(`UPDATE match_stat_cards SET card_id=1021003 WHERE ctid IN (SELECT mc.ctid FROM match_stat_cards mc JOIN match_stat_seats ms USING(match_id,slot) WHERE mc.card_id=1021001 AND NOT ms.has_bot AND ms.ended_at < $1 LIMIT 1)`, cut)
	if x := run("card=without:1021003"); x.Games != 0 {
		t.Fatal("small exclusion leaked", x)
	}
	// Different opponents in the same team cannot satisfy a single combination.
	for range 10 {
		var id string
		if e := db.QueryRow(`INSERT INTO matches(mode,status,started,result) VALUES('2v2','finished',$1,'{"winner":0}') RETURNING id`, cut.Add(-time.Hour)).Scan(&id); e != nil {
			t.Fatal(e)
		}
		exec(`INSERT INTO seats VALUES($1,0,$2,'a'),($1,1,$2,'b'),($1,2,$2,'c'),($1,3,$3,'d')`, id, testDeckCode+" // 4011001 1021001", strings.ReplaceAll(testDeckCode, "3321002", "3321003"))
		if err = c.indexMatch(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if x := run("mode=2v2&card=enemy:3321002&card=enemy:3321003"); x.Games != 0 {
		t.Fatal("mixed two opponents", x)
	}
	if x := run("mode=2v2&card=enemy:3321003"); x.Games != 10 || x.Seats != 20 || x.Win != 100 {
		t.Fatal(x)
	}
	if err = c.indexMatch(ctx); err != sql.ErrNoRows {
		t.Fatal("work not consumed", err)
	}
	exec(`INSERT INTO matches(mode,status,started,stat_ended,stat_payload,result) VALUES('1v1','finished',now()-interval '30 days',now()-interval '30 days','{}','{"winner":"invalid"}')`)
	if err = c.indexMatch(ctx); err == nil {
		t.Fatal("invalid result silently consumed")
	}
	var pending int
	if e := db.QueryRow("SELECT count(*) FROM matches WHERE NOT stat_done AND stat_retry_at>now() AND stat_failures=1").Scan(&pending); e != nil || pending != 1 {
		t.Fatal(e, pending)
	}
	seed("recent")
	for range 10 {
		seed("plugin")
	}
	if x := run("side=bot&source=plugin&profile=example%2Fpilot"); x.Games != 10 || x.Profiles["example/pilot"] == "" {
		t.Fatalf("missing plugin results: %+v", x)
	}
	if x := run("side=bot&source=builtin"); x.Games != 20 {
		t.Fatal("old clients must see both server AI sources", x.Games)
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM match_stat_seats WHERE plugin_id='example' AND plugin_version='1.2.3'").Scan(&count); err != nil || count != 10 {
		t.Fatal(count, err)
	}
	if os.Getenv("ARCANE_STAT_VOLUME") == "1" {
		// Fixed two-seat benchmark. Only the temporary tables on this connection
		// are populated; synthetic rows are never imported into a game database.
		exec(`CREATE TEMP TABLE bench AS SELECT gen_random_uuid() AS id FROM generate_series(1,10000);
 INSERT INTO matches(id,mode,started,status,stat_done) SELECT id,'1v1',now()-interval '4 days','finished',true FROM bench;
 INSERT INTO match_stat_seats SELECT b.id,i,i,4311003,false,false,'','1v1',1-i*2,i=0,8,'surrender',v.id,now()-interval '4 days',now()-interval '4 days',decode(repeat('00',32),'hex'),true,'human' FROM bench b CROSS JOIN generate_series(0,1) i CROSS JOIN (SELECT id FROM stat_versions ORDER BY id LIMIT 1) v;
 INSERT INTO match_stat_cards SELECT b.id,i,n,1,1,0,1,1,0,0,3 FROM bench b CROSS JOIN generate_series(0,1) i CROSS JOIN (SELECT DISTINCT card_id AS n FROM match_stat_cards ORDER BY n DESC LIMIT 26) c;
 ANALYZE match_stat_seats; ANALYZE match_stat_cards;`)
		var size int64
		if err = db.QueryRow("select pg_total_relation_size('match_stat_seats')+pg_total_relation_size('match_stat_cards')").Scan(&size); err != nil {
			t.Fatal(err)
		}
		for _, query := range []string{"", "card=own:4311003&card=enemy:4311003", "group=opponent"} {
			start := time.Now()
			r := run(query)
			t.Logf("%d games, %.1f MiB including indexes, %q took %v", r.Games, float64(size)/(1<<20), query, time.Since(start))
		}
	}
}
