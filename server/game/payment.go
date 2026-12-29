package game

import "eraofarcane/model"

type paymentPurpose string

const (
	paymentPurposePlay   paymentPurpose = "play"
	paymentPurposeLearn  paymentPurpose = "learn"
	paymentPurposeUse    paymentPurpose = "use"
	paymentPurposeAttack paymentPurpose = "attack"
)

func cloneElements(elements map[string]int) map[string]int {
	result := make(map[string]int)
	for _, elem := range model.AllElements {
		result[elem] = elements[elem]
	}
	return result
}

func calculateElementPayment(available map[string]int, cost map[string]int) (map[string]int, bool) {
	return calculateElementPaymentWithOptions(available, cost, false)
}

func calculateElementPaymentWithOptions(available map[string]int, cost map[string]int, lightWildcard bool, lightCostWildcardOptions ...bool) (map[string]int, bool) {
	lightCostWildcard := len(lightCostWildcardOptions) > 0 && lightCostWildcardOptions[0]
	payment := make(map[string]int)
	remainingAvailable := cloneElements(available)
	remainingCost := make(map[string]int)

	for elem, amount := range cost {
		if amount <= 0 {
			continue
		}
		remainingCost[elem] += amount
	}

	spend := func(resource, required string) {
		pay := min(remainingAvailable[resource], remainingCost[required])
		if pay > 0 {
			payment[resource] += pay
			remainingAvailable[resource] -= pay
			remainingCost[required] -= pay
		}
	}

	// Flexible light costs can use any leftover color. Reserve arcane and
	// rainbow light for costs that cannot be paid with those other colors.
	for _, elem := range model.AllElements {
		if elem == model.ElementArcane || (lightCostWildcard && elem == model.ElementLight) {
			continue
		}
		spend(elem, elem)
	}
	for _, elem := range model.AllElements {
		if elem == model.ElementArcane || (lightCostWildcard && elem == model.ElementLight) {
			continue
		}
		spend(model.ElementArcane, elem)
		if lightWildcard && elem != model.ElementLight {
			spend(model.ElementLight, elem)
		}
		if remainingCost[elem] > 0 {
			return nil, false
		}
	}

	if lightCostWildcard && remainingCost[model.ElementLight] > 0 {
		spend(model.ElementLight, model.ElementLight)
		spend(model.ElementArcane, model.ElementLight)
		for _, elem := range model.AllElements {
			spend(elem, model.ElementLight)
			if remainingCost[model.ElementLight] <= 0 {
				break
			}
		}
		if remainingCost[model.ElementLight] > 0 {
			return nil, false
		}
	}

	spend(model.ElementArcane, model.ElementArcane)
	for _, elem := range model.AllElements {
		if remainingCost[model.ElementArcane] <= 0 {
			break
		}
		spend(elem, model.ElementArcane)
	}
	if remainingCost[model.ElementArcane] > 0 {
		return nil, false
	}

	return payment, true
}

func calculateCardActionPaymentWithOptions(available map[string]int, card *CardInstance, ownCost map[string]int, totalCost map[string]int, purpose paymentPurpose, lightWildcard bool, lightCostWildcardOptions ...bool) (map[string]int, bool) {
	lightCostWildcard := len(lightCostWildcardOptions) > 0 && lightCostWildcardOptions[0]
	if !requiresDistinctOwnUseCost(card, purpose) {
		return calculateElementPaymentWithOptions(available, totalCost, lightWildcard, lightCostWildcard)
	}
	return calculateDistinctOwnCostPayment(available, ownCost, totalCost, lightWildcard, lightCostWildcard)
}

func calculateDistinctOwnCostPayment(available map[string]int, ownCost map[string]int, totalCost map[string]int, lightWildcard bool, lightCostWildcardOptions ...bool) (map[string]int, bool) {
	lightCostWildcard := len(lightCostWildcardOptions) > 0 && lightCostWildcardOptions[0]
	distinctCount := totalElementCost(ownCost)
	if distinctCount <= 0 {
		return calculateElementPaymentWithOptions(available, totalCost, lightWildcard, lightCostWildcard)
	}
	extraCost := subtractElementCosts(totalCost, ownCost)
	elements := model.AllElements
	ownPayment := make(map[string]int)
	var search func(int, int) (map[string]int, bool)
	search = func(start int, remaining int) (map[string]int, bool) {
		if remaining == 0 {
			if !validateElementPaymentWithOptions(available, ownCost, ownPayment, lightWildcard, lightCostWildcard) {
				return nil, false
			}
			remainingAvailable := cloneElements(available)
			for elem, amount := range ownPayment {
				remainingAvailable[elem] -= amount
			}
			extraPayment, ok := calculateElementPaymentWithOptions(remainingAvailable, extraCost, lightWildcard, lightCostWildcard)
			if !ok {
				return nil, false
			}
			payment := cloneElements(extraPayment)
			for elem, amount := range ownPayment {
				payment[elem] += amount
			}
			return payment, true
		}
		for i := start; i < len(elements); i++ {
			elem := elements[i]
			if available[elem] <= ownPayment[elem] {
				continue
			}
			ownPayment[elem]++
			if payment, ok := search(i+1, remaining-1); ok {
				return payment, true
			}
			ownPayment[elem]--
		}
		return nil, false
	}
	return search(0, distinctCount)
}

