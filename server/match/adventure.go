package match

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"eraofarcane/adventure"
	"eraofarcane/adventure/content"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
)

// The match may append to the current battle or report its terminal event.
// Only the journal knows the save key, and both operations verify the owner.
type AdventureHooks struct {
	Record   func(string, adventure.BattleStep) error
	Complete func(string, adventure.Result)
}

const (
	legacyBattleLogVersion = 1 // hashed both player views, no rules version
	battleLogVersion       = 2 // change when the digest or command encoding changes
	battleRulesVersion     = 1 // bump for incompatible gameplay changes, never for copy edits
)

func supportedBattleLog(b *adventure.BattleLog) bool {
	switch b.Version {
	case legacyBattleLogVersion:
		return b.RulesVersion == 0 && battleRulesVersion == 1
	case battleLogVersion:
		return b.RulesVersion == battleRulesVersion
	default:
		return false
	}
}

var errBattleWrite = errors.New("战斗进度未能保存，操作尚未执行，请稍后重试")
var ErrAdventureReplay = errors.New("无法还原这场战斗，原记录已保留。请检查游戏版本与存档。")

type adventureSeat struct {
	owner    string
	heroName string
	deck     *model.Deck
	config   game.AdventureConfig
	first    int
	seed     int64
	hooks    AdventureHooks
	policy   *bot.Policy
	// Only accessed while holding seatMu, or by the private replay.
	retry *bot.Decision
}

// A terminal result here means the previous process persisted the final
// command but exited before committing its result to the journey.
func (rm *RoomManager) CreateAdventureRoom(save *adventure.Save, hooks AdventureHooks) (*Room, *adventure.Result, error) {
	run := save.Run
	profile, err := bot.AdventureProfile(run.Node)
	if err != nil {
		return nil, nil, err
	}
	policy, err := bot.NewAdventurePolicy(run.Node)
	if err != nil {
		return nil, nil, err
	}
	deckCode := profile.DeckCode
	if b := save.Battle; b != nil {
		if !supportedBattleLog(b) || b.GameID == "" {
			return nil, nil, ErrAdventureReplay
		}
		deckCode = b.EnemyDeck
	}
	enemy, err := model.ParseDeckCode(deckCode)
	if err != nil {
		return nil, nil, err
	}
	if err = enemy.Validate(cards.PlayableCardDB); err != nil {
		return nil, nil, err
	}
	var token [16]byte
	rand.Read(token[:])
	a := &adventureSeat{
		heroName: content.ByNode(run.Node).Journey.HeroName,
		owner:    "adv_" + hex.EncodeToString(token[:]),
		deck:     run.Deck(), first: save.First, seed: save.Seed,
		config: game.AdventureConfig{
			Node: run.Node, Relics: run.Relics, Aid: run.Lamp == "aid",
			Hard: run.Hard, Variant: run.Variant, Route: run.Route,
		},
		hooks: hooks, policy: policy,
	}
	room := rm.reserveRoom(game.ModeDuel, false, nil, &RoomPlayer{
		ID: "river_opponent", Name: profile.Name, Deck: enemy, IsConnected: true, IsBot: true, Ready: true, botProfile: profile.ID,
	}, a)
	if room == nil {
		return nil, nil, ErrRoomCapacity
	}
	if save.Battle == nil {
		save.Battle = &adventure.BattleLog{
			Version: battleLogVersion, RulesVersion: battleRulesVersion,
			GameID: room.ID, EnemyDeck: deckCode,
		}
	} else {
		result, err := room.restoreBattle(save.Battle, enemy)
		if err != nil || result != nil {
			rm.removeRoom(room)
			return nil, result, err
		}
	}
	save.Owner, save.Room = a.owner, room.ID
	return room, nil, nil
}

func (r *Room) IsAdventure() bool { return r.adventure != nil }

func (r *Room) AdventureOwner(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.closed && r.adventure != nil && r.adventure.owner == id
}

// Verify the reservation even if a four-digit room number has been reused.
func (rm *RoomManager) CloseAdventure(id, owner string) {
	if room := rm.GetRoom(id); room != nil && room.AdventureOwner(owner) {
		rm.removeRoom(room)
	}
}

func (r *Room) newRoomEngine() *game.Engine {
	if !r.IsAdventure() {
		return game.NewEngine(r.ID, r.sendGameEvent)
	}
	return r.adventureEngine(r.ID, nil)
}

type playback struct {
	active bool
	result *adventure.Result
}

func (r *Room) adventureEngine(gameID string, replay *playback) *game.Engine {
	a := r.adventure
	var engine *game.Engine
	engine = game.NewEngineWithSeed(gameID, func(ev game.GameEvent, slot int) {
		// Synchronous under the engine lock. Commit the result before notifying
		// either socket or disposing the room. Never re-enter a locking engine API.
		if ev.Type == "game_over" {
			st := engine.State
			res := adventure.Result{
				Node: a.config.Node, Turns: st.TurnNumber,
				Life: max(0, st.Players[0].Hero.CurrentLife), Aided: engine.AdventureAidIndex(),
			}
			switch st.Winner {
			case 0:
				// A bot that has exhausted legal fallbacks has conceded.
				res.Result = "win"
			case 1:
				res.Result = "loss"
			default:
				res.Result = "draw"
			}
			if replay != nil && replay.active {
				replay.result = &res
				return
			}
			a.hooks.Complete(a.owner, res)
		}
		if replay == nil || !replay.active {
			r.sendGameEvent(ev, slot)
		}
	}, a.seed)
	return engine
}

