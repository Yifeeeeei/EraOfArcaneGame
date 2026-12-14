package match

import (
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"time"
)

// Room represents a game room
type Room struct {
	ID              string                    `json:"id"`
	Players         [4]*RoomPlayer            `json:"players"`
	Mode            game.MatchMode            `json:"mode"`
	Spectators      map[string]*RoomSpectator `json:"-"`
	Engine          *game.Engine              `json:"-"`
	IsStarted       bool                      `json:"is_started"`
	TestMode        bool                      `json:"test_mode"`
	Logger          *RoomLogger               `json:"-"`
	manager         *RoomManager
	isStarting      bool
	isFinished      bool
	closed          bool
	idleTimer       *time.Timer
	botCancel       func()
	botDone         chan struct{}
	botError        string
	tutorial        *tutorialSeat
	adventure       *adventureSeat
	defenseTimer    *time.Timer
	defenseWindowID uint64
	defenseRevision uint64
	reconnectTimers [4]*time.Timer
	lobbyMu         sync.Mutex
	lastPresence    [4]bool // guarded by lobbyMu
	// Seat replacement and disconnect forfeits must not interleave with an
	// action accepted from the prior connection. Engine callbacks take mu,
	// so mu itself cannot be held across an engine call.
	seatMu sync.Mutex
	mu     sync.Mutex
}

// PlayerSeat identifies a particular connection to a player slot.
type PlayerSeat struct {
	Slot         int
	Reconnected  bool
	Done         <-chan ConnectionEnd
	Disconnect   func()
	IsCurrent    func() bool
	HandleAction func(game.ActionMessage) (uint64, bool, error)
	SetReady     func(bool) error
	Move         func(int) error
	AddBot       func(int, string) error
	RemoveBot    func(int) error
}

// RoomPlayer represents a player in a room
type RoomPlayer struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	Deck        *model.Deck                `json:"deck"`
	Ready       bool                       `json:"ready"`
	SendFn      func(event game.GameEvent) `json:"-"`
	IsConnected bool                       `json:"is_connected"`
	IsBot       bool                       `json:"is_bot"`
	botProfile  string
	done        chan ConnectionEnd
}

// RoomSpectator represents a read-only observer connection in a room.
type RoomSpectator struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	SendFn      func(event game.GameEvent) `json:"-"`
	IsConnected bool                       `json:"is_connected"`
	done        chan ConnectionEnd
}

type SpectatorSeat struct {
	Done       <-chan ConnectionEnd
	Disconnect func()
}

// RoomManager manages all game rooms
type RoomManager struct {
	rooms map[string]*Room
	mu    sync.RWMutex
}

// NewRoomManager creates a new room manager
func NewRoomManager() *RoomManager {
	return &RoomManager{
		rooms: make(map[string]*Room),
	}
}

var ErrRoomCapacity = errors.New("暂无可用房间号，请稍后重试")
var ErrSeatExpired = errors.New("原席位已过期，请返回大厅重新加入。")

// CreateRoom returns nil when all four-digit room numbers are in use.
func (rm *RoomManager) CreateRoom() *Room {
	return rm.createRoom(false)
}

// CreateTestRoom creates a room whose game state may be edited through debug APIs.
func (rm *RoomManager) CreateTestRoom() *Room {
	return rm.createRoom(true)
}

func (rm *RoomManager) createRoom(testMode bool) *Room {
	return rm.createConfiguredRoom(game.ModeDuel, testMode, nil, nil)
}

func (rm *RoomManager) CreateTeamRoom(testMode bool) *Room {
	return rm.createConfiguredRoom(game.ModeTeams, testMode, nil, nil)
}

func (r *Room) Capacity() int { return r.Mode.Seats() }

func (rm *RoomManager) createConfiguredRoom(mode game.MatchMode, testMode bool, tutorial *tutorialSeat, opponent *RoomPlayer) *Room {
	return rm.reserveRoom(mode, testMode, tutorial, opponent, nil)
}

