package bot

import (
	"eraofarcane/game"
	"math/bits"
)

// killsNext tells whether the cards in sight, with extra learned now, can kill
// the opposing hero next turn through its present board and ready defences.
func (p *Policy) killsNext(d dawnPosition, extra *card) bool {
	hero := d.Opponent.Hero
	if hero == nil || hero.Position == nil || hero.Stealth || hero.Statuses["防止致命"] > 0 {
		return false
	}
	budget := map[string]int{}
	for _, c := range d.You.field() {
		if c != nil && c.Statuses[game.StatusPetrify] == 0 {
			budget = plus(budget, c.Gain)
		}
	}
	var hits []fireHit
	var scorch *card
	add := func(c *card, power int) {
		if c.Category != "火" || c.Sorcery || c.DefenseOnly {
			return
		}
		if c.Number == fireScorch {
			scorch = c
		}
		if c.PrintedAttack > 0 && len(hits) < 8 {
			cost := c.AttackCost
			if c.Scroll {
				cost = c.Cost
			}
			hits = append(hits, fireHit{c, cost, c.PrintedAttack, power})
		}
	}
	if extra != nil {
		add(extra, extra.Power)
	}
	for _, c := range d.You.Skills {
		if c != nil {
			add(c, max(c.Power, c.AttackPower))
		}
	}
	for _, c := range d.You.Hand {
		if c != nil && c.Scroll {
			add(c, c.Power)
		}
	}
	// Their defences are up again by then.
	guard := 0
	for _, c := range d.Opponent.Skills {
		if c != nil && c.CanDefend {
			guard = max(guard, c.DefensePower, c.Power)
		}
	}
	open := hero.Position.Row <= d.Opponent.front()
	for mask := 1; mask < 1<<len(hits); mask++ {
		if bits.OnesCount(uint(mask)) > 3 {
			continue
		}
		cost, damage, lent, ok, best := map[string]int{}, 0, false, true, 0
		for i, h := range hits {
			if mask&(1<<i) == 0 {
				continue
			}
			power := h.power
			if !open && !h.card.Pierce {
				if lent || scorch == nil || h.card == scorch {
					ok = false
					break
				}
				lent, power = true, power+scorch.Power
				cost = plus(cost, scorch.AttackCost)
			}
			if h.card.Number == fireScorch && lent {
				ok = false
				break
			}
			cost = plus(cost, h.cost)
			damage += h.attack
			// One strike may be stopped by their best defence.
			if power <= guard {
				best = max(best, h.attack)
			}
		}
		if !ok || damage-best-d.Opponent.Shield < hero.Life {
			continue
		}
		if _, paid := payment(d.state, budget, cost); paid {
			return true
		}
	}
	return false
}
