package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/internal/agentprofile"
	"eraofarcane/plugin"
)

// Public cohorts are fixed calendar windows, never arbitrary ranges. No
// identifiers, raw decks, logs or event timestamps leave the aggregate query.
type statFilter struct {
	mode, side, order, version, profile, source, group string
	days                                               int
	clauses                                            []string
}

func parseStats(q url.Values) (statFilter, bool) {
	f := statFilter{mode: q.Get("mode"), side: q.Get("side"), order: q.Get("order"), version: q.Get("version"), profile: q.Get("profile"), source: q.Get("source"), group: q.Get("group"), clauses: q["card"]}
	if f.mode == "" {
		f.mode = "1v1"
	}
	if f.side == "" {
		f.side = "pvp"
	}
	if f.mode != "1v1" && f.mode != "2v2" || len(f.version) > 48 || len(f.clauses) > 3 {
		return f, false
	}
	for k, v := range q {
		switch k {
		case "card":
			continue
		case "mode", "side", "order", "version", "profile", "source", "group", "days":
		default:
			return f, false
		}
		if len(v) != 1 {
			return f, false
		}
	}
	switch f.side {
	case "pvp", "human", "vsbot", "bot", "all", "mixed":
	default:
		return f, false
	}
	switch f.order {
	case "", "first", "second":
	default:
		return f, false
	}
	switch f.group {
	case "", "opponent", "month", "copies", "initiative", "version":
	default:
		return f, false
	}
	switch q.Get("days") {
	case "", "0":
	case "7", "30", "90", "365":
		f.days, _ = strconv.Atoi(q.Get("days"))
	default:
		return f, false
	}
	if f.source != "" || f.profile != "" {
		if f.side != "bot" && f.side != "vsbot" {
			return f, false
		}
		switch f.source {
		case "external":
			if f.profile != "" {
				label, err := agentprofile.Normalize(true, f.profile)
				if err != nil {
					return f, false
				}
				f.profile = label
			}
		case "", "builtin", "plugin":
			if f.profile != "" {
				if !plugin.ValidID(f.profile) {
					return f, false
				}
				if f.source == "" {
					f.source = "builtin"
				}
			}
		default:
			return f, false
		}
	}
	seen := map[string]bool{}
	for _, v := range f.clauses {
		a, b, ok := strings.Cut(v, ":")
		if !ok || cards.PlayableCardDB[b] == nil || seen[v] {
			return f, false
		}
		seen[v] = true
		switch a {
		case "own", "without", "used", "enemy", "enemyUsed":
		default:
			return f, false
		}
	}
	return f, true
}

// First use counts entry for companions, placement or activation for items,
// and committed casts (including defense) for skills. A seat only counts once.
const usedSQL = `(c.play_count>0 OR c.cast_count>0 OR (c.card_id BETWEEN 2000000 AND 2999999 AND c.activate_count>0))`

