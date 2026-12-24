package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"eraofarcane/match"
)

// Match the exact rules and compiled card data, including untagged builds.
func executableDigest() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (c *Cloud) saveReplay(ctx context.Context, tx *sql.Tx, id string, start *match.ReplayStart) error {
	setup, err := json.Marshal(start.Setup)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO duel_replays(match_id,build_id,setup,source_id,source_seq)
		VALUES ($1,$2,$3,NULLIF($4,'')::uuid,NULLIF($5,0))`, id, c.buildID, setup, start.SourceID, start.SourceSeq)
	if err != nil || start.SourceSeq == 0 {
		return err
	}
	// Keep the new match self-contained, including the prefix needed for a
	// later fork. The original match and its results are never updated.
	res, err := tx.ExecContext(ctx, `INSERT INTO actions(match_id,seq,slot,request_id,command,revision,replay_digest,rejected)
		SELECT $1,seq,slot,request_id,command,revision,replay_digest,rejected FROM actions WHERE match_id=$2 AND seq<=$3`,
		id, start.SourceID, start.SourceSeq)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || uint64(n) != start.SourceSeq {
		return errors.New("复制操作记录失败")
	}
	return nil
}

func (c *Cloud) LoadDuel(id string, seq uint64) (*match.DuelHistory, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	h := &match.DuelHistory{}
	var build string
	var setup []byte
	err := c.db.QueryRowContext(ctx, `SELECT m.room,d.build_id,d.setup FROM matches m
		JOIN duel_replays d ON m.id=d.match_id WHERE m.id=$1 AND m.mode='1v1'`, id).Scan(&h.Room, &build, &setup)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("对局不存在或没有可重放的 1v1 存档")
	}
	if err != nil {
		return nil, err
	}
	if build != c.buildID {
		return nil, errors.New("原局与当前服务端版本不同")
	}
	if err := json.Unmarshal(setup, &h.Setup); err != nil {
		return nil, err
	}
	rows, err := c.db.QueryContext(ctx, `SELECT slot,username,player_id,name,deck FROM seats WHERE match_id=$1 ORDER BY slot`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for i := 0; rows.Next(); i++ {
		if i >= len(h.Seats) {
			return nil, errors.New("席位数量异常")
		}
		s := &h.Seats[i]
		if err := rows.Scan(&s.Slot, &s.User, &s.PlayerID, &s.Name, &s.Deck); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = c.db.QueryContext(ctx, `SELECT seq,slot,command,revision,replay_digest,rejected FROM actions
		WHERE match_id=$1 AND seq<=$2 ORDER BY seq`, id, seq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	size := 0
	for rows.Next() {
		var step match.ReplayStep
		var n uint64
		var digest []byte
		if err := rows.Scan(&n, &step.Slot, &step.Command, &step.Revision, &digest, &step.Check.Rejected); err != nil {
			return nil, err
		}
		if n != uint64(len(h.Steps)+1) || len(digest) != len(step.Check.Digest) {
			return nil, errors.New("操作流水不连续或缺少校验值")
		}
		size += len(step.Command) + 64
		if size > 16<<20 {
			return nil, errors.New("操作记录过大")
		}
		copy(step.Check.Digest[:], digest)
		h.Steps = append(h.Steps, step)
	}
	return h, rows.Err()
}
