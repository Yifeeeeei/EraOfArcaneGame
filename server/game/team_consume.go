package game

import (
	"maps"
	"reflect"
	"slices"

	"eraofarcane/model"
)

// The oldest compatible revision advances on every action except a contiguous
// run of independent consumes by one teammate. No snapshots survive the action.
type teamMainRevision struct {
	seat           int
	action         string
	revision       uint64
	unchangedSince uint64
}

type teamConsumeCheck struct {
	partner  int
	logStart int
	before   teamPlayOptions
}

// A pure tap still changes the public board. A passive modifier can read that
// orientation or the new element pool without emitting an event.
type teamPlayOptions struct {
	decision     uint64
	elements     map[string]int
	strictArcane int
	wildcard     bool
	costWildcard bool
	occupied     [3][3]bool
	gains        map[string]map[string]int
	costs        map[string]map[string]int
}

func (e *Engine) teamPlayOptions(seat int) teamPlayOptions {
	ps := e.State.Players[seat]
	view := teamPlayOptions{
		decision:     e.decisionSequence,
		elements:     maps.Clone(ps.Elements),
		strictArcane: ps.StrictArcane,
		wildcard:     e.playerHasLightWildcard(ps),
		costWildcard: e.playerHasLightCostWildcard(ps),
		gains:        make(map[string]map[string]int),
		costs:        make(map[string]map[string]int),
	}
	for col, cells := range ps.Units {
		for row, unit := range cells {
			view.occupied[col][row] = unit != nil
		}
	}
	for _, card := range e.getAllFieldCards(ps) {
		if e.canConsumeCard(card) {
			view.gains[card.InstanceID] = e.effectiveElementsGain(card)
		}
	}
	if !e.actionRestricted(RuleSummon, nil) {
		for _, card := range ps.Hand {
			if card != nil && card.Card != nil && card.Card.IsCompanion() {
				view.costs[card.InstanceID] = e.effectiveCardPlayCost(ps, card)
			}
		}
	}
	return view
}

func (e *Engine) beforeTeamConsume(seat int, action ActionMessage) *teamConsumeCheck {
	if action.Action != "consume" || !e.isTeamGame() || e.State.Phase != PhaseMain ||
		!e.mayPlay(seat) || e.State.PendingAction != nil || e.State.PendingSpell != nil {
		return nil
	}
	partner := seat ^ 1 // Team seats are 0–1 and 2–3.
	if !e.mayPlay(partner) {
		return nil
	}
	// Even a silent trigger can affect subsequent actions. Hidden counters
	// only matter if they actually fire, opening a decision or emitting events.
	for _, ps := range e.State.Players {
		for _, source := range e.ruleSources(ps) {
			if source.Card == nil || !source.IsSetCounter && globalRegistry.HasEffect(source.Card.Number, TriggerOnConsume) {
				return nil
			}
		}
	}
	return &teamConsumeCheck{partner, len(e.log), e.teamPlayOptions(partner)}
}

func (e *Engine) recordTeamMain(seat int, action string, check *teamConsumeCheck) {
	last := e.lastTeamMain
	next := teamMainRevision{seat, action, e.revision, e.revision}
	if check != nil && len(e.log) == check.logStart+1 && e.log[check.logStart].Type == "consume" &&
		e.mayPlay(check.partner) && reflect.DeepEqual(check.before, e.teamPlayOptions(check.partner)) {
		next.unchangedSince = e.revision - 1
		if last.revision == next.unchangedSince && last.seat == seat && last.action == "consume" {
			next.unchangedSince = last.unchangedSince
		}
	}
	e.lastTeamMain = next
}

// The legacy payment decoder accepts omitted values and converts floats to
// integers. Crossing a revision requires an explicit, lossless payment.
func exactTeamPayment(raw any, paid map[string]int) bool {
	if len(paid) == 0 {
		return false
	}
	for element := range paid {
		if !slices.Contains(model.AllElements, element) {
			return false
		}
	}
	switch values := raw.(type) {
	case map[string]any:
		for element, value := range values {
			amount, ok := paid[element]
			if !ok || value != amount && value != float64(amount) {
				return false
			}
		}
		return len(values) == len(paid)
	case map[string]int:
		return maps.Equal(values, paid)
	default:
		return false
	}
}