func (f statFilter) query(cut time.Time) (string, []any) {
	args := []any{cut, f.mode}
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	where := "s.ended_at < $1 AND s.mode=$2"
	if f.group == "initiative" {
		where += " AND s.first_player IS NOT NULL"
	}
	if f.days > 0 {
		where += " AND s.ended_at >= " + arg(cut.AddDate(0, 0, -f.days))
	}
	if f.version != "" {
		where += " AND v.balance=" + arg(f.version)
	}
	if f.order != "" {
		where += " AND s.first_player=" + arg(f.order == "first")
	}
	botFilter := func(alias string) string {
		expr := " AND " + alias + ".is_bot"
		if f.source == "builtin" {
			expr += " AND " + alias + ".bot_source IN ('builtin','plugin')"
		} else if f.source != "" {
			expr += " AND " + alias + ".bot_source=" + arg(f.source)
		}
		if f.profile != "" {
			expr += " AND " + alias + ".bot_profile=" + arg(f.profile)
		}
		return expr
	}
	switch f.side {
	case "pvp":
		where += " AND NOT s.has_bot"
	case "human":
		where += " AND NOT s.is_bot"
	case "vsbot":
		where += " AND s.has_bot AND NOT s.is_bot AND EXISTS(SELECT 1 FROM match_stat_seats x WHERE x.match_id=s.match_id AND x.team<>s.team" + botFilter("x") + ")"
	case "mixed":
		where += " AND s.has_bot"
	case "bot":
		where += botFilter("s")
	}
	// All opposing conditions must match the same opponent, even in teams.
	enemy := ""
	if f.side == "vsbot" {
		enemy = botFilter("x")
	}
	var own []string
	condition := func(alias, kind, id string) string {
		n, _ := strconv.Atoi(id)
		expr := "EXISTS(SELECT 1 FROM match_stat_cards c WHERE c.match_id=" + alias + ".match_id AND c.slot=" + alias + ".slot AND c.deck_count>0 AND c.card_id=" + arg(n)
		if kind == "used" || kind == "enemyUsed" {
			expr += " AND " + usedSQL
		}
		if kind == "without" {
			expr = "NOT " + expr
		}
		return " AND " + expr + ")"
	}
	for _, v := range f.clauses {
		k, id, _ := strings.Cut(v, ":")
		if strings.HasPrefix(k, "enemy") {
			enemy += condition("x", k, id)
		} else {
			own = append(own, condition("s", k, id))
		}
	}
	if enemy != "" {
		where += " AND EXISTS(SELECT 1 FROM match_stat_seats x WHERE x.match_id=s.match_id AND x.team<>s.team" + enemy + ")"
	}
	// Suppress combinations which differ from a parent cohort by only a
	// handful of matches. In particular, "without X" must not isolate X.
	guard := ""
	if len(own) > 0 {
		min := arg(statLimit("ARCANE_STAT_MIN", 10, 2))
		for i, clause := range own {
			parent := where
			for j, other := range own {
				if i != j {
					parent += other
				}
			}
			guard += " AND (SELECT count(DISTINCT s.match_id) FROM match_stat_seats s JOIN stat_versions v ON v.id=s.version_id WHERE " + parent + " AND NOT (" + strings.TrimPrefix(clause, " AND ") + ")) NOT BETWEEN 1 AND (" + min + "::int-1)"
		}
	}
	where += strings.Join(own, "")
	key := "c.card_id::text"
	source := "JOIN match_stat_cards c ON c.match_id=s.match_id AND c.slot=s.slot AND c.deck_count>0"
	switch f.group {
	case "opponent":
		source = `JOIN LATERAL (SELECT DISTINCT card_id FROM match_stat_seats x JOIN match_stat_cards y USING(match_id,slot)
 WHERE x.match_id=s.match_id AND x.team<>s.team AND y.deck_count>0` + enemy + `) c ON true`
	case "month":
		key = "to_char(s.ended_at AT TIME ZONE 'UTC','YYYY-MM')"
		source = ""
	case "version":
		key = "s.balance"
		source = ""
	case "initiative":
		key = "CASE WHEN first_player THEN 'first' ELSE 'second' END"
		source = ""
	case "copies":
		if len(f.clauses) == 0 || !strings.HasPrefix(f.clauses[0], "own:") {
			return "", nil
		}
		num, _ := strconv.Atoi(strings.TrimPrefix(f.clauses[0], "own:"))
		key = "c.deck_count::text"
		source += " AND c.card_id=" + arg(num)
	}
	metrics := "0,0,0,0,0,0,0,0,0,0,0,0,0,0,0"
	if f.group == "" || f.group == "copies" {
		metrics = `count(DISTINCT s.match_id) FILTER(WHERE detailed),count(*) FILTER(WHERE detailed),
 count(DISTINCT s.match_id) FILTER(WHERE hand_count>0),count(*) FILTER(WHERE hand_count>0),
 count(DISTINCT s.match_id) FILTER(WHERE learn_count>0),count(*) FILTER(WHERE learn_count>0),
 count(DISTINCT s.match_id) FILTER(WHERE ` + usedSQL + `),count(*) FILTER(WHERE ` + usedSQL + `),
 count(*) FILTER(WHERE ` + usedSQL + ` AND result=1),
 coalesce(avg(first_play_turn),0)::float8,
 coalesce(avg(CASE WHEN c.card_id BETWEEN 2000000 AND 2999999 THEN greatest(play_count,activate_count) ELSE play_count+cast_count END),0)::float8,
 count(DISTINCT s.match_id) FILTER(WHERE deck_count>=2),count(*) FILTER(WHERE deck_count>=2),
 count(DISTINCT s.match_id) FILTER(WHERE activate_count>0),count(*) FILTER(WHERE activate_count>0)`
	}
	return `WITH cohort AS MATERIALIZED (SELECT s.match_id,s.slot,s.team,s.result,s.first_player,s.detailed,s.ended_at,v.balance
 FROM match_stat_seats s JOIN stat_versions v ON s.version_id=v.id WHERE ` + where + `),
 totals AS (SELECT count(distinct match_id) games,count(*) seats,count(*) FILTER(WHERE result=1) wins FROM cohort)
 SELECT games,seats,wins,k.* FROM totals CROSS JOIN (
 SELECT ` + key + ` AS label,count(distinct s.match_id),count(*),count(*) FILTER(WHERE result=1),` + metrics + `
 FROM cohort s ` + source + ` GROUP BY 1) k WHERE true ` + guard + ` ORDER BY 5 DESC,4`, args
}

