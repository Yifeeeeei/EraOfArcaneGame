package game

import (
	"fmt"
	"maps"
)

// summonPlan is prepared and committed under the same engine lock. It contains
// the exact payment and devour costs; validation never mutates game state.
// Commit cannot fail validation or choose a different payment after costs fire.
type summonPlan struct {
	player       *PlayerState
	card         *CardInstance
	handIndex    int
	position     Position
	payment      map[string]int
	strictArcane int
	devour       []*CardInstance
}

func (e *Engine) handleSummon(playerID int, action ActionMessage) error {
	plan, err := e.prepareSummon(playerID, action)
	if err != nil {
		return err
	}
	e.commitSummon(plan)
	return nil
}

func (e *Engine) prepareSummon(playerID int, action ActionMessage) (*summonPlan, error) {
	if e.State.Phase != PhaseMain {
		return nil, fmt.Errorf("not in main phase")
	}
	if !e.mayPlay(playerID) {
		return nil, fmt.Errorf("not your turn")
	}
	if e.actionRestricted(RuleSummon, nil) {
		return nil, fmt.Errorf("a field rule prevents summoning cards")
	}

	instanceID, _ := action.Data["instance_id"].(string)
	pos, err := requiredBoardPosition(action.Data, "col", "row")
	if err != nil {
		return nil, err
	}
	col := pos.Col
	row := pos.Row

	ps := e.State.Players[playerID]

	// Find card in hand
	card, handIdx := ps.FindHandCard(instanceID)
	if card == nil {
		return nil, fmt.Errorf("card not found in hand")
	}

	// Must be a companion or item
	if !card.Card.IsCompanion() {
		return nil, fmt.Errorf("can only summon companions to unit area")
	}

	cost := e.cardPlayCostOptions(ps, card).choose(e, ps, card, paymentPurposePlay, action)
	if !e.canPayCost(ps, cost) {
		return nil, fmt.Errorf("not enough elements")
	}

	payment, strictArcane, ok := e.cardPaymentPlanForAction(ps, card, cost, cost, paymentPurposePlay, action)
	if !ok {
		return nil, fmt.Errorf("invalid payment")
	}
	devour, err := e.prepareSummonDevour(playerID, card, action)
	if err != nil {
		return nil, err
	}
	removed := make(map[*CardInstance]bool, len(devour))
	unitCount := ps.CountUnits()
	for _, target := range devour {
		removed[target] = true
		if e.unitInOwnerGrid(target, playerID) {
			unitCount--
		}
	}
	if occupant := ps.Units[col][row]; occupant != nil && !removed[occupant] {
		return nil, fmt.Errorf("position already occupied")
	}

	// Validate the projected field after devour, without paying the cost yet.
	if unitCount >= 9 {
		return nil, fmt.Errorf("unit area is full")
	}

	return &summonPlan{player: ps, card: card, handIndex: handIdx, position: pos, payment: payment, strictArcane: strictArcane, devour: devour}, nil
}

func (e *Engine) commitSummon(plan *summonPlan) {
	e.beginResolution()
	defer e.endResolution()
	ps, card, handIdx, pos := plan.player, plan.card, plan.handIndex, plan.position
	playerID := ps.PlayerID
	e.spendPaymentPlan(ps, plan.payment, plan.strictArcane)
	deaths := e.spendEntryDevour(playerID, plan.devour)
	e.notifyCardPlayCostPaid(ps, card)
	ps.RemoveFromHand(handIdx)
	e.commitHandCompanionEntry(playerID, card, pos, map[string]any{"elements": ps.Elements}, deaths...)
	e.checkWinCondition()
}

// Manual ordering combines the cost's deathrattles with the incoming
// companion's triggers. Leave older deaths in their original resolution.
func (e *Engine) spendEntryDevour(playerID int, materials []*CardInstance) []pendingDeathTrigger {
	if len(materials) == 0 {
		return nil
	}
	start := len(e.deathTriggers)
	collect := e.manualTriggerOrder()
	if collect {
		e.beginResolution()
		defer e.endResolution()
	}
	for _, target := range materials {
		if target.Card.IsCompanion() {
			e.destroyUnitWithCause(target, playerID, DeathCauseDevour)
		} else {
			e.discardFriendlyCandidate(playerID, target.InstanceID)
		}
	}
	if !collect {
		return nil
	}
	deaths := e.deathTriggers[start:]
	e.deathTriggers = e.deathTriggers[:start:start]
	return deaths
}