func (rm *RoomManager) reserveRoom(mode game.MatchMode, testMode bool, tutorial *tutorialSeat, opponent *RoomPlayer, campaign *adventureSeat) *Room {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	const roomNumbers = 10000
	if len(rm.rooms) >= roomNumbers {
		return nil
	}
	start := rand.Intn(roomNumbers)
	id := fmt.Sprintf("%04d", start)
	for i := 1; rm.rooms[id] != nil; i++ {
		id = fmt.Sprintf("%04d", (start+i)%roomNumbers)
	}

	room := &Room{
		ID:         id,
		Mode:       mode,
		TestMode:   testMode,
		Spectators: make(map[string]*RoomSpectator),
		manager:    rm,
		tutorial:   tutorial,
		adventure:  campaign,
	}
	// Reserve AI seats before any caller can discover the room.
	room.Players[1] = opponent
	logger, err := newRoomLogger(id, testMode)
	if err != nil {
		log.Printf("[RoomLog %s] disabled: %v", id, err)
	} else {
		room.Logger = logger
		room.LogRoomEvent("room_created", map[string]any{"test_mode": testMode})
	}
	rm.rooms[id] = room
	room.mu.Lock()
	room.updateIdleTimerLocked()
	room.mu.Unlock()
	return room
}

// JoinSpectator adds or reconnects a read-only observer without occupying a
// player slot or requiring a deck.
func (r *Room) JoinSpectator(spectatorID, name string, sendFn func(game.GameEvent)) error {
	_, err := r.ConnectSpectator(spectatorID, name, sendFn)
	return err
}

// ConnectSpectator gives a socket its own disconnect handle. A late close
// from a previous socket must never unregister a replacement.
func (r *Room) ConnectSpectator(spectatorID, name string, sendFn func(game.GameEvent)) (SpectatorSeat, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.finishedAndEmptyLocked() {
		return SpectatorSeat{}, fmt.Errorf("room has closed")
	}
	if r.tutorial != nil {
		return SpectatorSeat{}, fmt.Errorf("教学房间不开放观战")
	}
	if r.adventure != nil {
		return SpectatorSeat{}, fmt.Errorf("冒险房间不开放观战")
	}

	if r.Spectators == nil {
		r.Spectators = make(map[string]*RoomSpectator)
	}
	event := "spectator_joined"
	if prior := r.Spectators[spectatorID]; prior != nil {
		replaceConnection(&prior.done)
		event = "spectator_reconnected"
	}
	connection := &RoomSpectator{
		ID:          spectatorID,
		Name:        name,
		SendFn:      sendFn,
		IsConnected: true,
		done:        make(chan ConnectionEnd, 1),
	}
	r.Spectators[spectatorID] = connection
	r.updateIdleTimerLocked()
	r.LogPlayerEvent(event, -1, spectatorID, map[string]any{"name": name})
	return SpectatorSeat{
		Done:       connection.done,
		Disconnect: func() { r.disconnectSpectator(spectatorID, connection) },
	}, nil
}

// GetRoom returns a room by ID
func (rm *RoomManager) GetRoom(id string) *Room {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	return rm.rooms[id]
}

// RemoveRoom removes a room
func (rm *RoomManager) RemoveRoom(id string) {
	if room := rm.GetRoom(id); room != nil {
		rm.removeRoom(room)
	}
}

func (rm *RoomManager) removeRoom(room *Room) {
	rm.mu.Lock()
	if rm.rooms[room.ID] != room {
		rm.mu.Unlock()
		return
	}
	room.mu.Lock()
	room.closed = true
	room.updateIdleTimerLocked()
	for _, player := range room.Players {
		if player != nil {
			endConnection(&player.done)
		}
	}
	// A disconnected team can lose to a timer. In that case removal runs
	// inside game_over, before the caller broadcasts the final spectator
	// snapshot. Keep existing viewers attached through the result screen.
	if !room.isFinished {
		for _, spectator := range room.Spectators {
			if spectator != nil {
				endConnection(&spectator.done)
			}
		}
	}
	room.mu.Unlock()
	delete(rm.rooms, room.ID)
	rm.mu.Unlock()

	room.stopBot()
	room.stopTeamTimers()
	// An engine game_over callback can be removing the last disconnected
	// player. Taking a state snapshot here would re-enter the engine lock.
	room.Logger.Write("room_removed", roomLogEntry{})
	if err := room.Logger.Close(); err != nil {
		log.Printf("[RoomLog %s] close failed: %v", room.ID, err)
	}
}

