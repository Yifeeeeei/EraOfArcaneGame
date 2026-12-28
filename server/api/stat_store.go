package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"eraofarcane/game"
	"eraofarcane/model"
)

const statSchema = `
ALTER TABLE matches ADD COLUMN IF NOT EXISTS stat_payload bytea;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS stat_done boolean NOT NULL DEFAULT false;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS stat_ended timestamptz;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS stat_retry_at timestamptz;
ALTER TABLE matches ADD COLUMN IF NOT EXISTS stat_failures integer NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS stat_work ON matches(stat_ended NULLS LAST,started) WHERE status='finished' AND NOT stat_done;
CREATE TABLE IF NOT EXISTS stat_versions(
 id serial PRIMARY KEY, balance text NOT NULL, build text NOT NULL, cards text NOT NULL,
 UNIQUE(balance,build,cards));
CREATE TABLE IF NOT EXISTS match_stat_seats(
 match_id uuid REFERENCES matches ON DELETE CASCADE, slot smallint, team smallint NOT NULL,
 hero_id int NOT NULL, is_bot boolean NOT NULL, has_bot boolean NOT NULL, bot_profile text NOT NULL,
 mode text NOT NULL, result smallint NOT NULL, first_player boolean, turns int,
 end_reason text NOT NULL, version_id int REFERENCES stat_versions, played_at timestamptz NOT NULL,
 ended_at timestamptz NOT NULL, deck_hash bytea NOT NULL, detailed boolean NOT NULL,
 PRIMARY KEY(match_id,slot));
DO $migration$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid='match_stat_seats'::regclass AND attname='bot_source' AND NOT attisdropped) THEN
  ALTER TABLE match_stat_seats ADD COLUMN bot_source text NOT NULL DEFAULT 'human';
  UPDATE match_stat_seats SET bot_source='builtin' WHERE is_bot;
 END IF;
END $migration$;
ALTER TABLE match_stat_seats ADD COLUMN IF NOT EXISTS plugin_id text, ADD COLUMN IF NOT EXISTS plugin_version text;
CREATE INDEX IF NOT EXISTS stat_filter ON match_stat_seats(mode,has_bot,ended_at);
CREATE TABLE IF NOT EXISTS match_stat_cards(
 match_id uuid,slot smallint,card_id int,deck_count smallint NOT NULL,
 hand_count int,play_count int,learn_count int,cast_count int,activate_count int,
 generated_count int,first_play_turn int,
 PRIMARY KEY(match_id,slot,card_id),
 FOREIGN KEY(match_id,slot) REFERENCES match_stat_seats ON DELETE CASCADE);
CREATE INDEX IF NOT EXISTS stat_card ON match_stat_cards(card_id,match_id,slot);
`

type statEnvelope struct {
	Balance, Build, Cards string
	Usage                 *game.MatchUsage
}

func (c *Cloud) statPayload(u *game.MatchUsage) []byte {
	if u == nil {
		return []byte{}
	}
	balance := strings.TrimSpace(os.Getenv("ARCANE_BALANCE_VERSION"))
	if balance == "" {
		balance = "1.0"
	}
	b, _ := json.Marshal(statEnvelope{balance, c.buildID, replayCardVersion(), u})
	return b
}

