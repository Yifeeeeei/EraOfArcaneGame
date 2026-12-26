package game

import "slices"

// planningMemo marks look-ahead engines and remembers board scans while an
// observation, a pure query, runs.
type planningMemo struct {
	fast  bool // hand controllers the live view instead of JSON
	pure  bool
	known [2][2]bool
	cards [2][2][]*CardInstance
}

func (m *planningMemo) begin() { m.pure, m.known = true, [2][2]bool{} }
func (m *planningMemo) end()   { m.pure = false }

// PlanningFast switches observations of this engine to the live view.
func (e *Engine) PlanningFast(on bool) { e.planning.fast = on }

func (e *Engine) planningRemember(kind int, ps *PlayerState, scan func(*PlayerState) []*CardInstance) []*CardInstance {
	if !e.planning.pure || ps == nil || ps.PlayerID > 1 || e.State.Players[ps.PlayerID] != ps {
		return scan(ps)
	}
	if !e.planning.known[kind][ps.PlayerID] {
		e.planning.cards[kind][ps.PlayerID] = slices.Clip(scan(ps))
		e.planning.known[kind][ps.PlayerID] = true
	}
	return e.planning.cards[kind][ps.PlayerID]
}

func (e *Engine) getAllFieldCards(ps *PlayerState) []*CardInstance {
	return e.planningRemember(0, ps, e.planningFieldCards)
}

func (e *Engine) ruleSources(ps *PlayerState) []*CardInstance {
	return e.planningRemember(1, ps, func(ps *PlayerState) []*CardInstance {
		cards := e.getAllFieldCards(ps)
		for _, c := range cards {
			if len(c.BoundSkills) > 0 {
				return e.planningRuleSources(ps)
			}
		}
		return cards
	})
}

// Only the light and dark policies read friendly spell targets.
func (e *Engine) planningWantsFriendly(ps *PlayerState) bool {
	return !e.planning.fast || ps.Hero == nil || ps.Hero.Card.Category == "光" || ps.Hero.Card.Category == "暗"
}
