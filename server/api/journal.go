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

func (c *Cloud) Begin(room string, mode game.MatchMode, seats []match.JournalSeat) (string, error) {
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
		_, err = tx.ExecContext(ctx, "INSERT INTO seats VALUES ($1,$2,NULLIF($3,''),$4,$5,$6)", id, s.Slot, s.User, s.PlayerID, s.Name, s.Deck)
		if err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

func (c *Cloud) Record(id string, seq uint64, slot int, action game.ActionMessage, revision uint64, result *game.GameEvent) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	raw, err := json.Marshal(action)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO actions VALUES ($1,$2,$3,NULLIF($4,''),$5,$6)", id, seq, slot, action.RequestID, raw, revision)
	if err != nil {
		return err
	}
	if result != nil {
		raw, err = json.Marshal(result.Data)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE matches SET status='finished',result=$2 WHERE id=$1", id, raw)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