// Bind the command too: the last entry has no subsequent state check.
func battleFingerprint(engine *game.Engine, step adventure.BattleStep) (string, error) {
	state, err := engine.AdventureReplayDigest()
	if err != nil {
		return "", err
	}
	return battleHash(battleLogVersion, battleRulesVersion, step.Slot, step.Action, state)
}

func legacyBattleFingerprint(engine *game.Engine, step adventure.BattleStep) (string, error) {
	views := [2]map[string]any{engine.GetStateForPlayer(0), engine.GetStateForPlayer(1)}
	for _, view := range views {
		// Only walk newly projected player data. Pending candidates and context
		// can still be owned by the live decision, so never mutate those.
		legacyCostView(view["you"])
		legacyCostView(view["opponent"])
		if pending, ok := view["pending_action"].(map[string]any); ok {
			delete(pending, "cost_options")
		}
	}
	return battleHash(step.Slot, step.Action, views[0], views[1])
}

// Format 1 hashed the single quote, preferring the printed color even when
// another option was affordable. Its original view predates payment hints.
func legacyCostView(value any) {
	switch v := value.(type) {
	case map[string]any:
		delete(v, "strict_cost")
		delete(v, "rainbow_light_markers")
		delete(v, "attack_target_cost_options")
		if _, ok := v["needs_target"]; ok && v["number"] == "3501101" {
			v["needs_target"] = false // Original Five Rainbow Beam preview.
		}
		for key, child := range v {
			if strings.HasSuffix(key, "_cost_options") {
				if options, ok := child.([]map[string]int); ok && len(options) > 0 {
					v[strings.TrimSuffix(key, "_options")] = options[0]
				}
				delete(v, key)
				continue
			}
			legacyCostView(child)
		}
	case []any:
		for _, item := range v {
			legacyCostView(item)
		}
	case []map[string]any:
		for _, item := range v {
			legacyCostView(item)
		}
	case [3][3]any:
		for _, col := range v {
			legacyCostView(col[:])
		}
	}
}

func battleHash(parts ...any) (string, error) {
	d, err := json.Marshal(parts)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(d)
	return hex.EncodeToString(h[:]), nil
}

// Both the bot and player hold seatMu through persistence and rule execution.
// Even a rejected rule can advance a revision or resolve deferred effects.
// A preference change may mutate the engine without advancing the revision.
func (r *Room) handleMatchAction(engine *game.Engine, slot int, action game.ActionMessage) (uint64, bool, error) {
	if r.matchID != "" {
		return r.recordAction(engine, slot, action)
	}
	if r.duel != nil {
		return r.duel.handle(engine, slot, action)
	}
	if a := r.adventure; a != nil {
		action.RequestID = ""
		command, err := json.Marshal(action)
		if err != nil || len(command) > 32<<10 {
			return 0, false, errors.New("冒险操作无效或内容过长")
		}
		step := adventure.BattleStep{Slot: slot, Action: command}
		step.Check, err = battleFingerprint(engine, step)
		if err == nil {
			err = a.hooks.Record(a.owner, step)
		}
		if err != nil {
			log.Printf("[Adventure %s] save action: %v", r.ID, err)
			return 0, false, errBattleWrite
		}
	}
	return engine.HandleActionWithRevision(slot, action)
}

// The replay is private. No old animations or game_over callbacks may escape
// while the journal lock is held. The new room starts with a disconnected seat.
func (r *Room) restoreBattle(b *adventure.BattleLog, enemy *model.Deck) (*adventure.Result, error) {
	a := r.adventure
	play := &playback{active: true}
	engine := r.adventureEngine(b.GameID, play)
	seats := [2]game.MatchSeat{{Name: a.heroName, Deck: a.deck}, {Deck: enemy, IsBot: true}}
	if err := engine.SetupAdventureGame(seats, a.first, a.config); err != nil {
		return nil, err
	}
	// Verify v1 with its original algorithm. Only publish the upgraded log
	// after every step has passed, so a later mismatch keeps the original intact.
	fingerprint := battleFingerprint
	legacy := b.Version == legacyBattleLogVersion
	var upgraded []adventure.BattleStep
	if legacy {
		fingerprint = legacyBattleFingerprint
		upgraded = slices.Clone(b.Steps)
	}
	for i, step := range b.Steps {
		check, err := fingerprint(engine, step)
		if err != nil || check != step.Check || step.Slot < 0 || step.Slot > 1 || play.result != nil {
			return nil, fmt.Errorf("%w (command %d)", ErrAdventureReplay, i)
		}
		if legacy {
			upgraded[i].Check, err = battleFingerprint(engine, step)
			if err != nil {
				return nil, err
			}
		}
		var action game.ActionMessage
		if err := json.Unmarshal(step.Action, &action); err != nil {
			return nil, err
		}
		if step.Slot == 1 {
			// Restore the AI's turn counters and rejected choices, but execute
			// the recorded move even if the current policy prefers a new one.
			obs, err := engine.ObserveDecision(1)
			if err != nil {
				return nil, err
			}
			if _, _, err = a.policy.Next(obs); err != nil {
				return nil, err
			}
		}
		err = engine.HandleAction(step.Slot, action)
		if step.Slot == 1 {
			if err != nil {
				a.policy.Reject(bot.Decision{Action: action})
			} else {
				a.policy.Accept()
			}
		}
	}
	if play.result != nil {
		return play.result, nil
	}
	if legacy {
		b.Steps, b.Version, b.RulesVersion = upgraded, battleLogVersion, battleRulesVersion
	}
	play.active = false
	r.mu.Lock()
	r.Players[0] = &RoomPlayer{ID: a.owner, Name: a.heroName, Deck: a.deck}
	r.Engine = engine
	r.IsStarted = true
	r.refreshDeadlineLocked()
	r.mu.Unlock()
	r.startBot()
	return nil, nil
}
