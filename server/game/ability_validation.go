package game

import "fmt"

// AbilityValidationBehavior checks card-specific requirements without changing
// state. The engine separately checks timing, active state and use limits.
type AbilityValidationBehavior interface {
	ValidateAbility(*EffectContext, EffectTrigger) error
}

// AbilityElementCostBehavior exposes costs known before activating an ability.
// Costs that depend on a later target choice stay on the pending action.
type AbilityElementCostBehavior interface {
	AbilityElementCost(EffectTrigger) map[string]int
}

func (e *Engine) validateAbility(card *CardInstance, trigger EffectTrigger) error {
	if abilityRequiresTap(card, trigger) && !e.canConsumeCard(card) {
		return fmt.Errorf("card cannot pay this ability's tap cost")
	}
	behavior, ok := cardBehavior(card).(AbilityValidationBehavior)
	if !ok {
		return nil
	}
	return behavior.ValidateAbility(&EffectContext{Engine: e, Source: card, PlayerID: card.OwnerID, OpponentID: e.opponentID(card.OwnerID)}, trigger)
}

// ItemUseValidationBehavior validates prerequisites while planning and playing.
type ItemUseValidationBehavior interface{ ValidateItemUse(*EffectContext) error }

// ItemPaymentValidationBehavior validates mandatory follow-up costs against a
// read-only preview after paying the item. Planning may still consume cards to
// generate elements, so this check belongs to the actual play action.
type ItemPaymentValidationBehavior interface {
	ValidateItemPayment(*Engine, *PlayerState) error
}
