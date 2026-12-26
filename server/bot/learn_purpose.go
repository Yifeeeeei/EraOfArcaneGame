package bot

import "sort"

// A spell is learned for something. purpose counts, from public cards, which
// attacks the opponent can make next turn and which of them we cannot stop, so
// the choice follows the board and the opponent's deck.

// threats lists the powers of the attacks to expect next turn, cheapest first.
func (d dawnPosition) threats() []int {
	type strike struct{ power, cost int }
	var list []strike
	load := d.Opponent.loadOf()
	for _, c := range d.Opponent.Skills {
		if c == nil || c.Sorcery || c.DefenseOnly || c.AttackPower <= 0 {
			continue
		}
		power := c.AttackPower
		if c.Number == dawnSpell {
			// Two or three companions a turn make it grow; below 9 it stays silent.
			if power += 3; power < dawnAttackPower {
				continue
			}
		}
		list = append(list, strike{power, sum(c.AttackCost)})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].cost < list[j].cost })
	var out []int
	for _, x := range list {
		if load -= x.cost; load < 0 {
			break
		}
		out = append(out, x.power)
	}
	// Quick decks learn and strike in the same turns; allow for the next spell.
	if h := d.Opponent.Hero; h != nil && (h.Category == "气" || h.Category == "火") && ownTurn(d.state) >= 2 && load >= 3 && len(out) < 4 {
		out = append(out, 3)
	}
	return out
}

func (p player) loadOf() (n int) {
	for _, c := range p.field() {
		if c != nil {
			n += sum(c.Gain)
		}
	}
	return
}

// unstopped counts the threats left when each defender stops the largest it
// can alone and the rest join against the biggest one.
func unstopped(threats, shields []int) int {
	left := append([]int{}, threats...)
	sort.Sort(sort.Reverse(sort.IntSlice(left)))
	have := append([]int{}, shields...)
	sort.Ints(have)
	n := 0
	for _, t := range left {
		hit := true
		for i, h := range have {
			if h >= t {
				have = append(have[:i], have[i+1:]...)
				hit = false
				break
			}
		}
		if !hit {
			continue
		}
		total := 0
		for _, h := range have {
			total += h
		}
		if total >= t && len(have) > 0 {
			have = nil
			continue
		}
		n++
	}
	return n
}

// purpose adds to the score for learning a spell that closes a gap in next
// turn's defence. Only against quick decks: slower ones showed no gain.
func (p *Policy) purpose(d dawnPosition, c *card) int {
	h := d.Opponent.Hero
	if p.plan == nil || p.plan.Purpose == 0 || h == nil || h.Category != "气" && h.Category != "火" || !c.CanDefend || c.Power <= 0 {
		return 0
	}
	var shields []int
	for _, k := range d.You.Skills {
		if k != nil && k.CanDefend && k.DefensePower > 0 {
			shields = append(shields, k.DefensePower)
		}
	}
	threats := d.threats()
	if unstopped(threats, append(shields[:len(shields):len(shields)], c.Power)) < unstopped(threats, shields) {
		return p.plan.Purpose
	}
	return 0
}