// ListRooms returns all rooms
func (rm *RoomManager) ListRooms() []*Room {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	rooms := make([]*Room, 0, len(rm.rooms))
	for _, r := range rm.rooms {
		rooms = append(rooms, r)
	}
	return rooms
}

// JoinRoom adds a player or updates the connection to a reserved seat.
func (r *Room) JoinRoom(playerID, name string, deck *model.Deck, sendFn func(game.GameEvent)) (PlayerSeat, error) {
	return r.JoinRoomAt(playerID, name, deck, -1, sendFn)
}

// ResumePlayer only replaces a connection to an existing human seat. Room
// numbers are reusable, so lookup and replacement must share the same lock.
func (r *Room) ResumePlayer(playerID string, sendFn func(game.GameEvent)) (PlayerSeat, error) {
	r.seatMu.Lock()
	defer r.seatMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if playerID == "" || r.closed || r.finishedAndEmptyLocked() {
		return PlayerSeat{}, ErrSeatExpired
	}
	slot := r.playerSlotLocked(playerID)
	if slot < 0 || r.Players[slot].IsBot {
		return PlayerSeat{}, ErrSeatExpired
	}
	return r.reconnectPlayerLocked(slot, sendFn), nil
}

func (r *Room) JoinRoomAt(playerID, name string, deck *model.Deck, requested int, sendFn func(game.GameEvent)) (PlayerSeat, error) {
	r.seatMu.Lock()
	defer r.seatMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.finishedAndEmptyLocked() {
		return PlayerSeat{}, fmt.Errorf("room has closed")
	}
	if r.tutorial != nil {
		if playerID != r.tutorial.owner {
			return PlayerSeat{}, fmt.Errorf("这是独立教学房间，请从大厅开始自己的教程")
		}
		deck = r.tutorial.deck
	}
	if r.adventure != nil {
		if playerID != r.adventure.owner {
			return PlayerSeat{}, fmt.Errorf("请从自己的冒险地图进入")
		}
		deck, name = r.adventure.deck, r.adventure.heroName
	}
	if requested < -1 || requested >= r.Capacity() {
		return PlayerSeat{}, fmt.Errorf("invalid room seat")
	}
	if slot := r.playerSlotLocked(playerID); slot >= 0 {
		if r.Players[slot].IsBot {
			return PlayerSeat{}, fmt.Errorf("AI seat is reserved")
		}
		return r.reconnectPlayerLocked(slot, sendFn), nil
	}

	if r.IsStarted || r.isStarting {
		return PlayerSeat{}, fmt.Errorf("game already started, cannot join as new player")
	}

	// Normal join for games not yet started
	slot := requested
	if slot >= 0 && r.Players[slot] != nil {
		return PlayerSeat{}, fmt.Errorf("这个席位已被占用")
	}
	if slot == -1 {
		for i := 0; i < r.Capacity(); i++ {
			if r.Players[i] == nil {
				slot = i
				break
			}
		}
	}
	if slot == -1 {
		return PlayerSeat{}, fmt.Errorf("room is full")
	}

	r.Players[slot] = &RoomPlayer{
		ID:          playerID,
		Name:        name,
		Deck:        deck,
		SendFn:      sendFn,
		IsConnected: true,
	}
	r.LogPlayerEvent("player_joined", slot, playerID, map[string]any{"name": name})

	return r.playerSeatLocked(slot, false), nil
}

func (r *Room) reconnectPlayerLocked(slot int, sendFn func(game.GameEvent)) PlayerSeat {
	// The prior socket can close after the new one takes the same seat.
	player := r.Players[slot]
	replaceConnection(&player.done)
	connected := *player
	connected.SendFn = sendFn
	connected.IsConnected = true
	r.Players[slot] = &connected
	if timer := r.reconnectTimers[slot]; timer != nil {
		timer.Stop()
		r.reconnectTimers[slot] = nil
	}
	r.LogPlayerEvent("player_reconnected", slot, player.ID, map[string]any{"name": player.Name})
	return r.playerSeatLocked(slot, r.IsStarted || r.isStarting)
}