// Keep the origin even when a card effect waived the normal summoning cost.
func (e *Engine) commitHandCompanionEntry(playerID int, card *CardInstance, pos Position, extra map[string]any, devoured ...pendingDeathTrigger) {
	e.enterCompanion(playerID, card, pos, true, true, extra, devoured...)
}

func (e *Engine) commitCompanionEntry(playerID int, card *CardInstance, pos Position, triggerEnter bool, extra map[string]any, devoured ...pendingDeathTrigger) {
	e.enterCompanion(playerID, card, pos, triggerEnter, false, extra, devoured...)
}

// Callers validate the destination and detach the card from its old zone.
// Paid, free, copied and revived companions all begin the same field visit.
func (e *Engine) enterCompanion(playerID int, card *CardInstance, pos Position, triggerEnter, fromHand bool, extra map[string]any, devoured ...pendingDeathTrigger) {
	card.OwnerID = playerID
	card.Position = &pos
	card.EnterTurn = e.State.TurnNumber
	card.IsHorizontal = true
	card.graveyardFromDeath = false
	delete(card.Statuses, enteredGraveyardTurnStatus)
	e.State.Players[playerID].Units[pos.Col][pos.Row] = card
	e.ApplyKeywordOnEnter(card)
	e.ApplySummonModifiersOnEnter(card)
	e.emitCompanionSummon(card, extra)

	// A continuous limit applies as soon as the companion is on the field,
	// even if its on-enter abilities are suppressed. Finish the discard before
	// reactions to entry can change the hand or disable the aura.
	if rule, ok := cardBehavior(card).(HandLimitEnforcementBehavior); ok {
		var steps []func()
		for _, seat := range e.enemySeats(playerID) {
			steps = append(steps, func() {
				if e.unitInOwnerGrid(card, playerID) && !e.hasEffectiveStatus(card, StatusPetrify) && rule.EnforcesHandLimit(card, seat) {
					e.promptDiscardToHandLimit(seat, nil)
				}
			})
		}
		steps = append(steps, func() { e.resolveCompanionEntry(playerID, card, triggerEnter, fromHand, devoured) })
		e.runResolution("companion hand limit", steps...)
		return
	}
	e.resolveCompanionEntry(playerID, card, triggerEnter, fromHand, devoured)
}

func (e *Engine) resolveCompanionEntry(playerID int, card *CardInstance, triggerEnter, fromHand bool, devoured []pendingDeathTrigger) {
	if e.manualTriggerOrder() {
		e.orderCompanionEntry(playerID, card, triggerEnter, fromHand, devoured)
		return
	}
	if triggerEnter {
		e.triggerEffects(TriggerOnEnter, card, nil, nil)
	}
	enterData := map[string]any{"entered_player": playerID, "from_hand": fromHand}
	e.notifyCardEntered(playerID, card, enterData)
	e.triggerAllFields(TriggerOnUnitEnter, playerID, card, enterData)
}

func (e *Engine) orderCompanionEntry(playerID int, card *CardInstance, triggerEnter, fromHand bool, devoured []pendingDeathTrigger) {
	var entries []orderedTrigger
	if triggerEnter {
		entries = append(entries, e.cardTriggers(TriggerOnEnter, card, nil, nil)...)
	}
	// Companions do not receive the learned-skill modifiers in notifyCardEntered.
	cardData := map[string]any{"entered_player": playerID, "entered_card": card, "from_hand": fromHand}
	entries = append(entries, e.allFieldTriggers(TriggerOnCardEnter, playerID, card, cardData)...)
	unitData := map[string]any{"entered_player": playerID}
	entries = append(entries, e.allFieldTriggers(TriggerOnUnitEnter, playerID, card, unitData)...)
	label := "伙伴入场"
	if len(devoured) > 0 {
		label = "吞噬与伙伴入场"
		entries = append(entries, e.deathBatchTriggers(devoured)...)
	}
	e.runTriggerGroup(label, entries)
}