func validateElementPayment(available map[string]int, cost map[string]int, payment map[string]int) bool {
	return validateElementPaymentWithOptions(available, cost, payment, false)
}

func validateElementPaymentWithOptions(available map[string]int, cost map[string]int, payment map[string]int, lightWildcard bool, lightCostWildcardOptions ...bool) bool {
	lightCostWildcard := len(lightCostWildcardOptions) > 0 && lightCostWildcardOptions[0]
	for elem, amount := range payment {
		if amount < 0 || amount > available[elem] {
			return false
		}
	}

	spent, ok := calculateElementPaymentWithOptions(payment, cost, lightWildcard, lightCostWildcard)
	if !ok {
		return false
	}
	for _, elem := range model.AllElements {
		if spent[elem] != payment[elem] {
			return false
		}
	}
	return true
}

func validateCardActionPaymentWithOptions(available map[string]int, card *CardInstance, ownCost map[string]int, totalCost map[string]int, purpose paymentPurpose, payment map[string]int, lightWildcard bool, lightCostWildcardOptions ...bool) bool {
	lightCostWildcard := len(lightCostWildcardOptions) > 0 && lightCostWildcardOptions[0]
	if !validateElementPaymentWithOptions(available, totalCost, payment, lightWildcard, lightCostWildcard) {
		return false
	}
	if !requiresDistinctOwnUseCost(card, purpose) {
		return true
	}
	return distinctOwnCostPaymentSatisfied(card, purpose, ownCost, totalCost, payment, lightWildcard, lightCostWildcard)
}

func strictPaymentRequirement(card *CardInstance, purpose paymentPurpose, cost map[string]int) map[string]int {
	if b, ok := cardBehavior(card).(PaymentConstraintBehavior); ok {
		return b.PaymentConstraint(card, purpose, cost).StrictElements
	}
	return nil
}
func requiresDistinctOwnUseCost(card *CardInstance, purpose paymentPurpose) bool {
	if b, ok := cardBehavior(card).(PaymentConstraintBehavior); ok {
		return b.PaymentConstraint(card, purpose, nil).DistinctOwnUse
	}
	return false
}

func distinctOwnCostPaymentSatisfied(card *CardInstance, purpose paymentPurpose, ownCost map[string]int, totalCost map[string]int, payment map[string]int, lightWildcard bool, lightCostWildcardOptions ...bool) bool {
	lightCostWildcard := len(lightCostWildcardOptions) > 0 && lightCostWildcardOptions[0]
	if !requiresDistinctOwnUseCost(card, purpose) {
		return true
	}
	distinctCount := totalElementCost(ownCost)
	if distinctCount <= 0 {
		return true
	}
	extraCost := subtractElementCosts(totalCost, ownCost)
	elements := model.AllElements
	ownPayment := make(map[string]int)
	var search func(int, int) bool
	search = func(start int, remaining int) bool {
		if remaining == 0 {
			if !validateElementPaymentWithOptions(payment, ownCost, ownPayment, lightWildcard, lightCostWildcard) {
				return false
			}
			remainingPayment := cloneElements(payment)
			for elem, amount := range ownPayment {
				remainingPayment[elem] -= amount
			}
			return validateElementPaymentWithOptions(remainingPayment, extraCost, remainingPayment, lightWildcard, lightCostWildcard)
		}
		for i := start; i < len(elements); i++ {
			elem := elements[i]
			if payment[elem] <= ownPayment[elem] {
				continue
			}
			ownPayment[elem]++
			if search(i+1, remaining-1) {
				return true
			}
			ownPayment[elem]--
		}
		return false
	}
	return search(0, distinctCount)
}

func subtractElementCosts(total map[string]int, own map[string]int) map[string]int {
	result := make(map[string]int)
	for _, elem := range model.AllElements {
		if amount := total[elem] - own[elem]; amount > 0 {
			result[elem] = amount
		}
	}
	return result
}

func strictPaymentSatisfied(card *CardInstance, purpose paymentPurpose, strictCost map[string]int, payment map[string]int) bool {
	if requiresSingleElementPayment(card, purpose) {
		// In a combined payment the boost can be a different color. The
		// per-spell allocator verifies that the remainder pays the other cards.
		amount := totalElementCost(strictCost)
		for _, elem := range model.AllElements {
			if payment[elem] >= amount {
				return true
			}
		}
		return false
	}
	requirement := strictPaymentRequirement(card, purpose, strictCost)
	if len(requirement) == 0 {
		return true
	}
	for elem, amount := range requirement {
		if payment[elem] < amount {
			return false
		}
	}
	return true
}