func (r *Room) playerSeatLocked(slot int, reconnected bool) PlayerSeat {
	player := r.Players[slot]
	player.done = make(chan ConnectionEnd, 1)
	r.updateIdleTimerLocked()
	return PlayerSeat{
		Slot:        slot,
		Reconnected: reconnected,
		Done:        player.done,
		Disconnect:  func() { r.disconnectPlayer(player.ID, player) },
		IsCurrent: func() bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.currentSlotLocked(player) >= 0
		},
		HandleAction: func(action game.ActionMessage) (uint64, bool, error) {
			r.seatMu.Lock()
			defer r.seatMu.Unlock()
			r.mu.Lock()
			slot, engine := r.currentSlotLocked(player), r.Engine
			r.mu.Unlock()
			if slot < 0 {
				return 0, false, fmt.Errorf("此席位已在另一连接打开")
			}
			if engine == nil {
				return 0, false, fmt.Errorf("game not started")
			}
			return r.handleMatchAction(engine, slot, action)
		},
		SetReady: func(ready bool) error { return r.setReady(player, ready) },
		Move:     func(destination int) error { return r.moveTeamSeat(player, destination) },
		AddBot:   func(slot int, profile string) error { return r.addTeamBot(player, slot, profile) },
		RemoveBot: func(slot int) error {
			return r.setTeamBot(player, slot, nil)
		},
	}
}

func (r *Room) currentSlotLocked(player *RoomPlayer) int {
	if !r.closed && player.IsConnected {
		for i, p := range r.Players[:r.Capacity()] {
			if p == player {
				return i
			}
		}
	}
	return -1
}

// DisconnectPlayer marks a player as disconnected but keeps them in the room
// if the game is started (for reconnection support).
// If the game hasn't started, removes the player entirely.
func (r *Room) DisconnectPlayer(playerID string) {
	r.disconnectPlayer(playerID, nil)
}

func (r *Room) disconnectPlayer(playerID string, connection *RoomPlayer) {
	if r.IsAdventure() {
		r.seatMu.Lock()
		defer r.seatMu.Unlock()
	}
	r.mu.Lock()

	for i, player := range r.Players {
		if player != nil && player.ID == playerID && (connection == nil || connection == player) && player.IsConnected {
			endConnection(&player.done)
			if r.IsStarted || r.isStarting {
				// Game in progress: keep player data, just disconnect
				player.SendFn = nil
				player.IsConnected = false
				r.LogPlayerEvent("player_disconnected", i, playerID, nil)
				if r.Mode == game.ModeTeams && !r.isFinished && !r.closed {
					r.scheduleTeamDisconnect(i, player)
				}
			} else {
				// Game not started: remove entirely
				r.LogPlayerEvent("player_left", i, playerID, nil)
				r.Players[i] = nil
			}
			r.updateIdleTimerLocked()
			break
		}
	}
	r.mu.Unlock()
	r.removeIfFinishedAndEmpty()
}

func (r *Room) finishedAndEmptyLocked() bool {
	if !r.isFinished {
		return false
	}
	for _, player := range r.Players {
		if player != nil && !player.IsBot && player.IsConnected {
			return false
		}
	}
	return true
}

func (r *Room) removeIfFinishedAndEmpty() {
	r.mu.Lock()
	finishedAndEmpty := r.finishedAndEmptyLocked()
	r.mu.Unlock()
	if finishedAndEmpty && r.manager != nil {
		r.manager.removeRoom(r)
	}
}

// DisconnectSpectator marks a read-only observer as disconnected without
// touching player slots that may share the same browser-generated ID.
func (r *Room) DisconnectSpectator(spectatorID string) {
	r.disconnectSpectator(spectatorID, nil)
}

func (r *Room) disconnectSpectator(spectatorID string, connection *RoomSpectator) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if spectator := r.Spectators[spectatorID]; spectator != nil && (connection == nil || connection == spectator) {
		endConnection(&spectator.done)
		spectator.SendFn = nil
		spectator.IsConnected = false
		delete(r.Spectators, spectatorID)
		r.updateIdleTimerLocked()
		r.LogPlayerEvent("spectator_disconnected", -1, spectatorID, nil)
	}
}

