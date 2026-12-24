package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"eraofarcane/adventure"
	"eraofarcane/adventure/content"
	"eraofarcane/match"
)

// A journal lock serializes a player's browser tabs with the authoritative
// match callback. Unrelated saves can run concurrently. No game mutex is taken
// while holding a journal lock.
type adventureJournal struct {
	rooms   *match.RoomManager
	dir     string
	locks   [64]sync.Mutex
	pending sync.Map // final results waiting for a failed disk write to be retried
}

type adventureRequest struct {
	Code string `json:"code"`
	adventure.Action
}

func registerAdventure(mux *http.ServeMux, rooms *match.RoomManager, dir string) {
	if dir == "" {
		dir = "saves/adventure"
	}
	j := &adventureJournal{rooms: rooms, dir: dir}
	mux.HandleFunc("GET /api/adventure/book", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		volume := content.Volume(r.URL.Query().Get("journey"))
		if volume == nil {
			jsonError(w, "找不到旅程", http.StatusNotFound)
			return
		}
		w.Write(volume.Public())
	})
	mux.Handle("POST /api/adventure", j)
}

type saveKey [32]byte

func (j *adventureJournal) path(key saveKey) string {
	return filepath.Join(j.dir, hex.EncodeToString(key[:])+".json")
}

func (j *adventureJournal) lock(key saveKey) func() {
	mu := &j.locks[int(key[0])%len(j.locks)]
	mu.Lock()
	return mu.Unlock
}

