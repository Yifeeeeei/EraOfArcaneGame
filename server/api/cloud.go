package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"eraofarcane/match"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/argon2"
)

type Cloud struct {
	buildID string
	db      *sql.DB
	lock    *sql.Conn
	origin  string
	secure  bool
	hashes  chan struct{}
}

type identityKey struct{}

func identity(r *http.Request) string {
	user, _ := r.Context().Value(identityKey{}).(string)
	return user
}

func OpenCloud(ctx context.Context, dsn, origin string) (*Cloud, error) {
	if !strings.HasPrefix(origin, "https://") && origin != "http://localhost:8080" && origin != "http://127.0.0.1:8080" {
		return nil, errors.New("PUBLIC_ORIGIN must be HTTPS or local port 8080")
	}
	buildID, err := executableDigest()
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	c := &Cloud{buildID: buildID, db: db, origin: origin, secure: strings.HasPrefix(origin, "https://"), hashes: make(chan struct{}, 2)}
	c.lock, err = db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	var held bool
	err = c.lock.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(7213412)").Scan(&held)
	if err == nil && !held {
		err = errors.New("another game server owns this database")
	}
	if err == nil {
		_, err = c.lock.ExecContext(ctx, `
 CREATE TABLE IF NOT EXISTS accounts (
 username text PRIMARY KEY, salt bytea NOT NULL, password_hash bytea NOT NULL
 );
 CREATE TABLE IF NOT EXISTS sessions (
 digest bytea PRIMARY KEY, username text NOT NULL REFERENCES accounts, expires timestamptz NOT NULL
 );
 CREATE TABLE IF NOT EXISTS devices (
 digest bytea PRIMARY KEY, username text NOT NULL REFERENCES accounts, expires timestamptz NOT NULL
 );
 ALTER TABLE sessions ADD COLUMN IF NOT EXISTS device bytea REFERENCES devices(digest) ON DELETE CASCADE;
 CREATE INDEX IF NOT EXISTS sessions_device ON sessions(device);
 CREATE TABLE IF NOT EXISTS deck_backups (
 username text PRIMARY KEY REFERENCES accounts, data jsonb NOT NULL, updated timestamptz NOT NULL DEFAULT now()
 );
 CREATE TABLE IF NOT EXISTS matches (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), room text NOT NULL, mode text NOT NULL,
 started timestamptz NOT NULL DEFAULT now(), status text NOT NULL DEFAULT 'active', result jsonb
 );
 CREATE TABLE IF NOT EXISTS seats (
 match_id uuid REFERENCES matches, slot int, username text REFERENCES accounts, player_id text NOT NULL,
 name text NOT NULL, deck text NOT NULL, PRIMARY KEY(match_id,slot)
 );
 ALTER TABLE seats ADD COLUMN IF NOT EXISTS bot_profile text;
 CREATE TABLE IF NOT EXISTS match_replays (
 match_id uuid NOT NULL, slot int NOT NULL, format_version int NOT NULL,
 server_version text NOT NULL, card_version text NOT NULL, art_version text NOT NULL,
 turns int NOT NULL, steps int NOT NULL, partial boolean NOT NULL, tape bytea NOT NULL,
 PRIMARY KEY(match_id,slot), FOREIGN KEY(match_id,slot) REFERENCES seats(match_id,slot) ON DELETE CASCADE
 );
 CREATE INDEX IF NOT EXISTS matches_archive ON matches(started DESC,id DESC) WHERE status IN ('finished','interrupted');
 CREATE INDEX IF NOT EXISTS seats_user ON seats(username);
 CREATE TABLE IF NOT EXISTS actions (
 match_id uuid REFERENCES matches, seq bigint, slot int, request_id text, command jsonb NOT NULL,
 revision bigint NOT NULL, PRIMARY KEY(match_id,seq), UNIQUE(match_id,slot,request_id)
 );
 ALTER TABLE actions ADD COLUMN IF NOT EXISTS replay_digest bytea;
 ALTER TABLE actions ADD COLUMN IF NOT EXISTS rejected boolean;
 CREATE TABLE IF NOT EXISTS duel_replays (
 match_id uuid PRIMARY KEY REFERENCES matches, build_id text NOT NULL, setup jsonb NOT NULL,
 source_id uuid REFERENCES matches, source_seq bigint
 );
 DELETE FROM sessions WHERE expires <= now();
 DELETE FROM devices WHERE expires <= now();
 DELETE FROM accounts a WHERE username LIKE 'guest-%'
 AND NOT EXISTS (SELECT 1 FROM sessions WHERE username=a.username)
 AND NOT EXISTS (SELECT 1 FROM seats WHERE username=a.username)
 AND NOT EXISTS (SELECT 1 FROM deck_backups WHERE username=a.username);
 UPDATE matches SET status='interrupted' WHERE status='active';
 `+statSchema)
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *Cloud) Close() { c.lock.Close(); c.db.Close() }

func (c *Cloud) Monitor(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check, cancel := context.WithTimeout(ctx, 4*time.Second)
			err := c.lock.PingContext(check)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Fatal("lost database ownership: ", err)
			}
		}
	}
}

