package game

import (
	"eraofarcane/model"
	"sort"
	"strconv"
)

type spellPaymentAllocation struct {
	assigned     map[string]map[string]int
	total        map[string]int
	strictArcane int
}

// The wire format combines ordinary and restricted arcane. Spend the latter
// first, but never assign it to a colored cost on a different spell.
func (e *Engine) constrainedSpellPayments(ps *PlayerState, parts []spellPaymentPart, payment map[string]int, explicit map[string]map[string]int, units ...*CardInstance) (spellPaymentAllocation, bool) {
	arcane := payment[model.ElementArcane]
	maxStrict := min(arcane, e.availableStrictArcaneWithOverexert(ps, units))
	minStrict := 0
	if maxStrict > 0 {
		minStrict = max(0, arcane-e.availableElementsWithOverexert(ps, units)[model.ElementArcane])
	}
	for strict := maxStrict; strict >= minStrict; strict-- {
		if allocation, ok := e.findSpellPayments(ps, parts, payment, explicit, strict, false); ok {
			return allocation, true
		}
	}
	return spellPaymentAllocation{}, false
}

// In automatic mode the input is the whole pool. Return just the elements
// needed for a legal payment, including the ordinary spells in the group.
func (e *Engine) findSpellPayments(ps *PlayerState, parts []spellPaymentPart, payment map[string]int, explicit map[string]map[string]int, strict int, automatic bool) (spellPaymentAllocation, bool) {
	type constrainedPart struct {
		part     spellPaymentPart
		required map[string]int
		distinct bool
		single   bool
	}
	work := []constrainedPart{}
	ordinaryCost := map[string]int{}
	known := map[string]bool{}
	for _, part := range parts {
		known[part.card.InstanceID] = true
		source := physicalSpellSource(part.card)
		required := strictPaymentRequirement(source, paymentPurposeUse, part.cost)
		distinct := requiresDistinctOwnUseCost(source, paymentPurposeUse)
		single := requiresSingleElementPayment(source, paymentPurposeUse)
		_, chosen := explicit[part.card.InstanceID]
		if chosen || totalElementCost(required) > 0 || distinct || single {
			work = append(work, constrainedPart{part, required, distinct, single})
		} else {
			ordinaryCost = mergeElementCosts(ordinaryCost, part.cost)
		}
	}
	for id := range explicit {
		if !known[id] {
			return spellPaymentAllocation{}, false
		}
	}
	sort.SliceStable(work, func(i, j int) bool { return totalElementCost(work[i].required) > totalElementCost(work[j].required) })
	light, lightCost := e.playerHasLightWildcard(ps), e.playerHasLightCostWildcard(ps)
	result := map[string]map[string]int{}
	total, strictUsed := payment, strict
	failed := map[string]bool{}
	var search func(int, map[string]int, int) bool
	search = func(index int, available map[string]int, restricted int) bool {
		ordinaryPool := available
		if restricted > 0 {
			ordinaryPool = copyElements(available)
			ordinaryPool[model.ElementArcane] -= restricted
		}
		if index == len(work) {
			if automatic {
				ordinary, used, ok := e.calculatePaymentPlanFromAvailable(ps, ordinaryPool, restricted, ordinaryCost, light)
				if !ok {
					return false
				}
				total = mergeElementCosts(subtractElementCosts(payment, available), ordinary)
				strictUsed = strict - restricted + used
				return true
			}
			if restricted > 0 {
				used, ok := e.strictArcaneUsedByExplicitPaymentFromAvailable(ps, ordinaryPool, restricted, ordinaryCost, available, light)
				return ok && used == restricted
			}
			return validateElementPaymentWithOptions(available, ordinaryCost, available, light, lightCost)
		}
		key := strconv.Itoa(index) + "/" + strconv.Itoa(restricted)
		for _, elem := range model.AllElements {
			key += "/" + strconv.Itoa(available[elem])
		}
		if failed[key] {
			return false
		}
		entry := work[index]
		part := entry.part
		try := func(own map[string]int) bool {
			if !validateElementPaymentWithOptions(available, part.cost, own, light, lightCost) || !strictPaymentSatisfied(physicalSpellSource(part.card), paymentPurposeUse, part.cost, own) {
				return false
			}
			if entry.distinct {
				for _, amount := range own {
					if amount > 1 {
						return false
					}
				}
			}
			used := 0
			if restricted > 0 && own[model.ElementArcane] > 0 {
				var ok bool
				used, ok = e.strictArcaneUsedByExplicitPaymentFromAvailable(ps, ordinaryPool, restricted, part.cost, own, light)
				if !ok {
					return false
				}
			}
			rest := copyElements(available)
			for elem, n := range own {
				rest[elem] -= n
			}
			if !search(index+1, rest, restricted-used) {
				return false
			}
			result[part.card.InstanceID] = copyElements(own)
			return true
		}
		if own, chosen := explicit[part.card.InstanceID]; chosen {
			if try(own) {
				return true
			}
		} else if entry.single {
			n := totalElementCost(part.cost)
			for _, elem := range model.AllElements {
				if available[elem] >= n && try(map[string]int{elem: n}) {
					return true
				}
			}
		} else if totalElementCost(entry.required) == totalElementCost(part.cost) && len(entry.required) > 0 {
			if try(entry.required) {
				return true
			}
		} else {
			// Enumerate the constrained card's own payment. Ordinary cards
			// are checked together after these constraints are satisfied.
			own := map[string]int{}
			var choose func(int, int) bool
			choose = func(start, remaining int) bool {
				if remaining == 0 {
					return try(own)
				}
				if start == len(model.AllElements) {
					return false
				}
				elem := model.AllElements[start]
				maximum := min(available[elem], remaining)
				if entry.distinct {
					maximum = min(maximum, 1)
				}
				for n := maximum; n >= 0; n-- {
					own[elem] = n
					if choose(start+1, remaining-n) {
						return true
					}
				}
				delete(own, elem)
				return false
			}
			if choose(0, totalElementCost(part.cost)) {
				return true
			}
		}
		failed[key] = true
		return false
	}
	if !search(0, copyElements(payment), strict) {
		return spellPaymentAllocation{}, false
	}
	// Keep records compact; zero amounts have no payment meaning.
	for _, own := range result {
		for elem, n := range own {
			if n == 0 {
				delete(own, elem)
			}
		}
	}
	return spellPaymentAllocation{result, total, strictUsed}, true
}
