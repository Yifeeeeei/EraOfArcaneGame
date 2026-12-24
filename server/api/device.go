package api

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
)

func newToken() string {
	token := make([]byte, 32)
	rand.Read(token)
	return hex.EncodeToString(token)
}

func deviceDigest(r *http.Request) []byte {
	token := r.Header.Get("Authorization")
	if len(token) != 71 || token[:7] != "Bearer " {
		return nil
	}
	hash := sha256.Sum256([]byte(token[7:]))
	return hash[:]
}

func (c *Cloud) refreshDevice(w http.ResponseWriter, r *http.Request) {
	device := deviceDigest(r)
	if device == nil {
		jsonError(w, "设备凭证无效", 401)
		return
	}
	ctx := r.Context()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		jsonError(w, "服务暂不可用", 503)
		return
	}
	defer tx.Rollback()
	var user string
	err = tx.QueryRowContext(ctx, "UPDATE devices SET expires=now()+interval '90 days' WHERE digest=$1 AND expires>now() RETURNING username", device).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) {
		jsonError(w, "设备凭证已失效，请重新登录", 401)
		return
	}
	if err != nil {
		jsonError(w, "续期失败", 503)
		return
	}
	value := newToken()
	digest := sha256.Sum256([]byte(value))
	_, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE device=$1", device)
	if err == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO sessions(digest,username,expires,device) VALUES ($1,$2,now()+interval '24 hours',$3)", digest[:], user, device)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		jsonError(w, "续期失败", 503)
		return
	}
	c.cookie(w, value, 86400)
	json.NewEncoder(w).Encode(map[string]string{"username": user})
}

func (c *Cloud) revokeDevice(w http.ResponseWriter, r *http.Request) {
	device := deviceDigest(r)
	if device == nil {
		jsonError(w, "设备凭证无效", 401)
		return
	}
	if _, err := c.db.ExecContext(r.Context(), "DELETE FROM devices WHERE digest=$1", device); err != nil {
		jsonError(w, "撤销失败", 503)
		return
	}
	c.cookie(w, "", -1)
	w.Write([]byte("{}"))
}