var validUser = regexp.MustCompile(`^[a-zA-Z0-9_]{3,32}$`)

const sessionCookie = "arcane_session"

func (c *Cloud) login(w http.ResponseWriter, r *http.Request) {
	var input struct{ Username, Password string }
	if decodeRequestLimit(w, r, &input, 2048) != nil || !validUser.MatchString(input.Username) || len(input.Password) < 8 || len(input.Password) > 128 {
		jsonError(w, "用户名需为 3–32 位字母、数字或下划线，密码需为 8–128 字节", 400)
		return
	}
	select {
	case c.hashes <- struct{}{}:
		defer func() { <-c.hashes }()
	default:
		jsonError(w, "请稍后重试", 429)
		return
	}
	user := strings.ToLower(input.Username)
	ctx := r.Context()
	salt := make([]byte, 16)
	var stored []byte
	register := r.URL.Path == "/api/account/register"
	if register {
		rand.Read(salt)
	} else {
		err := c.db.QueryRowContext(ctx, "SELECT salt,password_hash FROM accounts WHERE username=$1", user).Scan(&salt, &stored)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			jsonError(w, "数据库暂不可用", 503)
			return
		}
	}
	hash := argon2.IDKey([]byte(input.Password), salt, 3, 64*1024, 1, 32)
	if register {
		res, err := c.db.ExecContext(ctx, "INSERT INTO accounts VALUES($1,$2,$3) ON CONFLICT DO NOTHING", user, salt, hash)
		if err != nil {
			jsonError(w, "注册失败", 503)
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			jsonError(w, "用户名已被使用", 409)
			return
		}
	} else if subtle.ConstantTimeCompare(hash, stored) != 1 {
		jsonError(w, "账号或密码错误", 401)
		return
	}
	c.startSession(w, r, user, 7*86400)
}

func (c *Cloud) guest(w http.ResponseWriter, r *http.Request) {
	user := "guest-" + strings.ToLower(rand.Text())
	_, err := c.db.ExecContext(r.Context(), "INSERT INTO accounts VALUES ($1, ''::bytea, ''::bytea)", user)
	if err != nil {
		jsonError(w, "游客登录失败", 503)
		return
	}
	c.startSession(w, r, user, 86400)
}

func (c *Cloud) startSession(w http.ResponseWriter, r *http.Request, user string, seconds int) {
	value := newToken()
	digest := sha256.Sum256([]byte(value))
	guest := strings.HasPrefix(user, "guest-")
	reply := map[string]any{"username": user, "guest": guest}
	var device []byte
	tx, err := c.db.BeginTx(r.Context(), nil)
	if err != nil {
		jsonError(w, "登录失败", 503)
		return
	}
	defer tx.Rollback()
	if !guest && r.Header.Get("X-Arcane-Desktop") == "1" {
		token := newToken()
		hash := sha256.Sum256([]byte(token))
		device = hash[:]
		_, err = tx.ExecContext(r.Context(), "INSERT INTO devices VALUES($1,$2,now()+interval '90 days')", device, user)
		if err != nil {
			jsonError(w, "设备登录失败", 503)
			return
		}
		reply["device_token"] = token
		seconds = 86400
	}
	_, err = tx.ExecContext(r.Context(), "INSERT INTO sessions(digest,username,expires,device) VALUES($1,$2,now()+$3*interval '1 second',$4)", digest[:], user, seconds, device)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		jsonError(w, "登录失败", 503)
		return
	}
	c.cookie(w, value, seconds)
	json.NewEncoder(w).Encode(reply)
}

func (c *Cloud) cookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", MaxAge: age, HttpOnly: true, Secure: c.secure, SameSite: http.SameSiteStrictMode})
}

