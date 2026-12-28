package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"eraofarcane/cards"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

var replayCardVersion = sync.OnceValue(func() string {
	b, _ := json.Marshal(cards.PlayableCardsSorted())
	digest := sha256.Sum256(b)
	return hex.EncodeToString(digest[:])
})

var artRevision = regexp.MustCompile("/cards/([0-9a-f]{40})/")

func replayArtVersion() string {
	data, _ := os.ReadFile("/etc/arcane-art/art-release.js")
	if m := artRevision.FindSubmatch(data); len(m) > 1 {
		return string(m[1])
	}
	return ""
}

const archivePage = 20

var replayID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func (c *Cloud) replayList(w http.ResponseWriter, r *http.Request) { c.readArchive(w, r, "") }
func (c *Cloud) replayDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !replayID.MatchString(id) {
		jsonError(w, "未找到回放", 404)
		return
	}
	c.readArchive(w, r, id)
}

// Both endpoints bind the view to the authenticated seat. Only the detail
// query reads BYTEA. Never return decks, the command journal or the fork seed.
func (c *Cloud) readArchive(w http.ResponseWriter, r *http.Request, id string) {
	page := 1
	var q, filter string
	if id == "" {
		args := r.URL.Query()
		if args.Has("page") {
			page, _ = strconv.Atoi(args.Get("page"))
		}
		q = strings.TrimSpace(args.Get("q"))
		filter = args.Get("result")
		if page < 1 || page > 10000000 || len(q) > 200 || (filter != "" && filter != "胜利" && filter != "失败" && filter != "平局" && filter != "中断") {
			jsonError(w, "查询条件有误", 400)
			return
		}
	}
	payload := "NULL::bytea"
	if id != "" {
		payload = "v.tape"
	}
	rows, err := c.db.QueryContext(r.Context(), `
 WITH history AS (
 SELECT m.id,m.room,m.started,m.mode,s.slot,
 CASE WHEN m.status='interrupted' THEN '中断'
 WHEN (m.result->>'winner')::int<0 THEN '平局'
 WHEN (m.result->>'winner')::int=CASE WHEN m.mode='2v2' THEN s.slot/2 ELSE s.slot END THEN '胜利'
 ELSE '失败' END outcome
 FROM seats s JOIN matches m ON m.id=s.match_id
 WHERE s.username=$1 AND m.status IN ('finished','interrupted')
 AND ($2='' OR m.id=nullif($2,'')::uuid)
 AND NOT EXISTS (SELECT FROM seats t WHERE t.match_id=m.id AND t.player_id='lesson_opponent')
 AND ($3='' OR strpos(m.room,$3)>0 OR EXISTS(SELECT FROM seats p WHERE p.match_id=m.id AND strpos(lower(p.name),lower($3))>0))
 ), page AS (
 SELECT * FROM history WHERE $4='' OR outcome=$4 ORDER BY started DESC,id DESC LIMIT 21 OFFSET $5
 )
 SELECT jsonb_build_object('id','cloud-'||p.id,'room',p.room,'at',floor(extract(epoch from p.started)*1000),
 'slot',p.slot,'mode',p.mode,'result',p.outcome,'players',a.names,'hero_ids',a.heroes,
 'type',CASE WHEN p.mode='1v1' AND a.has_bot THEN '单人' ELSE p.mode END,
 'turns',v.turns,'steps',v.steps,'partial',v.partial,'bytes',octet_length(v.tape),
 'format',v.format_version,'server_version',v.server_version,'card_version',v.card_version,'art_version',v.art_version),`+payload+`
 FROM page p LEFT JOIN match_replays v ON v.match_id=p.id AND v.slot=p.slot
 CROSS JOIN LATERAL (SELECT jsonb_agg(name ORDER BY slot) names,
 jsonb_agg(trim(split_part(deck,'//',1)) ORDER BY slot) heroes,
 bool_or(username IS NULL) has_bot FROM seats WHERE match_id=p.id) a
 ORDER BY p.started DESC,p.id DESC`, identity(r), id, q, filter, (page-1)*archivePage)
	if err != nil {
		jsonError(w, "读取战绩失败", 503)
		return
	}
	defer rows.Close()
	records := []map[string]any{}
	for rows.Next() {
		var raw, tape []byte
		var m map[string]any
		if rows.Scan(&raw, &tape) != nil || json.Unmarshal(raw, &m) != nil {
			jsonError(w, "战绩读取失败", 503)
			return
		}
		var heroes []string
		for _, number := range m["hero_ids"].([]any) {
			hero := ""
			if def := cards.PlayableCardDB[number.(string)]; def != nil {
				hero = def.Name
			}
			heroes = append(heroes, hero)
		}
		m["heroes"] = heroes
		if id != "" {
			if len(tape) == 0 {
				break
			}
			// Release the connection before encoding or waiting on a slow client.
			if err := rows.Close(); err != nil || rows.Err() != nil {
				jsonError(w, "战绩读取失败", 503)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"meta": m, "gzip": tape})
			return
		}
		records = append(records, m)
	}
	if rows.Err() != nil {
		jsonError(w, "战绩读取失败", 503)
		return
	}
	if id != "" {
		jsonError(w, "未找到回放", 404)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"records": records[:min(len(records), archivePage)], "more": len(records) > archivePage})
}