func (j *adventureJournal) write(key saveKey, s *adventure.Save) error {
	if err := os.MkdirAll(j.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(j.dir, ".river-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = json.NewEncoder(f).Encode(s); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, j.path(key))
}

func (j *adventureJournal) read(key saveKey) (*adventure.Save, error) {
	data, err := os.ReadFile(j.path(key))
	if err != nil {
		return nil, err
	}
	var s adventure.Save
	if err = json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.Run.Journey == "" {
		s.Run.Journey = "river"
	}
	if content.Volume(s.Run.Journey) == nil {
		return nil, errors.New("unknown adventure volume")
	}
	s.Run.ExpandLegacyPacks()
	return &s, nil
}

type battleResult struct {
	owner  string
	result adventure.Result
}

func (j *adventureJournal) settle(key saveKey, s *adventure.Save, p battleResult) error {
	if s.Run.Stage != "battle" || s.Owner != p.owner || s.Run.Node != p.result.Node {
		return nil
	}
	s.Finish(p.result)
	s.Run.Revision++
	return j.write(key, s)
}

func (j *adventureJournal) finish(key saveKey, owner string, res adventure.Result) {
	defer j.lock(key)()
	p := battleResult{owner, res}
	s, err := j.read(key)
	if err == nil {
		err = j.settle(key, s, p)
	}
	if err != nil {
		j.pending.Store(key, p)
		log.Printf("[Adventure] pending result: %v", err)
	}
}

// This write is the command acceptance point. A failed write never advances
// the engine. Battle actions are independent of the map's optimistic revision.
func (j *adventureJournal) record(key saveKey, owner string, step adventure.BattleStep) error {
	defer j.lock(key)()
	s, err := j.read(key)
	if err != nil {
		return err
	}
	if s.Run.Stage != "battle" || s.Owner != owner || s.Battle == nil {
		return errors.New("stale adventure seat")
	}
	s.Battle.Steps = append(s.Battle.Steps, step)
	return j.write(key, s)
}

func (j *adventureJournal) live(s *adventure.Save) bool {
	room := j.rooms.GetRoom(s.Room)
	return room != nil && room.AdventureOwner(s.Owner)
}

func (j *adventureJournal) recover(key saveKey, s *adventure.Save) error {
	if p, ok := j.pending.Load(key); ok {
		if err := j.settle(key, s, p.(battleResult)); err != nil {
			return err
		}
		j.pending.Delete(key)
	}
	// Only pre-checkpoint journals lack the battle itself. Never turn a lost
	// room into a free trip to camp or let loading a map allocate a new room.
	if s.Run.Stage == "battle" && s.Battle == nil && !j.live(s) {
		return j.settle(key, s, battleResult{s.Owner, adventure.Result{Node: s.Run.Node, Result: "loss"}})
	}
	return nil
}

func (j *adventureJournal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var req adventureRequest
	if err := decodeRequestLimit(w, r, &req, 8192); err != nil {
		jsonError(w, "无法读取冒险指令", 400)
		return
	}
	volume := content.Volume(req.Journey)
	if volume == nil {
		jsonError(w, "找不到旅程", http.StatusBadRequest)
		return
	}
	create := req.Code == "" && req.Action.Action == "start" && req.Revision == 0
	if create {
		var raw [24]byte
		rand.Read(raw[:])
		req.Code = hex.EncodeToString(raw[:])
	}
	if _, err := hex.DecodeString(req.Code); len(req.Code) != 48 || err != nil {
		jsonError(w, "请输入有效的旅程恢复码", 400)
		return
	}
	key := sha256.Sum256([]byte(identity(r) + req.Code))
	defer j.lock(key)()
	s := new(adventure.Save)
	var err error
	if !create {
		s, err = j.read(key)
		if errors.Is(err, os.ErrNotExist) {
			jsonError(w, "未找到旅程，请确认恢复码和游戏服务器", 404)
			return
		}
		if err == nil && s.Run.Journey != volume.Journey.ID {
			jsonError(w, "这份存档属于《"+content.Volume(s.Run.Journey).Journey.Title+"》，请打开对应旅程。", http.StatusBadRequest)
			return
		}
		if err == nil {
			err = j.recover(key, s)
		}
		if err != nil {
			journalError(w, err)
			return
		}
	}
	action := req.Action.Action
	if action != "load" && req.Revision != s.Run.Revision {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{"error": "旅程已更新，请按当前地图继续", "state": s.Run})
		return
	}
	resume := action == "enter" && s.Run.Stage == "battle" && s.Run.Node == req.Node
	if action != "load" && (!resume || !j.live(s)) {
		oldRoom, oldOwner := s.Room, s.Owner
		if !resume {
			if err = s.Apply(req.Action); err != nil {
				jsonError(w, err.Error(), 400)
				return
			}
			s.Run.Revision++
		}
		if action == "enter" {
			room, result, createErr := j.rooms.CreateAdventureRoom(s, match.AdventureHooks{
				Record:   func(owner string, step adventure.BattleStep) error { return j.record(key, owner, step) },
				Complete: func(owner string, result adventure.Result) { j.finish(key, owner, result) },
			})
			if createErr != nil {
				if errors.Is(createErr, match.ErrAdventureReplay) {
					log.Printf("[Adventure] replay failed: %v", createErr)
					jsonError(w, match.ErrAdventureReplay.Error(), http.StatusServiceUnavailable)
				} else if resume {
					journalError(w, createErr)
				} else {
					roomCreationError(w, createErr)
				}
				return
			}
			if room != nil {
				room.BindOwner(identity(r))
			}
			if result != nil {
				s.Finish(*result)
				s.Run.Revision++
			}
		}
		if err = j.write(key, s); err != nil {
			if action == "enter" {
				j.rooms.CloseAdventure(s.Room, s.Owner)
			}
			journalError(w, err)
			return
		}
		if oldRoom != "" {
			j.rooms.CloseAdventure(oldRoom, oldOwner)
		}
	}
	reply := map[string]any{"state": s.Run}
	if create {
		reply["code"] = req.Code
	}
	if action == "enter" && s.Run.Stage == "battle" {
		reply["battle"] = map[string]string{"room": s.Room, "player_id": s.Owner}
	}
	if err = json.NewEncoder(w).Encode(reply); err != nil {
		log.Printf("[Adventure] response: %v", err)
	}
}

func journalError(w http.ResponseWriter, err error) {
	log.Printf("[Adventure] journal unavailable: %v", err)
	jsonError(w, "旅程记录暂时不可用，请稍后重试", http.StatusServiceUnavailable)
}
