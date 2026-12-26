package game

import (
	"eraofarcane/cards"
	"fmt"
)

// handleUseItem handles using a consumable item from hand
func (e *Engine) handleUseItem(playerID int, action ActionMessage) error {
	if e.State.Phase != PhaseMain {
		return fmt.Errorf("not in main phase")
	}
	if !e.mayPlay(playerID) {
		return fmt.Errorf("not your turn")
	}
	if e.actionRestricted(RuleUseItem, nil) {
		return fmt.Errorf("a field rule prevents playing cards")
	}

	instanceID, _ := action.Data["instance_id"].(string)
	ps := e.State.Players[playerID]

	card, handIdx := ps.FindHandCard(instanceID)
	if card == nil {
		return fmt.Errorf("card not found in hand")
	}
	if !card.Card.IsItem() {
		return fmt.Errorf("card is not an item")
	}
	setCounter := boolFromData(action.Data, "set_counter")
	if setCounter && (!isCounterTrapCard(card.Card.Number) || boolFromData(action.Data, "normal_use")) {
		return fmt.Errorf("invalid counter placement mode")
	}
	if _, ok := cardBehavior(card).(SpellCopyBehavior); ok {
		return e.handleCastSpell(playerID, action)
	}
	if isCounterTrapCard(card.Card.Number) {
		// An explicit drop into the equipment zone already chose the mode.
		// Clients that send neither flag keep the server-side choice.
		if setCounter || !counterAllowsNormalUse(card) {
			replaceID, _ := action.Data["replace_id"].(string)
			return e.placeCounterTrap(playerID, card, handIdx, replaceID)
		}
		if !boolFromData(action.Data, "normal_use") {
			return e.promptCounterUseMode(playerID, card)
		}
	}

	// Check if this is a terrain card - terrain cards go to battlefield
	if cards.IsTerrain(card.Card.Number) {
		return e.handlePlaceTerrain(playerID, action)
	}
	if spellScrollUsesGenericCast(card.Card) {
		return e.handleCastSpell(playerID, action)
	}
	if cards.IsEquipment(card.Card.Number) {
		return fmt.Errorf("equipment cannot be used as a consumable item")
	}
	if !cards.IsConsumable(card.Card.Number) {
		if behavior, ok := globalRegistry.GetBehavior(card.Card.Number).(OnUseItemBehavior); !ok || !behavior.HasActiveUseItem(card) {
			return fmt.Errorf("item is not consumable")
		}
	}
	if err := e.validateConsumableItemUse(playerID, card); err != nil {
		return err
	}

	// Regular consumable item
	cost := e.effectiveCardPlayCost(ps, card)
	if !e.canPayCost(ps, cost) {
		return fmt.Errorf("not enough elements")
	}

	payment, strictArcane, ok := e.paymentPlanForAction(ps, cost, action)
	if !ok {
		return fmt.Errorf("invalid payment")
	}
	if validator, ok := cardBehavior(card).(ItemPaymentValidationBehavior); ok {
		preview := *ps
		preview.Elements = cloneElements(ps.Elements)
		e.spendPaymentPlan(&preview, payment, strictArcane)
		if err := validator.ValidateItemPayment(e, &preview); err != nil {
			return err
		}
	}
	e.spendPaymentPlan(ps, payment, strictArcane)
	e.notifyCardPlayCostPaid(ps, card)
	ps.RemoveFromHand(handIdx)
	e.addToGraveyard(playerID, card)

	e.emit(GameEvent{
		Type:   "use_item",
		Player: -1,
		Data: map[string]any{
			"player":   playerID,
			"card":     cardToInfo(card),
			"elements": ps.Elements,
		},
	})

	cancelled := false
	useData := map[string]any{"used_player": playerID, "cancel_item": &cancelled}
	resolveItem := func() {
		if cancelled {
			return
		}
		e.triggerEffects(TriggerOnUseItem, card, nil, nil)
		e.triggerAllFields(TriggerOnUseItem, playerID, card, useData)
	}
	if e.promptOpponentCounterTrap(playerID, TriggerOnUseItem, card, useData, resolveItem) {
		return nil
	}
	resolveItem()

	return nil
}

func (e *Engine) validateConsumableItemUse(playerID int, card *CardInstance) error {
	behavior, ok := cardBehavior(card).(ItemUseValidationBehavior)
	if !ok {
		return nil
	}
	return behavior.ValidateItemUse(&EffectContext{Engine: e, Source: card, PlayerID: playerID, OpponentID: e.opponentID(playerID)})
}
