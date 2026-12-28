package api

import (
	"context"
	"encoding/json"
	"eraofarcane/game"
	"eraofarcane/match"
	"time"
)

func (c *Cloud) Interrupt(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := c.db.ExecContext(ctx, "UPDATE matches SET status='interrupted' WHERE id=$1 AND status='active'", id)
	return err
}

func (c *Cloud) Begin(room string, mode game.MatchMode, seats []match.JournalSeat, start *match.ReplayStart) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, "INSERT INTO matches(room,mode) VALUES ($1,$2) RETURNING id", room, string(mode)).Scan(&id)
	if err != nil {
		return "", err
	}
	for _, s := range seats {
		_, err = tx.ExecContext(ctx, `INSERT INTO seats(match_id,slot,username,player_id,name,deck,bot_profile)
			VALUES ($1,$2,NULLIF($3,''),$4,$5,$6,NULLIF($7,''))`, id, s.Slot, s.User, s.PlayerID, s.Name, s.Deck, s.BotProfile)
		if err != nil {
			return "", err
		}
	}
	if start != nil {
		if err := c.saveReplay(ctx, tx, id, start); err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

func (c *Cloud) Record(id string, seq uint64, slot int, command json.RawMessage, requestID string, revision uint64, result *game.GameEvent, check *match.ReplayCheck, usage *game.MatchUsage) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var digest, rejected any
	if check != nil {
		digest, rejected = check.Digest[:], check.Rejected
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO actions(match_id,seq,slot,request_id,command,revision,replay_digest,rejected)
		VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8)`, id, seq, slot, requestID, command, revision, digest, rejected)
	if err != nil {
		return err
	}
	if result != nil {
		raw, err := json.Marshal(result.Data)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE matches SET status='finished',result=$2,stat_payload=$3,stat_ended=now() WHERE id=$1", id, raw, c.statPayload(usage))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Keep archive writes out of the authoritative journal transaction. A burst of
// large 2v2 results should not occupy all connections needed by live rooms.
var archiveWrites = make(chan struct{}, 2)

func (c *Cloud) SaveViews(id string, views []match.ViewReplay) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	select {
	case archiveWrites <- struct{}{}:
		defer func() { <-archiveWrites }()
	case <-ctx.Done():
		return ctx.Err()
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	art := replayArtVersion()
	for _, view := range views {
		_, err = tx.ExecContext(ctx, `INSERT INTO match_replays(match_id,slot,format_version,server_version,card_version,art_version,turns,steps,partial,tape)
    VALUES($1,$2,1,$3,$4,$5,$6,$7,$8,$9)`, id, view.Slot, c.buildID, replayCardVersion(), art, view.Turns, view.Steps, view.Partial, view.Gzip)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
