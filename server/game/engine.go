package game

import (
	"fmt"
	"log"
	"math/rand"
	"sync"
)

// Engine manages a single game instance
type Engine struct {
	usage            *MatchUsage
	manualOrder      [2]bool
	triggerBatch     *triggerBatch
	triggerSequence  uint64
	tutorial         *tutorialSession
	adventure        *adventureBattle
	effectSource     *fieldLifetime
	revision         uint64
	decisionSequence uint64
	State            *GameState
	mu               sync.Mutex
	callback         EventCallback
	log              []GameEvent

	resolutionDepth      int
	resolvingDeaths      bool
	deathQueue           []pendingDeath
	deathTriggers        []pendingDeathTrigger
	randomSeed           int64
	rng                  *rand.Rand
	objectSequence       uint64
	actionSequence       uint64
	teamDrawVotes        map[int]bool
	teamSurrenderVotes   map[int]bool
	mulliganBaseRevision uint64
	lastMulliganRevision uint64
	lastTeamMain         teamMainRevision
	frameSequence        uint64
	activeFrame          *resolutionFrame
	traceSequence        uint64
	resolutionTrace      [resolutionTraceCapacity]ResolutionTraceEntry
}

// NewEngine creates a new game engine
func NewEngine(gameID string, callback EventCallback) *Engine {
	return NewEngineWithSeed(gameID, callback, newRandomSeed())
}

// emit sends an event to clients and records it
func (e *Engine) emit(event GameEvent) {
	if e.usage != nil {
		e.countEvent(event)
	}
	e.traceResolution("event", event.Type, e.activeFrame)
	e.log = append(e.log, event)
	if e.callback != nil {
		e.callback(event, event.Player)
	}
}

// HandleAction preserves the existing rules API. Network callers also need the
// exact attempt revision, captured while holding the engine lock.
func (e *Engine) HandleAction(playerID int, action ActionMessage) error {
	_, _, err := e.HandleActionWithRevision(playerID, action)
	return err
}

