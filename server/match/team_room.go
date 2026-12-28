package match

import (
	"eraofarcane/game"
	"fmt"
	"time"
)

func (r *Room) setReady(player *RoomPlayer, ready bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.requiresReadyLocked() || r.IsStarted || r.isStarting {
		return fmt.Errorf("当前不能变更准备状态")
	}
	for _, existing := range r.Players[:r.Capacity()] {
		if existing == player && player.IsConnected && !player.IsBot {
			if player.Ready != ready {
				r.refreshDeadlineLocked()
			}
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
			r.refreshDeadlineLocked()
			return nil
		}
	}
	return fmt.Errorf("当前连接没有有效席位")
}

func (r *Room) addLobbyBot(player *RoomPlayer, slot int, profile string) error {
	ai, _, err := newBotPlayer(profile)
	if err != nil {
		return err
	}
	return r.setLobbyBot(player, slot, ai)
}

func (r *Room) setLobbyBot(player *RoomPlayer, slot int, replacement *RoomPlayer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || !r.requiresReadyLocked() || r.IsStarted || r.isStarting {
		return fmt.Errorf("只能在多人对局开始前调整 AI 席位")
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
		} else if err := ValidateDeckVersion(replacement.Deck, r.Options.Version); err != nil {
			return fmt.Errorf("该 AI 的卡组不适用。%w", err)
		}
		r.Players[slot] = replacement
		if r.Mode == game.ModeDuel {
			// A player waiting for a human may already be ready. Let them
			// review or remove the invited opponent before starting.
			player.Ready = false
		}
		r.refreshDeadlineLocked()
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
		if r.Mode != game.ModeTeams && r.Options.DisconnectSeconds == 0 {
			r.mu.Unlock()
			return
		}
		var connected [4]bool
		for i, player := range r.Players {
			connected[i] = player != nil && player.IsConnected
		}
		ends := r.reconnectEnds
		r.mu.Unlock()
		event := game.GameEvent{Type: "seat_presence", Player: -1, Data: map[string]any{"connected": connected}}
		if ends != [4]int64{} {
			event.Data["disconnect_deadlines_ms"] = ends
			event.Data["server_ms"] = time.Now().UnixMilli()
		}
		if connected != r.lastPresence || ends != r.lastEnds {
			r.lastPresence, r.lastEnds = connected, ends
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