func (c *Cloud) Handler(rm *match.RoomManager, dir string) http.Handler {
	rm.SetJournal(c)
	mux := http.NewServeMux()
	SetupRoutesWithOptions(mux, rm, RouteOptions{APIOnly: true, AdventureDir: dir})
	mux.HandleFunc("POST /api/account/register", c.login)
	mux.HandleFunc("POST /api/account/login", c.login)
	mux.HandleFunc("POST /api/account/guest", c.guest)
	mux.HandleFunc("POST /api/account/device/refresh", c.refreshDevice)
	mux.HandleFunc("POST /api/account/device/revoke", c.revokeDevice)
	mux.HandleFunc("GET /api/account/me", c.me)
	mux.HandleFunc("GET /api/account/solo-wins", c.soloWins)
	mux.HandleFunc("GET /api/stats", c.statistics)
	mux.HandleFunc("GET /api/account/replays", c.replayList)
	mux.HandleFunc("GET /api/account/replays/{id}", c.replayDetail)
	mux.HandleFunc("PUT /api/account/decks", c.decks)
	mux.HandleFunc("GET /api/account/decks", c.decks)
	mux.HandleFunc("GET /api/account/config", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"enabled":true,"replays":true}`)) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if c.db.PingContext(r.Context()) != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		w.Write([]byte("ok"))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		if path == "/ws" || r.Method != "GET" && r.Method != "HEAD" {
			if r.Header.Get("Origin") != c.origin {
				jsonError(w, "来源不允许", 403)
				return
			}
		}
		switch path {
		case "/api/account/device/refresh", "/api/account/device/revoke":
			mux.ServeHTTP(w, r)
			return
		case "/api/account/config", "/api/account/login", "/api/account/register", "/api/account/guest", "/healthz", "/api/cards", "/api/room/options", "/api/deck/validate", "/api/adventure/book":
			mux.ServeHTTP(w, r)
			return
		}
		cookie, err := r.Cookie(sessionCookie)
		var user string
		if err == nil {
			digest := sha256.Sum256([]byte(cookie.Value))
			err = c.db.QueryRowContext(r.Context(), "SELECT username FROM sessions WHERE digest=$1 AND expires>now()", digest[:]).Scan(&user)
			if path == "/api/account/logout" && r.Method == "POST" && err == nil {
				if _, err = c.db.ExecContext(r.Context(), "WITH gone AS (DELETE FROM sessions WHERE digest=$1 RETURNING device) DELETE FROM devices WHERE digest IN (SELECT device FROM gone)", digest[:]); err != nil {
					jsonError(w, "退出失败", 503)
					return
				}
				c.cookie(w, "", -1)
				w.Write([]byte("{}"))
				return
			}
		}
		if err != nil {
			jsonError(w, "请先登录", 401)
			return
		}
		if path == "/ws" && r.URL.Query().Get("join") != "frame" {
			jsonError(w, "请使用入座消息", 400)
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, user)))
	})
}

func (c *Cloud) me(w http.ResponseWriter, r *http.Request) {
	// Hide historical tutorial rows before applying the history limit. They
	// used the duel mode and could be marked interrupted by a server restart.
	rows, err := c.db.QueryContext(r.Context(), `SELECT m.room,s.player_id,s.name,m.status,m.id FROM matches m JOIN seats s ON m.id=s.match_id
 WHERE s.username=$1 AND NOT starts_with(s.player_id,$2) ORDER BY m.started DESC LIMIT 20`, identity(r), match.TutorialPlayerPrefix)
	if err != nil {
		jsonError(w, "读取对局失败", 503)
		return
	}
	defer rows.Close()
	matches := []map[string]any{}
	for rows.Next() {
		var room, id, name, status, matchID string
		if rows.Scan(&room, &id, &name, &status, &matchID) != nil {
			jsonError(w, "读取对局失败", 503)
			return
		}
		matches = append(matches, map[string]any{"room": room, "player_id": id, "player_name": name, "status": status, "resume": true, "match_id": matchID})
	}
	if rows.Err() != nil {
		jsonError(w, "读取对局失败", 503)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"username": identity(r), "matches": matches, "guest": strings.HasPrefix(identity(r), "guest-")})
}

func (c *Cloud) decks(w http.ResponseWriter, r *http.Request) {
	user := identity(r)
	if r.Method == "GET" {
		var data []byte
		err := c.db.QueryRowContext(r.Context(), "SELECT data FROM deck_backups WHERE username=$1", user).Scan(&data)
		if errors.Is(err, sql.ErrNoRows) {
			jsonError(w, "此账号还没有云端备份", 404)
			return
		}
		if err != nil {
			jsonError(w, "读取备份失败", 503)
			return
		}
		w.Write(data)
		return
	}
	var backup struct {
		Version  int    `json:"version"`
		Selected string `json:"selectedId"`
		Decks    []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Code    string `json:"code"`
			Updated string `json:"updatedAt"`
		} `json:"decks"`
	}
	if decodeRequestLimit(w, r, &backup, 512<<10) != nil || backup.Version != 1 || len(backup.Decks) == 0 || len(backup.Decks) > 500 {
		jsonError(w, "请提供 1–500 套卡组，备份上限为 512 KiB", 400)
		return
	}
	for _, deck := range backup.Decks {
		if deck.ID == "" || deck.Name == "" || deck.Code == "" {
			jsonError(w, "卡组信息不完整", 400)
			return
		}
	}
	data, err := json.Marshal(backup)
	if err == nil {
		_, err = c.db.ExecContext(r.Context(), `INSERT INTO deck_backups(username,data) VALUES ($1,$2)
		ON CONFLICT(username) DO UPDATE SET data=excluded.data,updated=now()`, user, data)
	}
	if err != nil {
		jsonError(w, "保存备份失败", 503)
		return
	}
	w.Write([]byte("{}"))
}
