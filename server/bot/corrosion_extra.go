package bot

import "eraofarcane/game"

// The official earth policy only knows its own thirty cards and gives any
// other card no value. These scores let a planned deck's additions compete with them
// on the same scale.

func (d corrosionPosition) extraHand(c *card) int {
	if d.own == nil || !d.own.Extra {
		return 0
	}
	load := sum(c.Gain)
	switch {
	case c.Type == "伙伴" && d.space > 0:
		score := 540 + 90*load - 22*sum(c.Cost) + 40*max(0, c.Attack) + 6*c.Life
		if d.economy.Committed {
			score -= 150
		}
		return max(0, score+12*rating(c.Number, d.state))
	case c.Equipment && load > 0:
		return max(0, 520+90*load-22*sum(c.Cost)+12*rating(c.Number, d.state))
	}
	return 0
}

func (d corrosionPosition) extraLearn(c *card) int {
	if d.own == nil || !d.own.Extra || c.Sorcery {
		return 0
	}
	if c.DefenseOnly {
		if d.underFire && corrosionSpells(d.You) < 2 {
			return 600 + 15*c.Power
		}
		return 0
	}
	return max(0, 420+20*c.Power+90*max(0, c.PrintedAttack)-12*sum(c.LearnCost)+12*rating(c.Number, d.state))
}

// bigFront puts the sturdy companions of a deck without 翡翠永生 in front while
// there is room. The official rule hides every load behind, which suits its
// own small companions but leaves the big ones useless as a wall.
func (d corrosionPosition) bigFront(c *card) (game.Position, bool) {
	if d.own == nil || !d.own.Extra || d.You.Hero == nil || d.You.Hero.Number != "4411003" || c.Life < 3 {
		return game.Position{}, false
	}
	for _, col := range []int{1, 0, 2} {
		if d.You.Units[col][0] == nil {
			return game.Position{Col: col, Row: 0}, true
		}
	}
	return game.Position{}, false
}
