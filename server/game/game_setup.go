package game

import (
	"eraofarcane/model"
	"fmt"
)

// BotEnhancement is assigned by the server from the chosen practice profile.
// A deck alone never enables a benefit.
type BotEnhancement string

const (
	BotCorrosion BotEnhancement = "corrosion"
	BotRedMoon   BotEnhancement = "red_moon"
)

type MatchSeat struct {
	Name                string
	Deck                *model.Deck
	IsBot               bool
	DreamWaterChallenge bool
	Enhancement         BotEnhancement
}

// SetupTeamGame uses seats 0–1 against seats 2–3. A negative first team is
// randomized; diagnostics can supply a team explicitly.
func (e *Engine) SetupTeamGame(seats [4]MatchSeat, firstTeam int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if firstTeam < 0 {
		firstTeam = e.randomIntn(2)
	}
	if firstTeam > 1 {
		return fmt.Errorf("invalid first team")
	}
	return e.setupMatch(ModeTeams, seats[:], firstTeam*2, false)
}

// SetupGame initializes both players and starts the game
func (e *Engine) SetupGame(p1Name string, p1Deck *model.Deck, p2Name string, p2Deck *model.Deck) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.setupGameWithFirstPlayer(p1Name, p1Deck, p2Name, p2Deck, e.randomIntn(2))
}

// SetupGameWithFirstPlayer initializes both players with an explicit first player.
func (e *Engine) SetupGameWithFirstPlayer(p1Name string, p1Deck *model.Deck, p2Name string, p2Deck *model.Deck, firstPlayer int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.setupGameWithFirstPlayer(p1Name, p1Deck, p2Name, p2Deck, firstPlayer)
}

// SetupDuelGame initializes a duel with server-assigned seat options.
func (e *Engine) SetupDuelGame(seats [2]MatchSeat, firstPlayer int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.setupDuelGame(seats, firstPlayer, false)
}

func (e *Engine) setupGameWithFirstPlayer(p1Name string, p1Deck *model.Deck, p2Name string, p2Deck *model.Deck, firstPlayer int) error {
	return e.setupGameWithOrder(p1Name, p1Deck, p2Name, p2Deck, firstPlayer, false)
}

func (e *Engine) setupGameWithOrder(p1Name string, p1Deck *model.Deck, p2Name string, p2Deck *model.Deck, firstPlayer int, fixedOrder bool) error {
	return e.setupDuelGame([2]MatchSeat{{Name: p1Name, Deck: p1Deck}, {Name: p2Name, Deck: p2Deck}}, firstPlayer, fixedOrder)
}

func (e *Engine) setupDuelGame(seats [2]MatchSeat, firstPlayer int, fixedOrder bool) error {
	if firstPlayer < 0 || firstPlayer > 1 {
		firstPlayer = 0
	}
	return e.setupMatch(ModeDuel, seats[:], firstPlayer, fixedOrder)
}

func (e *Engine) setupMatch(mode MatchMode, seats []MatchSeat, firstPlayer int, fixedOrder bool) error {
	defer func() { e.revision++ }()
	e.State.Mode = mode
	e.State.Players = make([]*PlayerState, len(seats))
	e.State.MulliganDone = make([]bool, len(seats))
	e.State.FirstPlayer = firstPlayer

	for i, seat := range seats {
		player := NewPlayerState(i, seat.Name, seat.Deck)
		player.IsBot = seat.IsBot
		if seat.IsBot && e.adventure == nil {
			player.dreamWaterChallenge = seat.DreamWaterChallenge
			player.botEnhancement = seat.Enhancement
		}
		e.State.Players[i] = player
		e.initPlayerCards(player, 0)
	}
	if fixedOrder {
		// Only authored scenarios use declared draw order; normal setup is shuffled.
		for _, ps := range e.State.Players {
			arrangeScenarioDeck(ps)
		}
	}
	e.registerOriginals()
	e.triggerInitialHeroEnterEffects()
	e.triggerGameStartEffects()
	e.emit(GameEvent{
		Type:   "game_setup",
		Player: -1,
		Data: map[string]any{
			"first_player": e.State.FirstPlayer,
			"timing":       "before_initial_draw",
		},
	})

	// Draw initial hands (4 cards each; Raven starts with one extra card)
	for i, ps := range e.State.Players {
		ps.redrawsRemaining = 1
		if b, ok := cardBehavior(ps.Hero).(OpeningHandBehavior); ok && b.HasActiveOpeningHand(ps.Hero) {
			ps.redrawsRemaining += b.OpeningRedrawBonus(ps.Hero)
		}
		drawn := e.drawCards(i, e.initialHandSizeForPlayer(ps))
		e.emit(GameEvent{
			Type:   "initial_draw",
			Player: i,
			Data: map[string]any{
				"cards": cardsToInfo(drawn),
				"count": len(drawn),
			},
		})
	}

	// Enter mulligan phase
	e.State.Phase = PhaseMulligan
	e.emit(GameEvent{
		Type:   "phase_change",
		Player: -1,
		Data:   map[string]any{"phase": "mulligan"},
	})

	return nil
}

func (e *Engine) triggerGameStartEffects() {
	for playerID := range e.State.Players {
		data := map[string]any{"initial_setup": true}
		for _, card := range e.getAllFieldCards(e.State.Players[playerID]) {
			e.triggerEffects(TriggerOnGameStart, card, nil, data)
		}
	}
}

func (e *Engine) triggerInitialHeroEnterEffects() {
	for playerID := range e.State.Players {
		hero := e.State.Players[playerID].Hero
		if hero == nil {
			continue
		}
		data := map[string]any{"initial_setup": true, "entered_player": playerID}
		e.triggerEffects(TriggerOnEnter, hero, nil, data)
		e.notifyCardEntered(playerID, hero, data)
		e.triggerAllFields(TriggerOnUnitEnter, playerID, hero, data)
	}
}

func (e *Engine) initialHandSizeForPlayer(ps *PlayerState) int {
	if ps == nil {
		return 4
	}
	size := 4
	if ps.PlayerID == 0 && e.adventure != nil {
		for _, id := range []string{"rations", "m_ink"} {
			if e.adventure.has(id) {
				size += 2
				e.useRelic(id, "起始手牌增加 2 张")
			}
		}
		if e.useRelic("c_flag", "获得 2 军令") {
			e.adventure.command += 2
		}
	}
	if b, ok := cardBehavior(ps.Hero).(OpeningHandBehavior); ok && b.HasActiveOpeningHand(ps.Hero) {
		size += b.OpeningHandBonus(ps.Hero)
	}
	return size
}