// Announce actual entry even when an effect suppresses the card's on-enter abilities.
func (e *Engine) emitCompanionSummon(card *CardInstance, extra map[string]any) {
	data := map[string]any{
		"player":   card.OwnerID,
		"card":     cardToInfo(card),
		"position": *card.Position,
	}
	maps.Copy(data, extra)
	e.emit(GameEvent{Type: "summon", Player: -1, Data: data})
}

func (e *Engine) prepareSummonDevour(playerID int, card *CardInstance, action ActionMessage) ([]*CardInstance, error) {
	requirement := summonDevourRequirement(card)
	cardRequirement := summonDevourCardRequirement(card)
	if len(requirement) == 0 && cardRequirement.Count <= 0 {
		return nil, nil
	}

	var devourIDs []string
	switch ids := action.Data["devour_ids"].(type) {
	case nil:
	case []any:
		devourIDs = stringsFromAnySlice(ids)
		if len(devourIDs) != len(ids) {
			return nil, fmt.Errorf("invalid devour target")
		}
	case []string:
		devourIDs = append(devourIDs, ids...)
	default:
		return nil, fmt.Errorf("invalid devour targets")
	}
	if raw, ok := action.Data["devour_id"]; ok {
		legacyID, valid := raw.(string)
		if !valid || legacyID == "" {
			return nil, fmt.Errorf("invalid devour target")
		}
		devourIDs = append(devourIDs, legacyID)
	}
	return e.validateEntryDevour(playerID, card, devourIDs)
}

func (e *Engine) validateEntryDevour(playerID int, card *CardInstance, devourIDs []string) ([]*CardInstance, error) {
	requirement, cardRequirement := summonDevourRequirement(card), summonDevourCardRequirement(card)
	if len(requirement) == 0 && cardRequirement.Count == 0 && len(devourIDs) == 0 {
		return nil, nil
	}
	if len(devourIDs) == 0 {
		return nil, fmt.Errorf("%s requires devour before summon", card.Card.Name)
	}
	if cardRequirement.Count > 0 && len(devourIDs) != cardRequirement.Count {
		return nil, fmt.Errorf("devour requires exactly %d matching cards", cardRequirement.Count)
	}

	ps := e.State.Players[playerID]
	targets := make([]*CardInstance, 0, len(devourIDs))
	total := make(map[string]int)
	seen := make(map[string]bool, len(devourIDs))
	for _, devourID := range devourIDs {
		if seen[devourID] {
			return nil, fmt.Errorf("duplicate devour target")
		}
		seen[devourID] = true
		target := e.findFieldCardByInstance(ps, devourID)
		contribution, valid := e.devourContribution(target, card, requirement, cardRequirement)
		if !valid {
			return nil, fmt.Errorf("invalid devour target")
		}
		for elem, amount := range contribution {
			total[elem] += amount
		}
		targets = append(targets, target)
	}

	for elem, amount := range requirement {
		if total[elem] < amount {
			return nil, fmt.Errorf("devour targets load does not satisfy requirement")
		}
	}
	return targets, nil
}

// Callers supply only the player's own battlefield cards, excluding bound
// skills. Every chosen card must contribute, even when the total exceeds cost.
func (e *Engine) devourContribution(target, summoned *CardInstance, requirement map[string]int, cards DevourCardRequirement) (map[string]int, bool) {
	if target == nil || target.Card == nil || target == summoned || target.IsSetCounter ||
		!(target.Card.IsCompanion() || isEquipmentItem(target) || target.Card.IsSkill()) ||
		!cardSatisfiesDevourCardRequirement(target, cards) {
		return nil, false
	}
	if len(requirement) == 0 {
		return nil, cards.Count > 0
	}
	gains := e.effectiveElementsGain(target)
	result := make(map[string]int)
	for key, needed := range requirement {
		amount := gains[key]
		if key == DevourLife {
			amount = target.CurrentLife
		}
		if needed > 0 && amount > 0 {
			result[key] = amount
		}
	}
	return result, len(result) > 0
}