const singleElementCost = "single_element"

func requiresSingleElementPayment(card *CardInstance, purpose paymentPurpose) bool {
	card = physicalSpellSource(card)
	b, ok := cardBehavior(card).(PaymentConstraintBehavior)
	return ok && b.PaymentConstraint(card, purpose, nil).StrictCost == singleElementCost
}

func availableElementsWithOverexert(ps *PlayerState, units []*CardInstance) map[string]int {
	available := cloneElements(ps.Elements)
	for _, unit := range units {
		for elem, amount := range effectiveElementsGain(unit) {
			available[elem] += amount
		}
	}
	return available
}

func (e *Engine) availableElementsWithOverexert(ps *PlayerState, units []*CardInstance) map[string]int {
	available := cloneElements(ps.Elements)
	for _, unit := range units {
		for elem, amount := range e.effectiveElementsGain(unit) {
			if elem == model.ElementArcane && providesStrictArcaneOnly(unit) {
				continue
			}
			available[elem] += amount
		}
	}
	return available
}

func (e *Engine) availableStrictArcaneWithOverexert(ps *PlayerState, units []*CardInstance) int {
	available := ps.StrictArcane
	for _, unit := range units {
		if providesStrictArcaneOnly(unit) {
			available += e.effectiveElementsGain(unit)[model.ElementArcane]
		}
	}
	return available
}

func canPayCostWithOverexert(ps *PlayerState, cost map[string]int, units []*CardInstance) bool {
	return canPayCostWithOverexertOptions(ps, cost, units, false)
}

func canPayCostWithOverexertOptions(ps *PlayerState, cost map[string]int, units []*CardInstance, lightWildcard bool) bool {
	_, ok := calculateElementPaymentWithOptions(availableElementsWithOverexert(ps, units), cost, lightWildcard)
	return ok
}

func (e *Engine) canPayCostWithOverexertOptions(ps *PlayerState, cost map[string]int, units []*CardInstance, lightWildcard bool) bool {
	_, _, ok := e.calculatePaymentPlanFromAvailable(ps, e.availableElementsWithOverexert(ps, units), e.availableStrictArcaneWithOverexert(ps, units), cost, lightWildcard)
	return ok
}

func payDefenseCost(ps *PlayerState, cost map[string]int, action ActionMessage, units []*CardInstance) bool {
	return payDefenseCostWithOptions(ps, cost, action, units, false)
}

func payDefenseCostWithOptions(ps *PlayerState, cost map[string]int, action ActionMessage, units []*CardInstance, lightWildcard bool) bool {
	available := availableElementsWithOverexert(ps, units)
	var payment map[string]int
	if explicit := paymentFromAction(action); explicit != nil {
		payment = explicit
		if !validateElementPaymentWithOptions(available, cost, payment, lightWildcard) {
			return false
		}
	} else {
		var ok bool
		payment, ok = calculateElementPaymentWithOptions(available, cost, lightWildcard)
		if !ok {
			return false
		}
	}

	for elem, amount := range payment {
		spendFromPool := min(ps.Elements[elem], amount)
		ps.Elements[elem] -= spendFromPool
	}
	for _, unit := range units {
		unit.IsHorizontal = true
	}
	return true
}

func (e *Engine) payDefenseCostWithOptions(ps *PlayerState, cost map[string]int, action ActionMessage, units []*CardInstance, lightWildcard bool) bool {
	available := e.availableElementsWithOverexert(ps, units)
	strictAvailable := e.availableStrictArcaneWithOverexert(ps, units)
	payment, strictArcane, ok := e.paymentPlanFromAvailableForAction(ps, available, strictAvailable, cost, action, lightWildcard)
	if !ok {
		return false
	}
	e.spendDefensePaymentPlan(ps, payment, strictArcane, units)
	return true
}

func (e *Engine) spendDefensePaymentPlan(ps *PlayerState, payment map[string]int, strictArcane int, units []*CardInstance) {
	poolSpent := make(map[string]int)
	for elem, amount := range payment {
		poolAmount := amount
		if elem == model.ElementArcane {
			poolAmount -= strictArcane
		}
		spendFromPool := min(ps.Elements[elem], poolAmount)
		ps.Elements[elem] -= spendFromPool
		poolSpent[elem] = spendFromPool
	}
	strictFromPool := 0
	if strictFromPool = min(ps.StrictArcane, strictArcane); strictFromPool > 0 {
		ps.StrictArcane -= strictFromPool
	}
	poolSpent[model.ElementArcane] += strictFromPool
	for _, unit := range units {
		unit.IsHorizontal = true
	}
	e.notifyOverexertPayment(ps, units, payment, poolSpent)
}
