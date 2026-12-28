package match

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"eraofarcane/plugin"
	"time"
)

// CreateSoloRoom reserves only the AI seat. The human joins through the normal
// WebSocket path, which starts the game after both seats have been filled.
func (rm *RoomManager) CreateSoloRoom() (*Room, error) {
	return rm.CreateSoloRoomWithProfile("")
}

func (rm *RoomManager) CreateSoloRoomWithProfile(id string) (*Room, error) {
	profile, err := plugin.Lookup(id)
	if err != nil {
		return nil, err
	}
	return rm.CreateSoloRoomWithOpponent(profile)
}
func (rm *RoomManager) CreateSoloRoomWithOpponent(profile plugin.Profile) (*Room, error) {
	player, err := makeBotPlayer(profile)
	if err != nil {
		return nil, err
	}
	r := rm.createConfiguredRoom(game.ModeDuel, false, nil, player)
	if r == nil {
		return nil, ErrRoomCapacity
	}
	r.LogRoomEvent("solo_room_created", map[string]any{"profile": profile.ID, "deck_revision": profile.DeckRevision})
	return r, nil
}

// Only the host can select rule enhancements, and third-party IDs are namespaced.
func botEnhancement(id string) game.BotEnhancement {
	switch id {
	case "royal-corrosion-earth-v1":
		return game.BotCorrosion
	case "royal-red-moon-v1":
		return game.BotRedMoon
	}
	return ""
}
func newBotPlayer(id string) (*RoomPlayer, error) {
	profile, err := plugin.Lookup(id)
	if err != nil {
		return nil, err
	}
	return makeBotPlayer(profile)
}
func makeBotPlayer(profile plugin.Profile) (*RoomPlayer, error) {
	deck, err := model.ParseDeckCode(profile.DeckCode)
	if err != nil {
		return nil, err
	}
	if err = deck.Validate(cards.PlayableCardDB); err != nil {
		return nil, err
	}
	var token [16]byte
	if _, err = rand.Read(token[:]); err != nil {
		return nil, err
	}
	return &RoomPlayer{
		ID: "bot_" + hex.EncodeToString(token[:]), Name: "AI · " + profile.Name, Deck: deck,
		IsConnected: true, IsBot: true, Ready: true, botProfile: profile.ID, opponent: profile,
	}, nil
}

func (r *Room) PlayerStateView(player int) map[string]any {
	if player < 0 || player >= r.Capacity() {
		return nil
	}
	r.mu.Lock()
	engine := r.Engine
	opponentBot := r.Mode != game.ModeTeams && r.Players[1-player] != nil && r.Players[1-player].IsBot
	failure := r.botError
	saved := r.savedViews[player]
	r.mu.Unlock()
	if engine == nil {
		return nil
	}
	view := engine.GetStateForPlayer(player)
	view["bot_opponent"] = opponentBot
	if saved {
		view["archived"] = true
	}
	if opponentBot && failure != "" {
		view["bot_error"] = failure
	}
	return view
}

type roomBot struct {
	slot    int
	id      string
	profile string
	policy  *bot.Policy
	remote  *plugin.Session
	ctx     context.Context
}

