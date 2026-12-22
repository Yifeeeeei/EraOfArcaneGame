package game

import (
	"sort"
)

// pendingDeath records a unit that should die after the current resolution scope.
type pendingDeath struct {
	unit      *CardInstance
	ownerID   int
	deathData map[string]any
}

type pendingDeathTrigger struct {
	unit      *CardInstance
	ownerID   int
	deathData map[string]any
}

const (
	DeathCauseSacrifice = "sacrifice"
	DeathCauseDevour    = "devour"
)

func (e *Engine) queueDeath(unit *CardInstance, ownerID int) {
	e.queueDeathWithData(unit, ownerID, nil)
}

func (e *Engine) queueDeathWithData(unit *CardInstance, ownerID int, deathData map[string]any) {
	if unit == nil {
		return
	}
	for i := range e.deathQueue {
		if e.deathQueue[i].unit == unit {
			if len(deathData) > 0 && len(e.deathQueue[i].deathData) == 0 {
				e.deathQueue[i].deathData = cloneExtraData(deathData)
			}
			return
		}
	}
	e.deathQueue = append(e.deathQueue, pendingDeath{unit: unit, ownerID: ownerID, deathData: cloneExtraData(deathData)})
}

func (e *Engine) removeQueuedDeath(unit *CardInstance) {
	if unit == nil || len(e.deathQueue) == 0 {
		return
	}
	kept := e.deathQueue[:0]
	for _, pending := range e.deathQueue {
		if pending.unit != unit {
			kept = append(kept, pending)
		}
	}
	e.deathQueue = kept
}

func (e *Engine) resolvePendingDeaths() {
	if e.resolvingDeaths {
		return
	}
	e.resolvingDeaths = true

	for len(e.deathQueue) > 0 {
		pending := e.deathQueue[0]
		e.deathQueue = e.deathQueue[1:]
		if pending.unit == nil || pending.unit.CurrentLife > 0 || !e.unitInOwnerGrid(pending.unit, pending.ownerID) {
			continue
		}
		e.destroyUnitWithData(pending.unit, pending.ownerID, pending.deathData)
	}

	e.resolvingDeaths = false
	// Finish removing the entire batch so two lethal heroes can still draw.
	// No deathrattle from that batch can change an already decided duel.
	if !e.isTeamGame() {
		e.checkWinCondition()
		if e.State.Phase == PhaseGameOver {
			e.deathTriggers = nil
			return
		}
	}
	e.resolveQueuedDeathTriggers()
	if e.isTeamGame() {
		e.checkWinCondition()
	}
}

func (e *Engine) queueDeathTriggers(unit *CardInstance, ownerID int) {
	e.queueDeathTriggersWithData(unit, ownerID, nil)
}

func (e *Engine) queueDeathTriggersWithData(unit *CardInstance, ownerID int, deathData map[string]any) {
	if unit == nil {
		return
	}
	e.deathTriggers = append(e.deathTriggers, pendingDeathTrigger{unit: unit, ownerID: ownerID, deathData: cloneExtraData(deathData)})
}

func (e *Engine) resolveQueuedDeathTriggers() {
	if len(e.deathTriggers) == 0 {
		return
	}
	e.beginResolution()
	defer e.endResolution()

	sort.SliceStable(e.deathTriggers, func(i, j int) bool {
		leftCurrent := e.isOwnTurn(e.deathTriggers[i].ownerID)
		rightCurrent := e.isOwnTurn(e.deathTriggers[j].ownerID)
		return leftCurrent && !rightCurrent
	})
	if e.manualTriggerOrder() {
		// Freeze the whole batch after every casualty has left play. New
		// deaths caused by these effects belong to a later batch.
		batch := e.deathTriggers
		e.deathTriggers = nil
		e.runTriggerGroup("死亡与遗言", e.deathBatchTriggers(batch))
		return
	}
	for len(e.deathTriggers) > 0 {
		pending := e.deathTriggers[0]
		e.deathTriggers = e.deathTriggers[1:]
		e.resolveDeathTriggersWithData(pending.unit, pending.ownerID, pending.deathData)
		if e.duelHasFallenHero() {
			// endResolution will settle the lethal damage from this trigger.
			e.deathTriggers = nil
			break
		}
	}
}

func (e *Engine) resolveDeathTriggers(unit *CardInstance, ownerID int) {
	e.resolveDeathTriggersWithData(unit, ownerID, nil)
}

func (e *Engine) resolveDeathTriggersWithData(unit *CardInstance, ownerID int, deathData map[string]any) {
	if unit == nil || unit.Card == nil {
		return
	}
	if e.manualTriggerOrder() {
		e.runTriggerGroup("死亡与遗言", e.deathBatchTriggers([]pendingDeathTrigger{{unit, ownerID, deathData}}))
		return
	}

	// Trigger 遗言 (on death) effects
	e.triggerEffects(TriggerOnDeath, unit, nil, deathData)
	if e.duelHasFallenHero() || (!unit.Card.IsHero() && !unit.Card.IsCompanion()) {
		return
	}

	// Notify friendly cards about the death
	for _, seat := range e.teamSeats(ownerID) {
		e.triggerFieldEffectsWithData(TriggerOnFriendlyDeath, seat, unit, deathData)
	}

	// Notify enemy cards about the death
	for _, seat := range e.enemySeats(ownerID) {
		e.triggerFieldEffectsWithData(TriggerOnEnemyDeath, seat, unit, deathData)
	}
}