type statRow struct {
	Key     string             `json:"key"`
	Games   int                `json:"games"`
	Seats   int                `json:"seats"`
	Win     float64            `json:"win"`
	Share   float64            `json:"share"`
	Low     []string           `json:"low,omitempty"`
	Metrics map[string]float64 `json:"metrics"`
}
type statReport struct {
	Through  string            `json:"through"`
	Minimum  int               `json:"minimum"`
	Warning  int               `json:"warning"`
	Games    int               `json:"games"`
	Seats    int               `json:"seats"`
	Win      float64           `json:"win"`
	Rows     []statRow         `json:"rows"`
	Versions []string          `json:"versions"`
	Profiles map[string]string `json:"profiles"`
}

func pct(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return math.Round(1000*float64(a)/float64(b)) / 10
}
func statLimit(name string, def, low int) int {
	n, e := strconv.Atoi(os.Getenv(name))
	if e != nil || n < low || n > 100000 {
		return def
	}
	return n
}

type statCounts struct {
	detailed, known, hand, hands, learn, learns, used, uses, wins, full, fullSeats, active, activated int
	first, mean                                                                                       float64
}

func (n statCounts) public(min int) map[string]float64 {
	out := map[string]float64{}
	// Suppress rare subsets and small non-empty complements separately.
	safe := func(a, b int) bool { return a == 0 || (a >= min && (b == n.known || n.known-b >= min)) }
	if n.detailed >= min {
		if safe(n.hand, n.hands) {
			out["hand"] = pct(n.hands, n.known)
		}
		if safe(n.learn, n.learns) {
			out["learn"] = pct(n.learns, n.known)
		}
		if n.active > 0 && safe(n.active, n.activated) {
			out["activate"] = pct(n.activated, n.known)
		}
		if safe(n.used, n.uses) {
			out["use"] = pct(n.uses, n.known)
			if n.uses > 0 {
				out["useWin"] = pct(n.wins, n.uses)
				out["first"] = math.Round(n.first*10) / 10
			}
			out["mean"] = math.Round(n.mean*100) / 100
		}
	}
	return out
}

var statReads = make(chan struct{}, 2)
var statMu sync.Mutex
var statLast = map[string]time.Time{}

func allowStat(user string, now time.Time) bool {
	statMu.Lock()
	defer statMu.Unlock()
	if now.Sub(statLast[user]) < 350*time.Millisecond {
		return false
	}
	if len(statLast) > 2048 {
		for k, v := range statLast {
			if now.Sub(v) > time.Minute {
				delete(statLast, k)
			}
		}
	}
	statLast[user] = now
	return true
}

