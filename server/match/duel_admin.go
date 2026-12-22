package match

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// DuelReturn only crosses the private operator mailbox. It must never appear
// in a RoomInfo, diagnostic log, public API or player event.
type DuelReturn struct {
	RoomID string
	Names  [2]string
	Tokens [2]string
}

type duelCommand struct {
	Archive  string
	Round    int
	Second   bool
	Deadline time.Time
}

type duelReply struct {
	Result DuelReturn
	Error  string
}

const (
	adminPoll    = 200 * time.Millisecond
	maxAdminWait = 5 * time.Minute
)

// A fresh prefix per server launch makes queued commands inert after restart.
// A fresh suffix per request lets different organizers use the CLI concurrently.
var adminNonce = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)

func adminFolder(dir string) string { return filepath.Join(dir, ".admin") }

func writeAdminFile(path string, v any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = json.NewEncoder(tmp).Encode(v); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return renameDuelFile(tmp.Name(), path)
}

// An operator may read a save or session file while it is being replaced.
// Windows can block the rename until that reader closes the old file.
func renameDuelFile(old, next string) error {
	for attempt := 0; ; attempt++ {
		err := os.Rename(old, next)
		if err == nil || runtime.GOOS != "windows" || attempt >= 6 {
			return err
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func readAdminFile(path string, v any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	const limit = 64 << 10
	if !info.Mode().IsRegular() || info.Size() > limit {
		return errors.New("无效的本地指令文件")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// ServeDuelAdmin accepts commands only through local files in a private
// directory. No HTTP listener, WebSocket messages or player credentials are used.
func (rm *RoomManager) ServeDuelAdmin(ctx context.Context, dir string) error {
	return serveDuelAdmin(ctx, dir, rm.RestoreDuel)
}

func serveDuelAdmin(ctx context.Context, dir string, restore func(string, int, bool) (DuelReturn, error)) error {
	box := adminFolder(dir)
	if err := os.MkdirAll(box, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(box)
	if err != nil {
		return err
	}
	if !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return errors.New("比赛管理目录必须为服务器私有目录")
	}
	session := rand.Text()
	active := filepath.Join(box, "session")
	if err := writeAdminFile(active, session); err != nil {
		return err
	}
	defer func() {
		var last string
		if readAdminFile(active, &last) == nil && last == session {
			_ = os.Remove(active)
		}
	}()
	ticker := time.NewTicker(adminPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		entries, err := os.ReadDir(box)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return nil
			}
			name := entry.Name()
			suffix, ok := strings.CutPrefix(name, session+"-")
			if !ok || !entry.Type().IsRegular() || !strings.HasSuffix(suffix, ".req") || !adminNonce.MatchString(strings.TrimSuffix(suffix, ".req")) {
				continue
			}
			processDuelCommand(filepath.Join(box, strings.TrimSuffix(name, ".req")), restore)
		}
	}
}

func processDuelCommand(base string, restore func(string, int, bool) (DuelReturn, error)) {
	// Claim before replaying. A client that timed out and withdrew this
	// request first must not start a new game.
	if os.Rename(base+".req", base+".busy") != nil {
		return
	}
	defer os.Remove(base + ".busy")
	var cmd duelCommand
	err := readAdminFile(base+".busy", &cmd)
	var reply duelReply
	remaining := time.Until(cmd.Deadline)
	switch {
	case err != nil || cmd.Archive == "" || len(cmd.Archive) > 128 || cmd.Round < 1 || remaining > maxAdminWait:
		reply.Error = "恢复指令无效"
	case remaining <= 0:
		return
	default:
		result, err := restore(cmd.Archive, cmd.Round, cmd.Second)
		if !time.Now().Before(cmd.Deadline) {
			return
		}
		if err != nil {
			reply.Error = err.Error()
		} else {
			reply.Result = result
		}
	}
	path := base + ".reply"
	if err := writeAdminFile(path, reply); err != nil {
		log.Printf("[DuelAdmin] cannot deliver reply: %v", err)
		return
	}
	// A canceled CLI removes .busy before .reply. Recheck after writing so
	// even the last instant of the race cannot leave a seat token on disk.
	if _, err := os.Lstat(base + ".busy"); err != nil {
		_ = os.Remove(path)
		return
	}
	// A crashed CLI cannot run its own cleanup.
	time.AfterFunc(min(maxAdminWait, max(time.Second, time.Until(cmd.Deadline))), func() { _ = os.Remove(path) })
}

// RequestDuelRestore is called only by the local CLI. The server chooses a new
// room, seat credentials and the saved decks. No caller-supplied links or
// player IDs are interpreted by the server.
func RequestDuelRestore(ctx context.Context, dir, id string, round int, second bool) (DuelReturn, error) {
	ctx, cancel := context.WithTimeout(ctx, maxAdminWait)
	defer cancel()
	deadline, _ := ctx.Deadline()
	var zero DuelReturn
	box := adminFolder(dir)
	var session string
	if err := readAdminFile(filepath.Join(box, "session"), &session); err != nil || !adminNonce.MatchString(session) {
		return zero, errors.New("未找到比赛管理服务，请检查服务器是否开启对局存档，并核对 -dir")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	base := filepath.Join(box, session+"-"+rand.Text())
	if err := writeAdminFile(base+".req", duelCommand{id, round, second, deadline}); err != nil {
		return zero, err
	}
	defer os.Remove(base + ".reply")
	defer os.Remove(base + ".busy")
	defer os.Remove(base + ".req")
	ticker := time.NewTicker(adminPoll / 2)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return zero, fmt.Errorf("服务器未及时返回，请先核对房间与服务状态再重试 (%w)", ctx.Err())
		case <-ticker.C:
		}
		var reply duelReply
		if err := readAdminFile(base+".reply", &reply); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return zero, err
		}
		if reply.Error != "" {
			return zero, errors.New(reply.Error)
		}
		return reply.Result, nil
	}
}