// LeaveRoom removes a player from a room (kept for compatibility)
func (r *Room) LeaveRoom(playerID string) {
	r.DisconnectPlayer(playerID)
}

// GetPlayerSlot returns the slot index for a player
func (r *Room) GetPlayerSlot(playerID string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.playerSlotLocked(playerID)
}

func (r *Room) playerSlotLocked(playerID string) int {
	for i := 0; i < r.Capacity(); i++ {
		if r.Players[i] != nil && r.Players[i].ID == playerID {
			return i
		}
	}
	return -1
}

// IsFull returns true if both player slots are occupied
func (r *Room) IsFull() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isFullLocked()
}

func (r *Room) isFullLocked() bool {
	for _, player := range r.Players[:r.Capacity()] {
		if player == nil {
			return false
		}
	}
	return true
}

func (r *Room) readyToStartLocked() bool {
	if r.closed || !r.isFullLocked() || r.IsStarted || r.isStarting {
		return false
	}
	requireReady := r.requiresReadyLocked()
	for _, player := range r.Players[:r.Capacity()] {
		if !player.IsConnected || requireReady && !player.Ready {
			return false
		}
	}
	return true
}

func (r *Room) requiresReadyLocked() bool {
	return r.Mode == game.ModeTeams || !r.TestMode && r.tutorial == nil &&
		(r.Players[1] == nil || !r.Players[1].IsBot)
}

// ShouldStart reports whether every required seat is connected and ready.
// The check is atomic with respect to JoinRoom and StartGame callers.
func (r *Room) ShouldStart() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.readyToStartLocked()
}

// EngineSnapshot returns the current engine pointer under the room lock. The
// engine owns its mutable state and its exported state accessors take the
// engine lock separately.
func (r *Room) EngineSnapshot() *game.Engine {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Engine
}

// StartedEngine returns the engine only when the room has published a started
// game, avoiding unsynchronized reads of IsStarted and Engine in API handlers.
func (r *Room) StartedEngine() (*game.Engine, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.IsStarted || r.Engine == nil {
		return nil, false
	}
	return r.Engine, true
}

// StartGame initializes and starts the game
func (r *Room) StartGame() error {
	r.mu.Lock()

	if !r.isFullLocked() {
		r.mu.Unlock()
		return fmt.Errorf("room is not full")
	}
	if r.IsStarted || r.isStarting {
		r.mu.Unlock()
		return fmt.Errorf("game already started")
	}
	if !r.readyToStartLocked() {
		r.mu.Unlock()
		return fmt.Errorf("players have not all readied")
	}
	player0 := r.Players[0]
	var seats [4]game.MatchSeat
	for i, player := range r.Players[:r.Capacity()] {
		seats[i] = game.MatchSeat{
			Name: player.Name, Deck: player.Deck, IsBot: player.IsBot,
			DreamWaterChallenge: player.botProfile == bot.DreamWaterProfileID,
		}
	}
	tutorial := r.tutorial
	r.isStarting = true

	// Create engine with event callback
	engine := r.newRoomEngine()
	r.mu.Unlock()

	// Setup game
	firstPlayer := rand.Intn(2)
	var err error
	if tutorial != nil {
		err = engine.SetupTutorialLesson(player0.Name, tutorial.lesson)
	} else if a := r.adventure; a != nil {
		err = engine.SetupAdventureGame([2]game.MatchSeat(seats[:2]), a.first, a.config)
	} else if r.Mode == game.ModeTeams {
		err = engine.SetupTeamGame(seats, -1)
	} else {
		err = engine.SetupDuelGame([2]game.MatchSeat(seats[:2]), firstPlayer)
	}
	if err != nil {
		r.mu.Lock()
		r.isStarting = false
		r.mu.Unlock()
		return fmt.Errorf("failed to setup game: %w", err)
	}

	r.mu.Lock()
	if r.closed {
		r.isStarting = false
		r.mu.Unlock()
		return fmt.Errorf("room has closed")
	}
	r.Engine = engine
	r.IsStarted = true
	r.isStarting = false
	r.mu.Unlock()

	if r.Logger != nil {
		public := engine.GetStateForSpectator()
		r.Logger.Write("game_started", roomLogEntry{Data: public, Snapshot: public})
	}
	if r.Mode == game.ModeTeams {
		r.BroadcastLobby()
	}
	r.startBot()
	return nil
}