// HandleActionWithRevision conservatively versions every attempt entering rule
// execution, including errors: handlers and deferred resolution may have mutated
// state. Preflight failures never enter resolution and do not advance revision.
// It returns only after all resolution defers and the engine unlock have run.
func (e *Engine) HandleActionWithRevision(playerID int, action ActionMessage) (revision uint64, executed bool, actionErr error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer func() { revision = e.revision }()
	if e.State == nil || !e.liveSeat(playerID) {
		return 0, false, fmt.Errorf("invalid player or game not started")
	}
	// This changes a preference for the authenticated seat, never the board.
	// Preserve any draft or simultaneous choice already shown to either player.
	if action.Action == "set_trigger_order" {
		manual, ok := action.Data["manual"].(bool)
		if !ok || e.isTeamGame() || e.tutorial != nil {
			return 0, false, fmt.Errorf("当前对局无法更改触发顺序设置")
		}
		e.manualOrder[playerID] = manual
		return 0, false, nil
	}
	if action.ExpectedRevision != nil && *action.ExpectedRevision != e.revision &&
		!e.canRebaseIndependentAction(playerID, action, *action.ExpectedRevision) {
		return 0, false, fmt.Errorf("战场已更新，请重新选择 (stale revision)")
	}
	if err := e.validateTutorialAction(playerID, &action); err != nil {
		return 0, false, err
	}
	switch action.Action {
	case "mulligan", "summon", "consume", "cast_spell", "react_spell", "defend", "no_defend", "attack", "equip", "learn_skill", "use_item", "place_terrain", "use_ability", "resolve_action", "end_turn", "surrender":
	case "offer_draw", "respond_draw_offer", "surrender_team", "resume_turn", "delegate_defense":
		if e.adventure != nil {
			return 0, false, fmt.Errorf("冒险对局中无法执行此操作")
		}
	case "adventure_power":
		if !e.canAdventurePower(playerID) {
			return 0, false, fmt.Errorf("当前不能使用旅程能力")
		}
	case "adventure_aid":
		if _, ok := action.Data["enabled"].(bool); !ok || !e.canAdventureAid(playerID) {
			return 0, false, fmt.Errorf("仅能在归剑预告期间的己方出牌阶段调整援护")
		}
	case "tutorial_continue":
		if e.tutorial == nil {
			return 0, false, fmt.Errorf("not a tutorial game")
		}
	default:
		return 0, false, fmt.Errorf("unknown action: %s", action.Action)
	}
	executed = true
	startPhase, startTurn := e.State.Phase, e.State.CurrentTurn
	consume := e.beforeTeamConsume(playerID, action)
	defer func() {
		if e.adventure == nil && e.tutorial == nil && actionErr == nil && startPhase == PhaseMulligan && action.Action == "mulligan" {
			// Only consecutive, independent opening choices may share a snapshot.
			// Any intervening change (including a test-room hand edit) breaks the run.
			if e.lastMulliganRevision != e.revision {
				e.mulliganBaseRevision = e.revision
			}
			e.lastMulliganRevision = e.revision + 1
		}
		e.revision++
		if e.isTeamGame() && actionErr == nil && startPhase == PhaseMain && e.State.Phase == PhaseMain &&
			startTurn == e.State.CurrentTurn && e.isOwnTurn(playerID) {
			e.recordTeamMain(playerID, action.Action, consume)
		}
	}()
	// Runs after resolution/choice defers, while the engine still owns its lock.
	defer func() {
		if actionErr == nil {
			e.completeTutorialStep(playerID, action)
		}
	}()
	e.actionSequence++
	e.traceResolution("action_start", action.Action, nil)
	defer func() {
		kind := "action_complete"
		if actionErr != nil {
			kind = "action_rejected"
		}
		e.traceResolution(kind, action.Action, nil)
	}()

	log.Printf("[Game %s] Player %d action: %s", e.State.GameID, playerID, action.Action)

	e.beginResolution()
	if e.isTeamGame() {
		defer e.advanceIfTeamReady()
	}
	defer e.refreshCurrentPendingAction()
	defer e.enforceAllSlotCapacities()
	defer e.endResolution()

	actionErr = func() error {
		switch action.Action {
		case "adventure_power":
			e.useAdventurePower()
			return nil
		case "adventure_aid":
			e.adventure.aidEnabled = action.Data["enabled"].(bool)
			return nil
		case "tutorial_continue":
			return nil // The tutorial guard validated this reading acknowledgement.
		case "mulligan":
			return e.handleMulligan(playerID, action)
		case "summon":
			return e.handleSummon(playerID, action)
		case "consume":
			return e.handleConsume(playerID, action)
		case "cast_spell":
			return e.handleCastSpell(playerID, action)
		case "react_spell":
			return e.handleReactSpell(playerID, action)
		case "defend":
			return e.handleDefend(playerID, action)
		case "no_defend":
			return e.handleNoDefend(playerID, action)
		case "delegate_defense":
			return e.handleDelegateDefense(playerID, action)
		case "attack":
			return e.handleAttack(playerID, action)
		case "equip":
			return e.handleEquip(playerID, action)
		case "learn_skill":
			return e.handleLearnSkill(playerID, action)
		case "use_item":
			return e.handleUseItem(playerID, action)
		case "place_terrain":
			return e.handlePlaceTerrain(playerID, action)
		case "use_ability":
			return e.handleUseAbility(playerID, action)
		case "resolve_action":
			return e.handleResolveAction(playerID, action)
		case "end_turn":
			return e.handleEndTurn(playerID, action)
		case "resume_turn":
			return e.handleResumeTurn(playerID)
		case "surrender":
			return e.handleSurrender(playerID)
		case "surrender_team":
			return e.voteTeamSurrender(playerID)
		case "offer_draw":
			return e.handleOfferDraw(playerID)
		case "respond_draw_offer":
			return e.handleRespondDrawOffer(playerID, action)
		default:
			return fmt.Errorf("unknown action: %s", action.Action)
		}
	}()
	return

}
