package match

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"
)

// One server owns a log directory. Opening a file, registering it as active,
// closing it and pruning old files are serialized, never ordinary writes.
type roomLogStore struct {
	mu     sync.Mutex
	dir    string
	limit  int
	active map[string]bool
}

// Embedded callers (including tests) only write to an explicitly selected
// directory. Only the server startup path opts in to deleting old logs.
func explicitRoomLogStore() *roomLogStore {
	if dir := os.Getenv("ARCANE_ROOM_LOG_DIR"); dir != "" {
		return &roomLogStore{dir: dir}
	}
	return nil
}

// ConfigureRoomLogs is called before accepting rooms. A zero limit disables
// logging and leaves existing files intact.
func (rm *RoomManager) ConfigureRoomLogs(limit int) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if limit < 0 || len(rm.rooms) != 0 {
		return errors.New("configure a nonnegative log limit before creating rooms")
	}
	if limit == 0 {
		rm.roomLogs = nil
		return nil
	}
	store := &roomLogStore{dir: currentRoomLogDir(), limit: limit, active: make(map[string]bool)}
	rm.roomLogs = store
	if err := os.MkdirAll(store.dir, 0700); err != nil {
		return err
	}
	return store.prune(os.Remove)
}

const roomLogTime = "20060102-150405"

// Match only regular files in the original or current server naming scheme.
// The new suffix prevents two games using the same number in one second from
// being appended to the same file.
var roomLogName = regexp.MustCompile(`^room-[0-9]{4}-([0-9]{8}-[0-9]{6})(-[0-9]{1,10})?\.jsonl$`)

func (s *roomLogStore) open(roomID string, testMode bool) (*RoomLogger, error) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("room-%s-%s-*.jsonl", roomID, time.Now().Format(roomLogTime))
	file, err := os.CreateTemp(s.dir, name)
	if err != nil {
		return nil, err
	}
	if s.active != nil {
		s.active[filepath.Base(file.Name())] = true
	}
	return &RoomLogger{store: s, file: file, path: file.Name(), roomID: roomID, testMode: testMode}, nil
}

func (s *roomLogStore) close(file *os.File) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := file.Close()
	delete(s.active, filepath.Base(file.Name()))
	return errors.Join(err, s.prune(os.Remove))
}

// Called at startup and on close. Keep the most recently modified closed
// files, ignoring directories, symlinks, lookalikes and live games.
func (s *roomLogStore) prune(remove func(string) error) error {
	if s.limit == 0 {
		return nil
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	if len(entries) <= s.limit {
		return nil
	}
	var closed []os.FileInfo
	var failures []error
	for _, entry := range entries {
		if s.active[entry.Name()] || !entry.Type().IsRegular() {
			continue
		}
		m := roomLogName.FindStringSubmatch(entry.Name())
		if m == nil {
			continue
		}
		if _, err := time.Parse(roomLogTime, m[1]); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if !os.IsNotExist(err) {
				failures = append(failures, err)
			}
			continue
		}
		if info.Mode().IsRegular() {
			closed = append(closed, info)
		}
	}
	if len(closed) <= s.limit {
		return errors.Join(failures...)
	}
	sort.Slice(closed, func(i, j int) bool {
		a, b := closed[i], closed[j]
		if a.ModTime().Equal(b.ModTime()) {
			return a.Name() < b.Name()
		}
		return a.ModTime().Before(b.ModTime())
	})
	// A locked old file must not block other expired files or cost a newer
	// game its place. The next close or restart retries any failures.
	for _, info := range closed[:len(closed)-s.limit] {
		if err := remove(filepath.Join(s.dir, info.Name())); err != nil && !os.IsNotExist(err) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