func (r *Room) startBot() {
	if r.IsTutorial() {
		r.startTutorial()
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.isFinished || r.botCancel != nil || r.Engine == nil {
		return
	}
	var bots []roomBot
	for slot, player := range r.Players[:r.Capacity()] {
		if player == nil || !player.IsBot {
			continue
		}
		ai := roomBot{slot: slot, id: player.ID, profile: player.botProfile}
		if r.adventure != nil {
			ai.policy = r.adventure.policy
		} else {
			ai.remote = player.opponent.Session()
		}
		bots = append(bots, ai)
	}
	if len(bots) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.botCancel = cancel
	done := make(chan struct{})
	r.botDone = done
	engine := r.Engine
	go func() {
		defer close(done)
		r.runBots(ctx, engine, bots)
	}()
}

func (r *Room) stopBot() {
	r.mu.Lock()
	cancel := r.botCancel
	r.botCancel = nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (r *Room) runBots(ctx context.Context, engine *game.Engine, bots []roomBot) {
	ticker := time.NewTicker(450 * time.Millisecond)
	defer ticker.Stop()
	// One scheduler rotates through bot seats and submits at most one action
	// per tick, keeping allied bots from competing for the same revision.
	next := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if r.Mode == game.ModeDuel {
			r.mu.Lock()
			humanPresent := r.Players[0] != nil && r.Players[0].IsConnected
			r.mu.Unlock()
			if !humanPresent {
				continue
			}
		}
		for range len(bots) {
			if ctx.Err() != nil {
				return
			}
			ai := bots[next]
			ai.ctx = ctx
			next = (next + 1) % len(bots)
			if r.playBotAction(engine, ai) {
				break
			}
		}
	}
}

func (r *Room) playBotAction(engine *game.Engine, ai roomBot) bool {
	a := r.adventure
	if a != nil {
		// The human may disconnect between the scheduler tick and this turn.
		r.seatMu.Lock()
		defer r.seatMu.Unlock()
		r.mu.Lock()
		present := !r.closed && !r.isFinished && r.Players[0] != nil && r.Players[0].IsConnected
		r.mu.Unlock()
		if !present {
			return false
		}
	}
	var connection <-chan ConnectionEnd
	if ai.remote != nil && r.Mode == game.ModeDuel {
		r.mu.Lock()
		if human := r.Players[0]; human != nil && human.IsConnected {
			connection = human.done
		}
		r.mu.Unlock()
		if connection == nil {
			return false
		}
	}
	var decision bot.Decision
	if a != nil && a.retry != nil {
		decision = *a.retry
	} else {
		observation, err := engine.ObserveDecision(ai.slot)
		if err != nil {
			r.LogRoomEvent("bot_observation_error", map[string]any{"seat": ai.slot, "error": err.Error()})
			return false
		}
		var act bool
		if ai.remote != nil {
			decision.Action, act, err = ai.remote.Decide(ai.ctx, observation)
			if err == nil && !act {
				return false
			}
			// Serialize both outcomes with human actions, reconnects and the clock.
			// Never hold seatMu across the provider request.
			r.seatMu.Lock()
			if !r.currentBotDecision(engine, ai, observation.Revision, connection) {
				r.seatMu.Unlock()
				return false
			}
			if err != nil {
				r.pluginFailureLocked(ai)
				r.seatMu.Unlock()
				return false
			}
			decision.Reason = "插件决策"
		} else {
			decision, act, err = ai.policy.Next(observation)
		}
		if err != nil {
			r.LogRoomEvent("bot_policy_error", map[string]any{"seat": ai.slot, "error": err.Error()})
			return false
		}
		if !act {
			return false
		}
	}
	if r.Mode == game.ModeDuel && decision.Action.Action == "surrender" {
		r.mu.Lock()
		r.botError = decision.Reason
		r.mu.Unlock()
	}
	r.LogRoomEvent("bot_decision", map[string]any{"seat": ai.slot, "profile": ai.profile, "reason": decision.Reason})
	r.LogClientAction(ai.slot, ai.id, decision.Action)
	_, executed, err := r.playSeatAction(engine, ai.slot, decision.Action)
	if a != nil && err == errBattleWrite {
		// A storage outage is not a rejected move. Don't exhaust the bot's
		// choices (or let it concede) while trying to persist this decision.
		if a.retry == nil {
			a.retry = &decision
			r.mu.Lock()
			r.botError = "战斗进度暂时无法保存，正在重试。"
			r.mu.Unlock()
			r.BroadcastState()
		}
		return true
	}
	if a != nil && a.retry != nil {
		a.retry = nil
		r.mu.Lock()
		r.botError = ""
		r.mu.Unlock()
	}
	if ai.remote != nil {
		ai.remote.Feedback(decision.Action, err == nil)
		if err != nil {
			r.pluginFailureLocked(ai)
		}
		r.seatMu.Unlock()
	} else if err != nil {
		ai.policy.Reject(decision)
		r.LogActionError(ai.slot, ai.id, decision.Action, err)
	} else {
		ai.policy.Accept()
	}
	if executed {
		r.BroadcastState()
	}
	return true
}

// The original connection must still own the solo seat, even after a quick reconnect.
func (r *Room) currentBotDecision(engine *game.Engine, ai roomBot, revision uint64, connection <-chan ConnectionEnd) bool {
	if ai.ctx.Err() != nil || engine.ClockState().Revision != revision {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	player := r.Players[ai.slot]
	if r.closed || r.isFinished || r.Engine != engine || player == nil || !player.IsBot || player.ID != ai.id {
		return false
	}
	human := r.Players[0]
	return r.Mode != game.ModeDuel || human != nil && human.IsConnected && human.done == connection
}

// Caller holds seatMu and has checked the observation is still current.
func (r *Room) pluginFailureLocked(ai roomBot) {
	if !ai.remote.Failed() {
		return
	}
	if ai.ctx.Err() != nil {
		return
	}
	r.LogRoomEvent("plugin_unavailable", map[string]any{"seat": ai.slot, "profile": ai.profile})
	r.manager.removeRoomWithReason(r, ConnectionPluginUnavailable)
}