func (r *Room) sendGameEvent(event game.GameEvent, targetPlayer int) {
	r.mu.Lock()
	r.LogGameEvent(event, targetPlayer)
	var cancelBot func()
	gameOver := event.Type == "game_over"
	if gameOver {
		r.isFinished = true
		cancelBot = r.botCancel
		r.botCancel = nil
	}

	sendFns := make([]func(game.GameEvent), 0, r.Capacity())
	var spectatorFns []func(game.GameEvent)
	var publicEvent game.GameEvent
	if targetPlayer == -1 {
		for i := 0; i < r.Capacity(); i++ {
			if r.Players[i] != nil && r.Players[i].SendFn != nil {
				sendFns = append(sendFns, r.Players[i].SendFn)
			}
		}
		if (event.Type == "room_update" || r.IsStarted && r.Engine != nil) && len(r.Spectators) > 0 {
			var ok bool
			publicEvent, ok = spectatorGameEvent(event)
			if ok {
				spectatorFns = r.spectatorSendFnsLocked()
			}
		}
	} else if targetPlayer >= 0 && targetPlayer < r.Capacity() {
		if r.Players[targetPlayer] != nil && r.Players[targetPlayer].SendFn != nil {
			sendFns = append(sendFns, r.Players[targetPlayer].SendFn)
		}
	}
	r.mu.Unlock()

	if cancelBot != nil {
		cancelBot()
	}
	if gameOver {
		r.stopTeamTimers()
		r.removeIfFinishedAndEmpty()
	}
	for _, sendFn := range sendFns {
		sendFn(event)
	}
	for _, sendFn := range spectatorFns {
		sendFn(publicEvent)
	}
}

// A batch lives only for a single broadcast. Keep the public view separate
// from each private hand, and never cache mutable engine data across turns.
type stateBatch struct {
	room    *Room
	engine  *game.Engine
	public  map[string]any
	encoded json.RawMessage
}

func (b *stateBatch) send(slot int, send func(game.GameEvent)) {
	var view map[string]any
	if slot >= 0 {
		view = b.room.PlayerStateView(slot)
	}
	if slot < 0 || b.room.Logger != nil {
		// Another action can complete between two recipients. Refresh the
		// shared public snapshot if the next private view already advanced.
		if b.public == nil || slot >= 0 && b.public["revision"] != view["revision"] {
			b.public = b.engine.GetStateForSpectator()
			b.encoded = b.room.Logger.encodePublicState(b.public)
		}
		if slot < 0 {
			view = b.public
		}
		b.room.Logger.write("state_sync", roomLogEntry{Player: intPtr(slot)}, b.encoded)
	}
	send(game.GameEvent{Type: "state_sync", Player: slot, Data: view})
}

// SendState refreshes only one connection on join or a rejected preflight.
func (r *Room) SendState(slot int, send func(game.GameEvent)) {
	engine := r.EngineSnapshot()
	if engine == nil || send == nil || slot < -1 || slot >= r.Capacity() {
		return
	}
	batch := stateBatch{room: r, engine: engine}
	batch.send(slot, send)
}

// BroadcastState sends each connected player their own serialized view.
func (r *Room) BroadcastState() {
	r.mu.Lock()
	engine := r.Engine
	if engine == nil {
		r.mu.Unlock()
		return
	}
	type playerRecipient struct {
		player int
		sendFn func(game.GameEvent)
	}
	players := make([]playerRecipient, 0, r.Capacity())
	for i := 0; i < r.Capacity(); i++ {
		if r.Players[i] == nil || r.Players[i].SendFn == nil {
			continue
		}
		players = append(players, playerRecipient{player: i, sendFn: r.Players[i].SendFn})
	}
	spectators := r.spectatorSendFnsLocked()
	r.mu.Unlock()

	r.syncTeamDefenseTimer(engine)
	batch := stateBatch{room: r, engine: engine}
	for _, recipient := range players {
		batch.send(recipient.player, recipient.sendFn)
	}
	for _, send := range spectators {
		batch.send(-1, send)
	}
}

