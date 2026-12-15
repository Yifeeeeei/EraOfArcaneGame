package game

import "strconv"

// Keep discounts local to the spell that earned them. Summing first could
// let a discount on one spell pay for an unrelated color on another.
type spellQuote struct {
	parts       []spellPaymentPart
	total       map[string]int
	constrained string
}

type spellQuotes []spellQuote

func (quotes *spellQuotes) add(card *CardInstance, costs costOptions, action ActionMessage) {
	if len(*quotes) == 0 {
		*quotes = spellQuotes{{}}
	}
	if len(*quotes) == 1 && len(costs) == 1 {
		q := &(*quotes)[0]
		q.parts = append(q.parts, spellPaymentPart{card, costs[0]})
		q.total = mergeElementCosts(q.total, costs[0])
		return
	}
	// Deduplicate equivalent totals after every addition. If a spell needs
	// individual validation, its own chosen cost must also be preserved.
	_, constrained := cardBehavior(physicalSpellSource(card)).(PaymentConstraintBehavior)
	_, attributed := cardBehavior(card).(UsePaymentAttributionBehavior)
	_, assigned := paymentAttributions(action)[card.InstanceID]
	type key struct {
		total       [7]int
		constrained string
	}
	seen := map[key]bool{}
	var next spellQuotes
	for _, q := range *quotes {
		for i, cost := range costs {
			total := mergeElementCosts(q.total, cost)
			group := q.constrained
			if len(costs) > 1 && (constrained || attributed || assigned) {
				group += "/" + strconv.Itoa(i)
			}
			k := key{elementCostKey(total), group}
			if seen[k] {
				continue
			}
			seen[k] = true
			parts := append(q.parts[:len(q.parts):len(q.parts)], spellPaymentPart{card, cost})
			next = append(next, spellQuote{parts, total, group})
		}
	}
	*quotes = next
}

func (quotes spellQuotes) totals() costOptions {
	var costs costOptions
	for _, q := range quotes {
		costs = append(costs, q.total)
	}
	return costs
}

// Select once before any tap, sacrifice or payment. Leave malformed explicit
// payments to the normal rejection/retry path, including copied spells.
func (quotes spellQuotes) choose(e *Engine, ps *PlayerState, action ActionMessage, units []*CardInstance, defending bool) spellQuote {
	if len(quotes) == 1 {
		return quotes[0]
	}
	fallback := quotes[0]
	light := e.playerHasLightWildcard(ps)
	available := e.availableElementsWithOverexert(ps, units)
	strict := e.availableStrictArcaneWithOverexert(ps, units)
	for _, q := range quotes {
		var payment map[string]int
		var ok bool
		if defending {
			payment, _, ok = e.paymentPlanFromAvailableForAction(ps, available, strict, q.total, action, light)
		} else {
			main := q.parts[0]
			payment, _, ok = e.cardPaymentPlanForAction(ps, main.card, main.cost, q.total, paymentPurposeUse, action)
		}
		if ok {
			if _, ok := e.constrainedSpellPayments(ps, q.parts, payment, paymentAttributions(action)); ok {
				return q
			}
		}
		if _, _, ok := e.calculatePaymentPlanFromAvailable(ps, available, strict, q.total, light); ok {
			fallback = q
		}
	}
	return fallback
}
