package bot

import (
	"eraofarcane/game"
	"maps"
)

// Clone gives a playout its own copy of the policy's turn memory.
func (p *Policy) Clone() *Policy {
	q := *p
	q.blocked, q.cycled = maps.Clone(p.blocked), maps.Clone(p.cycled)
	if q.blocked == nil {
		q.blocked = map[string]bool{}
	}
	return &q
}

// Note records an action this policy did not choose itself.
func (p *Policy) Note(a game.ActionMessage) {
	if a.Action == "learn_skill" && p.cycled != nil {
		p.cycled[text(a.Data["instance_id"])] = true
		p.cycled[text(a.Data["replace_id"])] = true
	}
}
