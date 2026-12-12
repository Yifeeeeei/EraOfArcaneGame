package match

import (
	"eraofarcane/game"
	"fmt"
	"time"
)

const teamReconnectGrace = 90 * time.Second

func (r *Room) setReady(player *RoomPlayer, ready bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.requiresReadyLocked() || r.IsStarted || r.isStarting {
		return fmt.Errorf("当前不能变更准备状态")
	}
	for _, existing := range r.Players[:r.Capacity()] {
		if existing == player && player.IsConnected && !player.IsBot {
			player.Ready = ready
			return nil
		}
	}
	return fmt.Errorf("当前连接没有有效席位")
}

func (r *Room) moveTeamSeat(player *RoomPlayer, destination int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Mode != game.ModeTeams || r.IsStarted || r.isStarting {
		return fmt.Errorf("当前不能换座")
	}
	if destination < 0 || destination >= r.Capacity() || r.Players[destination] != nil {
		return fmt.Errorf("请选择一个空席")
	}
	for i, existing := range r.Players {
		if existing == player && player.IsConnected {
			player.Ready = false
			r.Players[i], r.Players[destination] = nil, player
			return nil
		}
	}
	return fmt.Errorf("当前连接没有有效席位")
}

func (r *Room) addTeamBot(player *RoomPlayer, slot int, profile string) error {
	ai, _, err := newBotPlayer(profile)
	if err != nil {
		return err
	}
	return r.setTeamBot(player, slot, ai)
}

func (r *Room) setTeamBot(player *RoomPlayer, slot int, replacement *RoomPlayer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Mode != game.ModeTeams || r.IsStarted || r.isStarting {
		return fmt.Errorf("只能在 2v2 对局开始前调整 AI 席位")
	}
	if slot < 0 || slot >= r.Capacity() {
		return fmt.Errorf("无效席位")
	}
	for actor, existing := range r.Players {
		if existing != player || !player.IsConnected || player.IsBot {
			continue
		}
		current := r.Players[slot]
		event := "room_bot_added"
		if replacement == nil {
			if current == nil || !current.IsBot {
				return fmt.Errorf("只能移除 AI 玩家")
			}
			event = "room_bot_removed"
		} else if current != nil {
			return fmt.Errorf("请在空席添加 AI")
		}
		r.Players[slot] = replacement
		ai := replacement
		if ai == nil {
			ai = current
		}
		r.LogPlayerEvent(event, actor, player.ID, map[string]any{"seat": slot, "profile": ai.botProfile})
		return nil
	}
	return fmt.Errorf("当前连接没有有效席位")
}

func (r *Room) BroadcastLobby() {
	r.SyncLobby(nil)
}

// SyncLobby serializes roster changes with the initial presence sent to a
// joining socket. A replacement keeps its slot online even if the old socket
// finishes disconnecting later. Spectator churn needs no table-wide refresh.
func (r *Room) SyncLobby(joining func(game.GameEvent)) {
	r.lobbyMu.Lock()
	defer r.lobbyMu.Unlock()
	r.mu.Lock()
	if r.closed || r.isFinished {
		r.mu.Unlock()
		return
	}
	if r.IsStarted {
		if r.Mode != game.ModeTeams {
			r.mu.Unlock()
			return
		}
		var connected [4]bool
		for i, player := range r.Players {
			connected[i] = player != nil && player.IsConnected
		}
		r.mu.Unlock()
		event := game.GameEvent{Type: "seat_presence", Player: -1, Data: map[string]any{"connected": connected}}
		if connected != r.lastPresence {
			r.lastPresence = connected
			r.sendGameEvent(event, -1)
		} else if joining != nil {
			joining(event)
		}
		return
	}
	r.mu.Unlock()
	info := r.RoomInfo()
	if info["is_started"] == false && info["requires_ready"] == true {
		r.sendGameEvent(game.GameEvent{Type: "room_update", Player: -1, Data: info}, -1)
	}
}

// Called while the room lock owns the disconnect and the timer token.
func (r *Room) scheduleTeamDisconnect(seat int, connection *RoomPlayer) {
	if old := r.reconnectTimers[seat]; old != nil {
		old.Stop()
	}
	r.reconnectTimers[seat] = time.AfterFunc(teamReconnectGrace, func() {
		r.seatMu.Lock()
		defer r.seatMu.Unlock()
		r.mu.Lock()
		if r.Players[seat] != connection || connection.IsConnected || r.isFinished || r.closed {
			r.mu.Unlock()
			return
		}
		r.reconnectTimers[seat] = nil
		engine := r.Engine
		r.mu.Unlock()
		if engine != nil {
			_ = engine.HandleAction(seat, game.ActionMessage{Action: "surrender"})
			r.BroadcastState()
			r.BroadcastLobby()
		}
	})
}

func (r *Room) syncTeamDefenseTimer(engine *game.Engine) {
	if r.Mode != game.ModeTeams {
		return
	}
	revision, id, responder, duration := engine.DefenseWindowDeadline()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.isFinished || revision < r.defenseRevision {
		return
	}
	r.defenseRevision = revision
	if id == r.defenseWindowID {
		return
	}
	if r.defenseTimer != nil {
		r.defenseTimer.Stop()
		r.defenseTimer = nil
	}
	r.defenseWindowID = id
	if id == 0 {
		return
	}
	r.defenseTimer = time.AfterFunc(duration, func() {
		if engine.HandleAction(responder, game.ActionMessage{
			Action: "no_defend", Data: map[string]any{"window_id": int(id)},
		}) == nil {
			r.BroadcastState()
		}
	})
}

func (r *Room) stopTeamTimers() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.defenseTimer != nil {
		r.defenseTimer.Stop()
		r.defenseTimer = nil
	}
	for seat, timer := range r.reconnectTimers {
		if timer != nil {
			timer.Stop()
			r.reconnectTimers[seat] = nil
		}
	}
}