// BroadcastSpectatorState sends the public serialized view to connected spectators.
func (r *Room) BroadcastSpectatorState() {
	r.mu.Lock()
	engine := r.Engine
	if engine == nil {
		r.mu.Unlock()
		return
	}
	spectators := r.spectatorSendFnsLocked()
	r.mu.Unlock()

	batch := stateBatch{room: r, engine: engine}
	for _, send := range spectators {
		batch.send(-1, send)
	}
}

func (r *Room) spectatorSendFnsLocked() []func(game.GameEvent) {
	sendFns := make([]func(game.GameEvent), 0, len(r.Spectators))
	for _, spectator := range r.Spectators {
		if spectator == nil || spectator.SendFn == nil {
			continue
		}
		sendFns = append(sendFns, spectator.SendFn)
	}
	return sendFns
}

// RoomInfo returns a serializable room info
func (r *Room) RoomInfo() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()

	info := map[string]any{
		"id":             r.ID,
		"is_started":     r.IsStarted,
		"is_finished":    r.isFinished,
		"test_mode":      r.TestMode,
		"tutorial":       r.tutorial != nil,
		"adventure":      r.adventure != nil,
		"mode":           r.Mode,
		"capacity":       r.Capacity(),
		"requires_ready": r.requiresReadyLocked(),
	}

	players := make([]any, 0)
	playerCount := 0
	for i := 0; i < r.Capacity(); i++ {
		if r.Players[i] != nil {
			if r.Players[i].IsConnected {
				playerCount++
			}
			// Human IDs resume seats. Never include them in lobby broadcasts,
			// room-list responses or another player's joined message.
			id := ""
			if r.Players[i].IsBot && r.tutorial == nil && r.Mode != game.ModeTeams {
				id = r.Players[i].ID
			}
			seat := map[string]any{
				"id":           id,
				"name":         r.Players[i].Name,
				"slot":         i,
				"is_connected": r.Players[i].IsConnected,
				"is_bot":       r.Players[i].IsBot,
				"team":         r.Mode.Team(i),
				"ready":        r.Players[i].Ready,
			}
			if deck := r.Players[i].Deck; !r.IsStarted && deck != nil {
				if hero := cards.PlayableCardDB[deck.HeroID]; hero != nil {
					seat["hero"] = map[string]string{
						"number": hero.Number, "name": hero.Name, "type": hero.Type, "output_path": hero.OutputPath,
					}
				}
			}
			players = append(players, seat)
		}
	}
	info["players"] = players
	info["player_count"] = playerCount
	spectators := make([]any, 0)
	for _, spectator := range r.Spectators {
		if spectator != nil && spectator.IsConnected {
			spectators = append(spectators, map[string]any{
				"id":           "",
				"name":         spectator.Name,
				"is_connected": spectator.IsConnected,
			})
		}
	}
	info["spectators"] = spectators
	info["spectator_count"] = len(spectators)
	return info
}

func spectatorGameEvent(event game.GameEvent) (game.GameEvent, bool) {
	switch event.Type {
	case "room_update", "seat_presence", "game_setup", "game_start", "phase_change", "turn_start", "spell_cast", "spell_reaction",
		"defense_success", "defense_delegated", "player_defeated", "spell_hit", "unit_attack", "unit_moved", "unit_destroyed",
		"unit_returned", "game_over", "ability_used", "defense_attempt", "discard", "deck_reveal",
		"use_item", "place_terrain", "consume", "counter_revealed", "item_cancelled",
		"spell_hit_cancelled", "card_removed_from_game", "summon", "legendary_vfx":
		return event, true
	case "learn_skill", "equip":
		card, _ := event.Data["card"].(map[string]any)
		if len(card) == 0 || card["is_set_counter"] == true || card["hidden"] == true || card["is_hidden"] == true {
			return game.GameEvent{}, false
		}
		publicCard := map[string]any{
			"instance_id": card["instance_id"],
			"name":        card["name"],
			"category":    card["category"],
			"owner":       card["owner"],
		}
		if event.Type == "equip" {
			for _, key := range []string{"number", "type", "tag", "output_path"} {
				if value, ok := card[key]; ok {
					publicCard[key] = value
				}
			}
		}
		event.Data = map[string]any{
			"player": event.Data["player"],
			"slot":   event.Data["slot"],
			"card":   publicCard,
		}
		return event, true
	case "damage_prevented":
		target, _ := event.Data["target"].(map[string]any)
		position, _ := target["position"].(*game.Position)
		if position == nil || !position.Valid() {
			return game.GameEvent{}, false
		}
		// Only the result on the public battlefield is needed for the cue.
		event.Data = map[string]any{
			"amount": event.Data["amount"],
			"target": map[string]any{
				"instance_id": target["instance_id"],
				"name":        target["name"],
				"owner":       target["owner"],
				"position":    *position,
			},
		}
		return event, true
	default:
		return game.GameEvent{}, false
	}
}