// A finished row is the durable work item. Only the compact input is written at
// settlement. Derived rows and the completion flag commit together, off the room lock.
func (c *Cloud) RunStats(ctx context.Context) {
	for ctx.Err() == nil {
		sub, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := c.indexMatch(sub)
		cancel()
		delay := 50 * time.Millisecond
		if err != nil {
			delay = 3 * time.Second
			if !errors.Is(err, sql.ErrNoRows) && ctx.Err() == nil {
				log.Print("statistics deferred: ", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (c *Cloud) indexMatch(ctx context.Context) (retErr error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	var id, reason, winnerText string
	// Roll back partial seat/card rows first. A failed match retains its payload;
	// defer only that match, even if the processing deadline has elapsed.
	defer func() {
		tx.Rollback()
		if retErr == nil || id == "" || errors.Is(retErr, sql.ErrNoRows) {
			return
		}
		retry, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_, scheduleErr := c.db.ExecContext(retry, `UPDATE matches SET stat_retry_at=now()+make_interval(secs=>least(3600,5*(1<<least(stat_failures,10)))),stat_failures=stat_failures+1 WHERE id=$1 AND NOT stat_done`, id)
		if scheduleErr != nil {
			retErr = errors.Join(retErr, scheduleErr)
		}
	}()
	var mode game.MatchMode

	var played, ended time.Time
	var raw []byte
	var legacy, fork bool
	err = tx.QueryRowContext(ctx, `SELECT id,mode,started,coalesce(stat_ended,started),coalesce(result->>'reason',''),
 coalesce(result->>'winner',''),stat_payload,stat_ended IS NULL,
 EXISTS(SELECT 1 FROM duel_replays d WHERE d.match_id=m.id AND d.source_id IS NOT NULL)
 FROM matches m WHERE status='finished' AND NOT stat_done AND (stat_retry_at IS NULL OR stat_retry_at<=now()) ORDER BY stat_ended NULLS LAST,started LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &mode, &played, &ended, &reason, &winnerText, &raw, &legacy, &fork)
	if err != nil {
		return err
	}
	finish := func() error {
		if _, err := tx.ExecContext(ctx, "UPDATE matches SET stat_done=true,stat_payload=NULL,stat_retry_at=NULL,stat_failures=0 WHERE id=$1", id); err != nil {
			return err
		}
		return tx.Commit()
	}
	if fork || (!legacy && len(raw) == 0) {
		return finish()
	}
	winner, e := strconv.Atoi(winnerText)
	if e != nil || winner < -2 || winner > 1 || winner == -1 {
		return fmt.Errorf("invalid finished result for %s", id)
	}
	if mode != game.ModeDuel && mode != game.ModeTeams {
		return finish()
	}
	env := statEnvelope{Balance: "legacy"}
	if !legacy {
		if json.Unmarshal(raw, &env) != nil || env.Usage == nil || len(env.Usage.Seats) != mode.Seats() {
			return fmt.Errorf("invalid statistics payload for %s", id)
		}
	}
	if env.Usage != nil && env.Usage.AutomaticReason != "" {
		reason = env.Usage.AutomaticReason
	}
	rows, err := tx.QueryContext(ctx, `SELECT slot,deck,player_id LIKE 'bot\_%',player_id='lesson_opponent' FROM seats WHERE match_id=$1 ORDER BY slot`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type seat struct {
		deck  *model.Deck
		usage game.SeatUsage
	}
	var seats []seat
	hasBot := false
	for rows.Next() {
		var slot int
		var code string
		var bot, lesson bool
		if err = rows.Scan(&slot, &code, &bot, &lesson); err != nil {
			return err
		}
		d, e := model.ParseDeckCode(code)
		if lesson {
			rows.Close()
			return finish()
		}
		if e != nil || slot != len(seats) || slot >= mode.Seats() {
			return fmt.Errorf("invalid seat for %s", id)
		}
		if _, e := strconv.Atoi(d.HeroID); e != nil {
			return fmt.Errorf("invalid hero for %s", id)
		}
		u := game.SeatUsage{Bot: bot}
		if !legacy {
			u = env.Usage.Seats[slot]
		}
		hasBot = hasBot || u.Bot
		seats = append(seats, seat{d, u})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(seats) != mode.Seats() {
		return fmt.Errorf("missing seats for %s", id)
	}
	var version int
	err = tx.QueryRowContext(ctx, `WITH added AS (INSERT INTO stat_versions(balance,build,cards) VALUES($1,$2,$3)
 ON CONFLICT DO NOTHING RETURNING id)
 SELECT id FROM added UNION ALL SELECT id FROM stat_versions WHERE balance=$1 AND build=$2 AND cards=$3 LIMIT 1`, env.Balance, env.Build, env.Cards).Scan(&version)
	if err != nil {
		return err
	}
	for i, s := range seats {
		d, u := s.deck, s.usage
		team, result := mode.Team(i), 0
		if winner >= 0 {
			result = -1
			if winner == team {
				result = 1
			}
		}
		var first, turns any
		if !legacy {
			first = mode.Team(env.Usage.First) == team
			turns = env.Usage.Turns
		}
		counts := map[string]int{d.HeroID: 1}
		for _, zone := range [][]string{d.MainDeck, d.SkillPool} {
			slices.Sort(zone)
			for _, n := range zone {
				counts[n]++
			}
		}
		d.ExtraDeck = nil // Extra zone entries do not count as constructed cards.
		hash := sha256.Sum256([]byte(d.ToDeckCode()))
		hero, _ := strconv.Atoi(d.HeroID)
		source := "human"
		if u.External {
			source = "external"
		} else if u.PluginID != "" {
			source = "plugin"
		} else if u.Bot {
			source = "builtin"
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO match_stat_seats(match_id,slot,team,hero_id,is_bot,has_bot,bot_profile,mode,result,first_player,turns,end_reason,version_id,played_at,ended_at,deck_hash,detailed,bot_source,plugin_id,plugin_version)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,NULLIF($19,''),NULLIF($20,''))`, id, i, team, hero, u.Bot, hasBot, u.Profile, mode, result, first, turns, reason, version, played, ended, hash[:], !legacy, source, u.PluginID, u.PluginVersion)
		if err != nil {
			return err
		}
		for n := range u.Cards {
			if _, ok := counts[n]; !ok {
				counts[n] = 0
			}
		}
		var batch [][]int
		for n, count := range counts {
			num, e := strconv.Atoi(n)
			if e != nil || num <= 0 || num > 9999999 {
				continue
			}
			var v game.CardUsage
			if x := u.Cards[n]; x != nil {
				v = *x
			}
			if n == d.HeroID {
				v.Play = 1
				v.First = 1
			}
			batch = append(batch, []int{num, count, v.Hand, v.Play, v.Learn, v.Cast, v.Activate, v.Generated, v.First})
		}
		data, _ := json.Marshal(batch)
		_, err = tx.ExecContext(ctx, `INSERT INTO match_stat_cards
 SELECT $1,$2,(x->>0)::int,(x->>1)::smallint,
 CASE WHEN $4 THEN (x->>2)::int END,CASE WHEN $4 THEN (x->>3)::int END,
 CASE WHEN $4 THEN (x->>4)::int END,CASE WHEN $4 THEN (x->>5)::int END,
 CASE WHEN $4 THEN (x->>6)::int END,CASE WHEN $4 THEN (x->>7)::int END,
 CASE WHEN $4 THEN nullif((x->>8)::int,0) END FROM jsonb_array_elements($3::jsonb) x`, id, i, string(data), !legacy)
		if err != nil {
			return err
		}
	}
	return finish()
}
