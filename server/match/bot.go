package match

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"eraofarcane/bot"
	"eraofarcane/bot/lookahead"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"time"
)

// CreateSoloRoom reserves only the AI seat. The human joins through the normal
// WebSocket path, which starts the game after both seats have been filled.
func (rm *RoomManager) CreateSoloRoom() (*Room, error) {
	return rm.CreateSoloRoomWithProfile(bot.ProfileID)
}

func (rm *RoomManager) CreateSoloRoomWithProfile(id string) (*Room, error) {
	player, profile, err := newBotPlayer(id)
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

func newBotPlayer(id string) (*RoomPlayer, bot.Profile, error) {
	profile, err := bot.LookupProfile(id)
	if err != nil {
		return nil, bot.Profile{}, err
	}
	deck, err := model.ParseDeckCode(profile.DeckCode)
	if err != nil {
		return nil, bot.Profile{}, err
	}
	if err = deck.Validate(cards.PlayableCardDB); err != nil {
		return nil, bot.Profile{}, err
	}
	var token [16]byte
	if _, err = rand.Read(token[:]); err != nil {
		return nil, bot.Profile{}, err
	}
	return &RoomPlayer{
		ID: "bot_" + hex.EncodeToString(token[:]), Name: "AI · " + profile.Name, Deck: deck,
		IsConnected: true, IsBot: true, Ready: true, botProfile: profile.ID,
	}, profile, nil
}

func (r *Room) PlayerStateView(player int) map[string]any {
	if player < 0 || player >= r.Capacity() {
		return nil
	}
	r.mu.Lock()
	engine := r.Engine
	opponentBot := r.Mode != game.ModeTeams && r.Players[1-player] != nil && r.Players[1-player].IsBot
	failure := r.botError
	r.mu.Unlock()
	if engine == nil {
		return nil
	}
	view := engine.GetStateForPlayer(player)
	view["bot_opponent"] = opponentBot
	if opponentBot && failure != "" {
		view["bot_error"] = failure
	}
	return view
}

// botPolicy decides for one seat: a fast policy, or one that looks ahead.
type botPolicy interface {
	Next(game.DecisionObservation) (bot.Decision, bool, error)
	Accept()
	Reject(bot.Decision)
}

type roomBot struct {
	slot    int
	id      string
	profile string
	policy  botPolicy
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
	ctx, cancel := context.WithCancel(context.Background())
	var bots []roomBot
	for slot, player := range r.Players[:r.Capacity()] {
		if player == nil || !player.IsBot {
			continue
		}
		var policy botPolicy
		var err error
		if r.adventure != nil {
			policy = r.adventure.policy
		} else if pilot, ok := r.lookaheadPilot(ctx, player); ok {
			// The pilot follows the events its seat may see, like any client.
			player.SendFn = pilot.Observe
			policy = pilot
		} else {
			policy, err = bot.NewForProfile(player.botProfile)
		}
		if err != nil {
			r.LogPlayerEvent("bot_policy_error", slot, player.ID, map[string]any{"error": err.Error()})
			continue
		}
		bots = append(bots, roomBot{slot, player.ID, player.botProfile, policy})
	}
	if len(bots) == 0 {
		cancel()
		return
	}
	r.botCancel = cancel
	done := make(chan struct{})
	r.botDone = done
	engine := r.Engine
	go func() {
		defer close(done)
		r.runBots(ctx, engine, bots)
	}()
}

// lookaheadPilot is for duels only; teams and other profiles use fast policies.
func (r *Room) lookaheadPilot(ctx context.Context, player *RoomPlayer) (*lookahead.Pilot, bool) {
	if r.Mode != game.ModeDuel {
		return nil, false
	}
	return lookahead.New(ctx, player.botProfile)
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
		decision, act, err = ai.policy.Next(observation)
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
	// Teams share an action clock. Serialize only the actual command with
	// human actions and timeout callbacks, not bot deliberation.
	if r.Mode == game.ModeTeams || r.matchID != "" {
		r.seatMu.Lock()
	}
	_, executed, err := r.playSeatAction(engine, ai.slot, decision.Action)
	if r.Mode == game.ModeTeams || r.matchID != "" {
		r.seatMu.Unlock()
	}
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
	if err != nil {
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