func (c *Cloud) statistics(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	f, ok := parseStats(q)
	if err != nil || !ok {
		jsonError(w, "不支持该筛选条件", 400)
		return
	}
	now := time.Now().UTC()
	cut := now.Truncate(24*time.Hour).AddDate(0, 0, -statLimit("ARCANE_STAT_DELAY_DAYS", 1, 1))
	stmt, args := f.query(cut)
	if stmt == "" {
		jsonError(w, "不支持该筛选条件", 400)
		return
	}
	if !allowStat(identity(r), now) {
		jsonError(w, "查询过于频繁，请稍后再试", 429)
		return
	}
	select {
	case statReads <- struct{}{}:
		defer func() { <-statReads }()
	default:
		jsonError(w, "统计繁忙，请稍后重试", 503)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	report, err := c.aggregate(ctx, cut, stmt, args)
	if err != nil {
		jsonError(w, "统计暂时不可用", 503)
		return
	}
	json.NewEncoder(w).Encode(report)
}

func (c *Cloud) aggregate(ctx context.Context, cut time.Time, stmt string, args []any) (statReport, error) {
	min := statLimit("ARCANE_STAT_MIN", 10, 2)
	out := statReport{Through: cut.AddDate(0, 0, -1).Format(time.DateOnly), Minimum: min, Warning: max(min, statLimit("ARCANE_STAT_WARN", 30, 2)), Rows: []statRow{}, Versions: []string{}, Profiles: map[string]string{}}
	for _, p := range plugin.Profiles() {
		out.Profiles[p.ID] = p.Name
	}
	historical, err := c.db.QueryContext(ctx, "SELECT bot_profile FROM match_stat_seats WHERE bot_source IN ('builtin','plugin') AND ended_at<$1 AND bot_profile<>'' GROUP BY bot_profile HAVING count(DISTINCT match_id)>=$2", cut, min)
	if err != nil {
		return out, err
	}
	for historical.Next() {
		var id string
		if err = historical.Scan(&id); err != nil {
			historical.Close()
			return out, err
		}
		if out.Profiles[id] == "" {
			out.Profiles[id] = id
		}
	}
	historical.Close()
	if err = historical.Err(); err != nil {
		return out, err
	}
	v, err := c.db.QueryContext(ctx, "SELECT DISTINCT balance FROM stat_versions v WHERE EXISTS (SELECT FROM match_stat_seats s WHERE s.version_id=v.id AND s.ended_at<$1) ORDER BY balance DESC", cut)
	if err != nil {
		return out, err
	}
	for v.Next() {
		var name string
		if err = v.Scan(&name); err != nil {
			v.Close()
			return out, err
		}
		out.Versions = append(out.Versions, name)
	}
	v.Close()
	if v.Err() != nil {
		return out, v.Err()
	}
	rows, err := c.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var games, seats, wins, won int
		var x statRow
		var n statCounts
		if err = rows.Scan(&games, &seats, &wins, &x.Key, &x.Games, &x.Seats, &won, &n.detailed, &n.known, &n.hand, &n.hands, &n.learn, &n.learns, &n.used, &n.uses, &n.wins, &n.first, &n.mean, &n.full, &n.fullSeats, &n.active, &n.activated); err != nil {
			return out, err
		}
		if games < min {
			continue
		}
		out.Games = games
		out.Seats = seats
		out.Win = pct(wins, seats)
		if x.Games < min || (seats > x.Seats && seats-x.Seats < min) {
			continue
		}
		x.Share = pct(x.Seats, seats)
		x.Win = pct(won, x.Seats)
		x.Metrics = n.public(min)
		if card := cards.PlayableCardDB[x.Key]; card != nil && n.known+n.fullSeats > 0 {
			if card.IsHero() || card.IsSkill() || card.HasTag("传奇") {
				x.Metrics["full"] = 100
			} else if n.full == 0 || n.full >= min && (n.fullSeats == x.Seats || x.Seats-n.fullSeats >= min) {
				x.Metrics["full"] = pct(n.fullSeats, x.Seats)
			}
		}
		if n.detailed >= min && n.active == 0 && game.HasActivationMetric(cards.PlayableCardDB[x.Key]) {
			x.Metrics["activate"] = 0
		}
		for _, metric := range []string{"hand", "learn", "activate", "use", "mean", "useWin", "first"} {
			if _, ok := x.Metrics[metric]; !ok {
				continue
			}
			sample := n.detailed
			if metric == "useWin" || metric == "first" {
				sample = n.used
			}
			if sample < out.Warning {
				x.Low = append(x.Low, metric)
			}
		}
		out.Rows = append(out.Rows, x)
	}
	return out, rows.Err()
}
