package match

import (
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"eraofarcane/model"
)

// Duel saves are private server data. They never contain reconnect credentials
// and must not be sent through the diagnostic log or player replay endpoints.
type DuelSaveInfo struct {
	ID      string
	RoomID  string
	Names   [2]string
	First   int
	SavedAt time.Time
	Round   int
	Second  bool
}

type DuelSetup struct {
	Version int
	GameID  string // original engine identity, including for a resumed branch
	Names   [2]string
	First   int
	Decks   [2]model.Deck
	Options RoomOptions
	Seed    int64
	// The empty array must be omitted to preserve existing JSON checkpoint hashes.
	AgentProfiles [2]string `json:",omitzero"`
}

type duelStep struct {
	Seat     int
	Action   json.RawMessage
	Rejected bool `json:",omitempty"`
}

type duelPoint struct {
	Round  int
	Second bool
	End    int // command count immediately after this turn opened
	Check  string
}

type duelSave struct {
	ID      string
	SavedAt time.Time
	Setup   DuelSetup
	Steps   []duelStep
	Points  []duelPoint
}

const (
	duelVersion   = 1
	duelExtension = ".duel.gz"
	maxDuelSize   = 16 << 20
)

var duelID = regexp.MustCompile(`^[0-9]{4}-[0-9]{8}-[0-9]{6}-[0-9a-f]{8}$`)

type duelStore struct {
	dir    string
	limit  int
	mu     sync.Mutex
	active map[string]bool
}

// ConfigureDuelSaves is opt-in for embedded servers. Production enables it
// before accepting rooms. Retention never touches diagnostic logs or live games.
func (rm *RoomManager) ConfigureDuelSaves(dir string, limit int) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if limit < 0 || len(rm.rooms) > 0 || rm.duels != nil {
		return errors.New("请在创建房间前配置一次对局存档，并设置非负的保存数量")
	}
	if limit == 0 {
		return nil
	}
	if strings.TrimSpace(dir) == "" {
		return errors.New("对局存档目录不能为空")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	private, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	private, err = filepath.Abs(private)
	if err != nil {
		return err
	}
	if web, err := filepath.EvalSymlinks("../web"); err == nil {
		root, err := filepath.Abs(web)
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(root, private); err == nil && filepath.IsLocal(rel) {
			return errors.New("对局存档必须位于网页目录之外")
		}
	}
	store := &duelStore{dir: private, limit: limit, active: map[string]bool{}}
	if err := store.prune(); err != nil {
		return err
	}
	rm.duels = store
	return nil
}

func (s *duelStore) reserve(roomID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		id := fmt.Sprintf("%s-%s-%x", roomID, time.Now().UTC().Format("20060102-150405"), randomSuffix())
		if s.active[id] {
			continue
		}
		if _, err := os.Lstat(s.path(id)); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		s.active[id] = true
		return id, nil
	}
}

func randomSuffix() [4]byte {
	var b [4]byte
	rand.Read(b[:])
	return b
}

func (s *duelStore) path(id string) string { return filepath.Join(s.dir, id+duelExtension) }

func (s *duelStore) release(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active[id] {
		return
	}
	delete(s.active, id)
	if err := s.prune(); err != nil {
		log.Printf("[DuelSave] retention: %v", err)
	}
}

func duelFileID(entry os.DirEntry) string {
	if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), duelExtension) {
		return ""
	}
	id := strings.TrimSuffix(entry.Name(), duelExtension)
	if !duelID.MatchString(id) {
		return ""
	}
	return id
}

// Called under the store lock or before publication.
func (s *duelStore) prune() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	var closed []os.FileInfo
	for _, entry := range entries {
		id := duelFileID(entry)
		if id == "" || s.active[id] {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			closed = append(closed, info)
		}
	}
	if len(closed) <= s.limit {
		return nil
	}
	sort.Slice(closed, func(i, j int) bool {
		if closed[i].ModTime().Equal(closed[j].ModTime()) {
			return closed[i].Name() > closed[j].Name()
		}
		return closed[i].ModTime().After(closed[j].ModTime())
	})
	for _, f := range closed[s.limit:] {
		if err := os.Remove(filepath.Join(s.dir, f.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// Replace a complete compressed prefix atomically. A failed write leaves the
// previous turn playable, including if the server is stopped mid-write.
func (s *duelStore) write(save *duelSave) error {
	data, err := json.Marshal(save)
	if err != nil {
		return err
	}
	if len(data) > maxDuelSize {
		return errors.New("对局存档超出大小上限")
	}
	tmp, err := os.CreateTemp(s.dir, ".duel-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	z, _ := gzip.NewWriterLevel(tmp, gzip.BestSpeed)
	_, err = z.Write(data)
	err = errors.Join(err, z.Close(), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	return renameDuelFile(tmp.Name(), s.path(save.ID))
}

func (s *duelStore) read(id string) (*duelSave, error) {
	if !duelID.MatchString(id) {
		return nil, errors.New("无效的对局存档编号")
	}
	path := s.path(id)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("对局存档不存在或不可读")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	raw, err := io.ReadAll(io.LimitReader(z, maxDuelSize+1))
	if err != nil || len(raw) > maxDuelSize {
		return nil, errors.New("对局存档损坏或过大")
	}
	var save duelSave
	if err := json.Unmarshal(raw, &save); err != nil {
		return nil, err
	}
	if save.ID != id || save.Setup.Version != duelVersion || save.Setup.First < 0 || save.Setup.First > 1 || len(save.Points) == 0 {
		return nil, errors.New("对局存档无效或版本不兼容")
	}
	prev := 0
	for i, p := range save.Points {
		if p.End <= prev || p.End > len(save.Steps) || p.Round != 1+i/2 || p.Second != (i%2 == 1) {
			return nil, errors.New("对局存档缺失回合记录")
		}
		prev = p.End
	}
	return &save, nil
}

func ListDuelSaves(dir string) ([]DuelSaveInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	s := duelStore{dir: dir}
	var list []DuelSaveInfo
	for _, entry := range entries {
		id := duelFileID(entry)
		if id == "" {
			continue
		}
		save, err := s.read(id)
		if err != nil {
			log.Printf("[DuelSave] 跳过无法读取的存档 %s: %v", id, err)
			continue
		}
		last := save.Points[len(save.Points)-1]
		list = append(list, DuelSaveInfo{ID: id, RoomID: id[:4], Names: save.Setup.Names, First: save.Setup.First,
			SavedAt: save.SavedAt, Round: last.Round, Second: last.Second})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].SavedAt.After(list[j].SavedAt) })
	return list, nil
}
