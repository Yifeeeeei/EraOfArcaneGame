package match

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDuelAdminMailbox(t *testing.T) {
	dir := t.TempDir()
	box := adminFolder(dir)
	if err := os.MkdirAll(box, 0700); err != nil {
		t.Fatal(err)
	}
	// This request was left on disk before boot. It must not start a new room.
	old := rand.Text()
	if err := writeAdminFile(filepath.Join(box, "session"), old); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(box, old+"-"+rand.Text()+".req")
	if err := writeAdminFile(stale, duelCommand{Archive: "old", Round: 1, Deadline: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var n atomic.Int32
	done := make(chan error, 1)
	go func() {
		done <- serveDuelAdmin(ctx, dir, func(id string, round int, second bool) (DuelReturn, error) {
			n.Add(1)
			if id == "invalid" {
				return DuelReturn{}, errors.New("no checkpoint")
			}
			if id != "good" || round != 3 || !second {
				return DuelReturn{}, errors.New("wrong request")
			}
			return DuelReturn{RoomID: "1234", Names: [2]string{"a", "b"}, Tokens: [2]string{"seat-a", "seat-b"}}, nil
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	var current string
	limit := time.Now().Add(3 * time.Second)
	for {
		if err := readAdminFile(filepath.Join(box, "session"), &current); err == nil && current != old {
			break
		}
		if time.Now().After(limit) {
			t.Fatal("admin service failed to start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	expired := filepath.Join(box, current+"-"+rand.Text()+".req")
	if err := writeAdminFile(expired, duelCommand{Archive: "expired", Round: 1, Deadline: time.Now().Add(-time.Second)}); err != nil {
		t.Fatal(err)
	}
	// The reply for an error must never contain another request's credentials.
	for _, value := range []string{"good", "invalid"} {
		t.Run(value, func(t *testing.T) {
			// Deliberately start more than one request to the same mailbox.
			runCtx, stop := context.WithTimeout(ctx, 3*time.Second)
			defer stop()
			type output struct {
				result DuelReturn
				err    error
			}
			ch := make(chan output, 1)
			go func() {
				v, err := RequestDuelRestore(runCtx, dir, value, 3, true)
				ch <- output{v, err}
			}()
			other, err := RequestDuelRestore(runCtx, dir, "invalid", 3, true)
			pending := <-ch
			if err == nil || err.Error() != "no checkpoint" || other != (DuelReturn{}) {
				t.Fatalf("incorrect failure %v", err)
			}
			if value == "good" {
				if pending.err != nil || pending.result.RoomID != "1234" || pending.result.Tokens != [2]string{"seat-a", "seat-b"} {
					t.Fatalf("incorrect recovery %v", pending.err)
				}
			} else if pending.err == nil || pending.err.Error() != "no checkpoint" || pending.result != (DuelReturn{}) {
				t.Fatal("reply mix-up")
			}
		})
	}
	if n.Load() != 4 {
		t.Fatalf("unexpected restores including stale, expired or duplicate requests: %d", n.Load())
	}
	entries, err := os.ReadDir(box)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".reply") {
			t.Fatal("credentials remain after CLI consumed them")
		}
	}
}

func TestDuelAdminCanceledDuringRestore(t *testing.T) {
	base := filepath.Join(t.TempDir(), "admin")
	if err := writeAdminFile(base+".req", duelCommand{Archive: "game", Round: 1, Deadline: time.Now().Add(3 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	called := false
	processDuelCommand(base, func(string, int, bool) (DuelReturn, error) {
		called = true
		// The CLI withdraws its pending request as a replay is finishing.
		if err := os.Remove(base + ".busy"); err != nil {
			t.Fatal(err)
		}
		return DuelReturn{Tokens: [2]string{"a", "b"}}, nil
	})
	if _, err := os.Stat(base + ".reply"); !called || !errors.Is(err, os.ErrNotExist) {
		t.Fatal("late reply retained credentials")
	}
}

func TestDuelAdminMissingAndTimedOut(t *testing.T) {
	dir := t.TempDir()
	box := adminFolder(dir)
	if _, err := RequestDuelRestore(context.Background(), dir, "x", 1, false); err == nil {
		t.Fatal("missing service must not queue work")
	}
	if err := os.MkdirAll(box, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeAdminFile(filepath.Join(box, "session"), rand.Text()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := RequestDuelRestore(ctx, dir, "x", 1, false); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout, got %v", err)
	}
	if entries, err := os.ReadDir(box); err != nil || len(entries) != 1 || entries[0].Name() != "session" {
		t.Fatal("timed-out request was not withdrawn")
	}
}
