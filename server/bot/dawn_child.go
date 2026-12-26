package bot

import "eraofarcane/game"

// childFirst keeps 神圣之子 ahead of the companions that heal on entering. Its
// first extra life also gives it a load, so a healer played before it is
// wasted. The rules know this; self-play weights sometimes outvoted them.
func (d dawnPosition) childFirst(moves dawnMoves) dawnMoves {
	if c := dawnFind(d.You.units(), dawnChild); c != nil && !c.UltimateUsed {
		return moves
	}
	number := func(a game.ActionMessage) string {
		if a.Action == "summon" {
			for _, c := range d.You.Hand {
				if c != nil && c.ID == text(a.Data["instance_id"]) {
					return c.Number
				}
			}
		}
		return ""
	}
	child, healer := -1, 0
	for i, m := range moves {
		switch number(m.move) {
		case dawnChild:
			if d.payable(m.cost) {
				child = i
			}
		case dawnFlower, dawnGuardian:
			if m.score < 1000 { // not a rescue
				healer = max(healer, m.score)
			}
		}
	}
	if child >= 0 && healer >= moves[child].score {
		moves[child].score = healer + 1
	}
	return moves
}