func (r *Room) LogRoomEvent(kind string, data map[string]any) {
	r.Logger.Write(kind, roomLogEntry{
		Data:     data,
		Snapshot: r.stateSnapshot(),
	})
}

func (r *Room) LogPlayerEvent(kind string, player int, playerID string, data map[string]any) {
	r.Logger.Write(kind, roomLogEntry{
		Player:   intPtr(player),
		PlayerID: playerID,
		Data:     data,
	})
}

func (r *Room) LogClientAction(player int, playerID string, action game.ActionMessage) {
	r.Logger.Write("client_action", roomLogEntry{
		Player:   intPtr(player),
		PlayerID: playerID,
		Action:   &action,
		Snapshot: r.stateSnapshot(),
	})
}

func (r *Room) LogClientLog(player int, playerID string, data map[string]any) {
	r.Logger.Write("client_log", roomLogEntry{
		Player:   intPtr(player),
		PlayerID: playerID,
		Data:     data,
		Snapshot: r.stateSnapshot(),
	})
}

func (r *Room) LogActionError(player int, playerID string, action game.ActionMessage, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	r.Logger.Write("action_error", roomLogEntry{
		Player:   intPtr(player),
		PlayerID: playerID,
		Action:   &action,
		Error:    msg,
		Snapshot: r.stateSnapshot(),
	})
}

func (r *Room) LogMalformedClientMessage(player int, playerID string, raw string, err error) {
	data := map[string]any{"raw": raw}
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	r.Logger.Write("malformed_client_message", roomLogEntry{
		Player:   intPtr(player),
		PlayerID: playerID,
		Data:     data,
		Error:    msg,
		Snapshot: r.stateSnapshot(),
	})
}

func (r *Room) LogGameEvent(event game.GameEvent, targetPlayer int) {
	r.Logger.Write("game_event", roomLogEntry{
		Player: intPtr(event.Player),
		Target: intPtr(targetPlayer),
		Event:  &event,
	})
}

func (r *Room) stateSnapshot() map[string]any {
	if r == nil || r.Logger == nil {
		return nil
	}
	engine := r.EngineSnapshot()
	if engine == nil {
		return nil
	}
	return engine.GetStateForSpectator()
}

func cardListBrief(cards []*game.CardInstance) []map[string]any {
	items := make([]map[string]any, 0, len(cards))
	for _, card := range cards {
		items = append(items, cardBrief(card))
	}
	return items
}

func cardBrief(card *game.CardInstance) map[string]any {
	if card == nil || card.Card == nil {
		return nil
	}
	info := map[string]any{
		"instance_id":   card.InstanceID,
		"number":        card.Card.Number,
		"name":          card.Card.Name,
		"owner":         card.OwnerID,
		"life":          card.CurrentLife,
		"attack":        card.CurrentAttack,
		"horizontal":    card.IsHorizontal,
		"statuses":      card.Statuses,
		"slot":          card.SlotIndex,
		"elements_gain": card.ElementsGainBonus,
	}
	if card.Position != nil {
		info["position"] = card.Position
	}
	return info
}

func cardLife(card *game.CardInstance) int {
	if card == nil {
		return 0
	}
	return card.CurrentLife
}

func intPtr(v int) *int {
	return &v
}
