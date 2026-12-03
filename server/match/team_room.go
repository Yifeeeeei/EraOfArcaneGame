package match

import (
	"eraofarcane/game"
	"fmt"
	"time"
)

const teamReconnectGrace = 90 * time.Second

func (r *Room) SetReady(slot int, playerID string, ready bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Mode != game.ModeTeams || r.IsStarted || r.isStarting {
		return fmt.Errorf("当前不能变更准备状态")
	}
	if slot < 0 || slot >= r.Capacity() || r.Players[slot] == nil ||
		r.Players[slot].ID != playerID || !r.Players[slot].IsConnected {
		return fmt.Errorf("当前连接没有有效席位")
	}
	r.Players[slot].Ready = ready
	return nil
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

func (r *Room) BroadcastLobby() {
	if r.Mode == game.ModeTeams {
		r.sendGameEvent(game.GameEvent{Type: "room_update", Player: -1, Data: r.RoomInfo()}, -1)
	}
}

// Called while the room lock owns the disconnect and the timer token.
func (r *Room) scheduleTeamDisconnect(seat int, connection *RoomPlayer) {
	if old := r.reconnectTimers[seat]; old != nil {
		old.Stop()
	}
	r.reconnectTimers[seat] = time.AfterFunc(teamReconnectGrace, func() {
		r.mu.Lock()
		if r.Players[seat] != connection || connection.IsConnected || r.isFinished {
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
	if r.isFinished || revision < r.defenseRevision {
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
