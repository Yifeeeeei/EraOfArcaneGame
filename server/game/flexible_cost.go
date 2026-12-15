package game

import (
	"maps"
	"strconv"

	"eraofarcane/model"
)

// Each option is a full cost, not a payment. Normal wildcard rules and the
// card's own payment restrictions still apply to the chosen option.
type costOptions []map[string]int

const statusGenericEntryDiscount = "入场减费"

// Preserve the saved one-color status when the cost has only one possible
// element. Neutralized and mixed costs must remain unrestricted.
func addEntryDiscount(card *CardInstance, amount int) {
	if len(card.Card.ElementsCost) == 1 && card.Card.ElementsCost[card.Card.Category] > 0 && card.Statuses[StatusEntryCostNeutralAmount] == 0 {
		card.Statuses["入场费用"+card.Card.Category+"-"+strconv.Itoa(amount)]++
		return
	}
	card.Statuses[statusGenericEntryDiscount] += amount
}

func (costs costOptions) reduce(amount int, preferred string) costOptions {
	if amount <= 0 {
		return costs
	}
	if len(costs) == 1 {
		return discountedCosts(costs[0], amount, preferred)
	}
	var choices costOptions
	seen := make(map[[7]int]bool)
	for _, cost := range costs {
		for _, choice := range discountedCosts(cost, amount, preferred) {
			key := elementCostKey(choice)
			if !seen[key] {
				seen[key] = true
				choices = append(choices, choice)
			}
		}
	}
	return choices
}

func elementCostKey(cost map[string]int) (key [7]int) {
	for i, elem := range model.AllElements {
		key[i] = cost[elem]
	}
	return
}

// Apply fixed reductions first. Enumerate the remaining requirements in a
// stable order, preferring the printed element only for the default quote.
func discountedCosts(cost map[string]int, amount int, preferred string) costOptions {
	if amount <= 0 {
		return costOptions{cost}
	}
	// Preserve zeroed entries on the default quote for older saved views.
	cost = maps.Clone(cost)
	if amount >= totalElementCost(cost) {
		for elem := range cost {
			cost[elem] = 0
		}
		return costOptions{cost}
	}
	var elements []string
	if cost[preferred] > 0 {
		elements = append(elements, preferred)
	}
	for _, elem := range model.AllElements {
		if elem != preferred && cost[elem] > 0 {
			elements = append(elements, elem)
		}
	}
	var choices costOptions
	var visit func(int, int)
	visit = func(index, left int) {
		if left == 0 {
			choices = append(choices, maps.Clone(cost))
			return
		}
		if index == len(elements) {
			return
		}
		elem := elements[index]
		original := cost[elem]
		for n := min(original, left); n >= 0; n-- {
			cost[elem] = original - n
			visit(index+1, left-n)
		}
		cost[elem] = original
	}
	visit(0, amount)
	return choices
}

// AI, hints and older clients consume a single quote. Prefer a payable one.
// The server matches the action's explicit payment against all legal options.
func (costs costOptions) choose(e *Engine, ps *PlayerState, card *CardInstance, purpose paymentPurpose, action ActionMessage) map[string]int {
	if len(costs) > 1 {
		for _, cost := range costs {
			if e.canPayCostForCardAction(ps, card, cost, cost, purpose, action) {
				return cost
			}
		}
		// Bots plan before consuming units. When no option fits the current
		// pool, quote a color mix that can be reached from visible ready load.
		if action.Data == nil {
			var ready []*CardInstance
			for _, unit := range e.getAllFieldCards(ps) {
				if !unit.IsSetCounter && e.canConsumeCard(unit) && (unit.Card.IsHero() || unit.Card.IsCompanion() || isEquipmentCard(unit.Card)) {
					ready = append(ready, unit)
				}
			}
			projected := *ps
			projected.Elements = e.availableElementsWithOverexert(ps, ready)
			projected.StrictArcane = e.availableStrictArcaneWithOverexert(ps, ready)
			for _, cost := range costs {
				if e.canPayCostForCardAction(&projected, card, cost, cost, purpose, action) {
					return cost
				}
			}
		}
	}
	return costs[0]
}

func (costs costOptions) alternatives() []map[string]int {
	if len(costs) > 1 {
		return costs
	}
	return nil
}

func (costs costOptions) project(info map[string]any, name string, fallback map[string]int) {
	info[name] = fallback
	if len(costs) > 1 {
		info[name+"_options"] = costs.alternatives()
	}
}

func (costs costOptions) defenseCost(e *Engine, ps *PlayerState, units []*CardInstance, action ActionMessage) map[string]int {
	if len(costs) > 1 {
		available := e.availableElementsWithOverexert(ps, units)
		strict := e.availableStrictArcaneWithOverexert(ps, units)
		for _, cost := range costs {
			if _, _, ok := e.paymentPlanFromAvailableForAction(ps, available, strict, cost, action, e.playerHasLightWildcard(ps)); ok {
				return cost
			}
		}
	}
	return costs[0]
}
