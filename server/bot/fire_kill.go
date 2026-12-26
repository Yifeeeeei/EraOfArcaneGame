package bot

import (
	"eraofarcane/game"
	"maps"
	"math/bits"
)

// Fire kills from an unremarkable board: 焚风 lends pierce to a spell scroll,
// 神火兽骑手 adds a damage to every fire spell and 炎者 one more after a hit.
// Judged one card at a time none of these looks like a kill, so the whole
// sequence is priced here.
const (
	fireScorch = "3121015"
	fireRider  = "1121109"
)

type fireHit struct {
	card          *card
	cost          map[string]int
	attack, power int
}

// fireKill returns the next step of the cheapest sequence that kills the
// opposing hero this turn against its best public defense.
func (p *Policy) fireKill(s state, opts map[string]game.DecisionCard, d dawnPosition) (Decision, bool) {
	hero := s.Opponent.Hero
	if s.You.Hero == nil || s.You.Hero.Category != "火" || hero == nil || hero.Position == nil || hero.Stealth || s.Suppressed ||
		hero.Statuses["防止致命"] > 0 || s.Opponent.warded() {
		return Decision{}, false
	}
	for _, c := range s.Opponent.units() {
		if c.Number == dawnPegasus && c.Statuses[game.StatusPetrify] == 0 {
			return Decision{}, false
		}
	}
	var hits []fireHit
	for _, c := range s.You.Hand {
		if c != nil && c.Scroll && c.Category == "火" && c.PrintedAttack > 0 {
			hits = append(hits, fireHit{c, c.Cost, c.PrintedAttack, c.Power})
		}
	}
	for _, c := range s.You.Skills {
		if dawnReady(c) && c.Category == "火" && c.CanAttack && !c.Sorcery && !c.DefenseOnly && c.PrintedAttack > 0 {
			hits = append(hits, fireHit{c, c.AttackCost, c.PrintedAttack, max(c.Power, c.AttackPower)})
		}
	}
	hits = hits[:min(len(hits), 7)]
	scorch := dawnFind(s.You.Skills, fireScorch)
	if !dawnReady(scorch) {
		scorch = nil
	}
	rider := dawnFind(s.You.Hand, fireRider)
	var spot game.Position
	if rider != nil {
		var ok bool
		if spot, ok = d.spot(rider, ""); !ok {
			rider = nil
		}
	}
	budget := plus(d.available, nil)
	var stores []income
	for _, c := range s.You.Hand {
		if c == nil || storedItem[c.Number] == nil || !opts[c.ID].CanUseItem {
			continue
		}
		if move := action("use_item", map[string]any{"instance_id": c.ID}); !p.blocked[Fingerprint(move)] {
			stores = append(stores, income{c, storedItem[c.Number], move, 5})
			budget = plus(budget, storedItem[c.Number])
		}
	}
	front := s.Opponent.front()
	open := hero.Position.Row <= front
	type plan struct {
		mask, boosted int
		rider, yan    bool
		cost          map[string]int
	}
	var best *plan
	for mask := 1; mask < 1<<len(hits); mask++ {
		if bits.OnesCount(uint(mask)) > 3 {
			continue
		}
		for r := 0; r < 2; r++ {
			if r == 1 && rider == nil {
				continue
			}
			q := plan{mask: mask, boosted: -1, rider: r == 1, cost: map[string]int{}}
			if q.rider {
				q.cost = plus(q.cost, rider.Cost)
			}
			damage, bad, usesScorch := 0, false, false
			for i, h := range hits {
				if mask&(1<<i) == 0 {
					continue
				}
				power := h.power
				if h.card.Number == fireScorch {
					usesScorch = true
				}
				if !open && !h.card.Pierce {
					if q.boosted >= 0 || scorch == nil {
						bad = true
						break
					}
					q.boosted = i
					power += scorch.Power
					q.cost = plus(q.cost, scorch.AttackCost)
				}
				if power <= d.enemyDefense {
					bad = true
					break
				}
				q.cost = plus(q.cost, h.cost)
				damage += h.attack + r
			}
			if bad || usesScorch && q.boosted >= 0 {
				continue
			}
			damage = max(0, damage-s.Opponent.Shield)
			if damage == hero.Life-1 && s.yanReady() {
				q.yan = true
				q.cost = plus(q.cost, map[string]int{"火": 1})
				damage++
			}
			if damage < hero.Life || best != nil && sum(best.cost) <= sum(q.cost) {
				continue
			}
			if _, ok := payment(s, budget, q.cost); ok {
				c := q
				best = &c
			}
		}
	}
	if best == nil {
		return Decision{}, false
	}
	var move game.ActionMessage
	var cost map[string]int
	if best.rider {
		move, cost = dawnSummon(rider, spot), rider.Cost
	} else {
		left := bits.OnesCount(uint(best.mask))
		for i, h := range hits {
			if best.mask&(1<<i) == 0 {
				continue
			}
			pos := *hero.Position
			boosts := []string{}
			cost = h.cost
			if best.boosted == i {
				boosts, cost = []string{scorch.ID}, plus(cost, scorch.AttackCost)
			}
			move = dawnCast(h.card, game.DecisionTarget{Type: "unit", Position: pos}, nil, boosts)
			break
		}
		if best.yan && left == 1 {
			// 炎者 is paid after the hit, so raise that fire first.
			more := move
			more.Data = maps.Clone(move.Data)
			if next, ok := p.fund(s, opts, more, plus(cost, map[string]int{"火": 1})); ok && next.Action != move.Action {
				return Decision{next, "火系斩杀，先备好追加的费用"}, true
			}
		}
	}
	if p.blocked[Fingerprint(move)] {
		return Decision{}, false
	}
	if next, ok := p.fund(s, opts, move, cost); ok {
		return Decision{next, "火系斩杀"}, true
	}
	if len(stores) > 0 {
		return Decision{stores[0].move, "取用储存的能量，准备斩杀"}, true
	}
	return Decision{}, false
}

// riderChoice takes the extra damage while there is something to throw.
func (p *Policy) riderChoice(s state) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != "divine_fire_rider_spell_bonus" {
		return Decision{}, false
	}
	return Decision{action("resolve_action", map[string]any{"selected": []string{"attack"}, "decision_id": pa.ID}), "火焰法术+1攻"}, true
}