// Deathrattles retain the departing object's last field state. Observers are
// collected from the surviving field, once for each relevant death.
func (e *Engine) deathBatchTriggers(batch []pendingDeathTrigger) []orderedTrigger {
	var entries []orderedTrigger
	for _, death := range batch {
		unit := death.unit
		if unit == nil || unit.Card == nil {
			continue
		}
		entries = append(entries, e.cardTriggers(TriggerOnDeath, unit, nil, death.deathData)...)
		if !unit.Card.IsHero() && !unit.Card.IsCompanion() {
			continue
		}
		observe := func(trigger EffectTrigger, seats []int, label string) {
			for _, seat := range seats {
				observers := e.fieldTriggers(trigger, seat, unit, death.deathData)
				for i := range observers {
					observers[i].label = label + "「" + unit.Card.Name + "」死亡"
				}
				entries = append(entries, observers...)
			}
		}
		observe(TriggerOnFriendlyDeath, e.teamSeats(death.ownerID), "友方")
		observe(TriggerOnEnemyDeath, e.enemySeats(death.ownerID), "敌方")
	}
	return entries
}

func (e *Engine) unitInOwnerGrid(unit *CardInstance, ownerID int) bool {
	if unit == nil || ownerID < 0 || ownerID >= len(e.State.Players) {
		return false
	}
	ps := e.State.Players[ownerID]
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			if ps.Units[col][row] == unit {
				return true
			}
		}
	}
	return false
}

// destroyUnit removes a unit from the field and sends it to graveyard
func (e *Engine) destroyUnit(unit *CardInstance, ownerID int) {
	e.destroyUnitWithData(unit, ownerID, nil)
}

func (e *Engine) destroyUnitWithCause(unit *CardInstance, ownerID int, cause string) {
	data := map[string]any{}
	if cause != "" {
		data["death_cause"] = cause
	}
	if cause == DeathCauseSacrifice || cause == DeathCauseDevour {
		// These costs are paid with the acting player's own battlefield cards.
		data["attacker"] = ownerID
	}
	e.destroyUnitWithData(unit, ownerID, data)
}

func (e *Engine) destroyUnitWithData(unit *CardInstance, ownerID int, deathData map[string]any) {
	// More than one reaction can try to destroy the same visit. Never remove
	// its replacement, or a different player’s unit at the same coordinates.
	if unit == nil || unit.OwnerID != ownerID || !e.validSeat(ownerID) || unit.Position == nil || !unit.Position.Valid() {
		return
	}
	ps := e.State.Players[ownerID]
	if ps == nil || ps.Units[unit.Position.Col][unit.Position.Row] != unit {
		return
	}
	e.removeQueuedDeath(unit)
	ps.Units[unit.Position.Col][unit.Position.Row] = nil
	// An aura learned later this turn can still refer to this death.
	for _, seat := range e.teamSeats(ownerID) {
		e.State.Players[seat].lastFriendlyDeathTurn = e.turnOrdinal()
	}

	// Printed/generated bound skills live only while their host is on the
	// battlefield. Learned skills turned into bound skills have their own exile
	// rule and are handled before clearing the host.
	snapshot := unit
	unit = e.leaveBattlefield(unit)
	if ps.Hero == snapshot && snapshot.CurrentLife > 0 {
		// Sacrifice and destruction can kill a hero without damage. Preserve
		// the hero's previous life on the snapshot for death effects only.
		dead := *unit
		dead.CurrentLife = 0
		ps.Hero = &dead
	}

	// Add to graveyard
	e.addToGraveyard(ownerID, unit)
	unit.graveyardFromDeath = true

	e.emit(GameEvent{
		Type:   "unit_destroyed",
		Player: -1,
		Data: map[string]any{
			"player": ownerID,
			"card":   cardToInfo(snapshot),
			"cause":  deathData["death_cause"],
		},
	})

	if e.resolvingDeaths || e.resolutionDepth > 0 {
		e.queueDeathTriggersWithData(snapshot, ownerID, deathData)
	} else if e.duelHasFallenHero() {
		e.checkWinCondition()
		return
	} else {
		e.resolveDeathTriggersWithData(snapshot, ownerID, deathData)
	}

	// Check if hero died. During queued death resolution, wait until all pending
	// deaths are processed so simultaneous hero deaths can become a draw.
	if unit.Card.IsHero() && !e.resolvingDeaths && e.resolutionDepth == 0 {
		e.checkWinCondition()
	}
}
