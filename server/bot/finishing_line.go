package bot

import (
	"eraofarcane/game"
	"maps"
	"slices"
)

// Search only attacks the player can already make. A response can change
// power, costs, or the front row, so return one action and replan on each view.
type finishingHit struct {
	source *card
	direct bool
	target game.DecisionTarget
	cost   map[string]int
	damage int
}

func finishingHits(s state, opts map[string]game.DecisionCard) []finishingHit {
	h := s.Opponent.Hero
	var hits []finishingHit
	for _, c := range s.You.field() {
		if c == nil || c.Attack <= 0 || !slices.Contains(opts[c.ID].AttackTargets, *h.Position) {
			continue
		}
		hits = append(hits, finishingHit{source: c, direct: true, cost: opts[c.ID].DirectAttackCost, damage: c.Attack})
	}
	for _, c := range append(s.You.spells(), s.You.Hand...) {
		if c == nil || c.Sorcery || !opts[c.ID].CanCast || c.Scroll && !opts[c.ID].CanUseItem {
			continue
		}
		// A spell has many possible centres, but only one use. Keep the
		// strongest legal hit including any extra target in the preview.
		best := finishingHit{source: c}
		for _, t := range opts[c.ID].Targets {
			damage := 0
			for _, hit := range t.Impacts {
				if hit.InstanceID == h.ID {
					damage += hit.Damage
				}
			}
			if damage > best.damage || damage == best.damage && sum(t.Cost) < sum(best.cost) {
				best.target, best.damage, best.cost = t, damage, t.Cost
			}
		}
		if best.damage > 0 {
			hits = append(hits, best)
		}
	}
	return hits
}

func publicGuards(s state) (power, count int) {
	enemy, budget := s.Opponent, s.EnemyDefenseLoad
	if budget == nil {
		budget = dawnPublicBudget(enemy)
	} else {
		enemy.Strict = s.EnemyDefenseStrict
	}
	if s.EnemyDefensePower != nil {
		power = *s.EnemyDefensePower
	} else {
		power = dawnPublicDefense(enemy, budget)
	}
	for _, c := range enemy.spells() {
		if dawnReady(c) && c.CanDefend {
			if _, ok := game.DecisionPayment(budget, c.DefenseCost, enemy.Strict, enemy.Light, enemy.LightCost); ok {
				count++
			}
		}
	}
	return
}

func (p *Policy) finishingLine(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	h := s.Opponent.Hero
	if s.Mode == game.ModeTeams || s.Adventure.Node != "" || p.encounter != "" || p.steps >= 95 ||
		h == nil || h.Position == nil || h.Life <= 0 || h.Statuses["防止致命"] > 0 || s.Suppressed {
		return Decision{}, false
	}
	hits := finishingHits(s, opts)
	total := 0
	for _, hit := range hits {
		// The profile knows its own boosts, setup and one-shot mechanics.
		// Use this search only when no single attack can finish the job.
		if hit.damage >= h.Life {
			return Decision{}, false
		}
		total += hit.damage
	}
	if total < h.Life {
		return Decision{}, false
	}

	// At most 1023 sets even with extra skill slots and a hand of scrolls.
	// Charge each visible affordable main defense for the largest blockable
	// blow. This errs on the safe side if two defenses need the same boost.
	slices.SortStableFunc(hits, func(a, b finishingHit) int { return b.damage - a.damage })
	hits = hits[:min(10, len(hits))]
	power, guards := publicGuards(s)
	sources := incomes(s, opts, nil)
	best, first := int(^uint(0)>>1), -1
	var reserve []string
	for mask := 1; mask < 1<<len(hits); mask++ {
		score, damage, blocks, lead := 0, 0, guards, -1
		var attackers []string
		var cost map[string]int
		for i, hit := range hits {
			if mask&(1<<i) == 0 {
				continue
			}
			score += 1 + sum(hit.cost)*2
			if score >= best {
				break
			}
			cost = plus(cost, hit.cost)
			if hit.direct {
				attackers = append(attackers, hit.source.ID)
			}
			if lead < 0 || hit.direct && !hits[lead].direct || hit.direct == hits[lead].direct && sum(hit.cost) < sum(hits[lead].cost) {
				lead = i
			}
			if !hit.direct && blocks > 0 && hit.target.Power <= power {
				blocks--
			} else {
				damage += hit.damage
			}
		}
		if score >= best || damage < h.Life {
			continue
		}
		available := s.You.Elements
		for _, source := range sources {
			if !slices.Contains(attackers, source.source.ID) {
				available = plus(available, source.gain)
			}
		}
		if _, ok := payment(s, available, cost); ok {
			first, best, reserve = lead, score, attackers
		}
	}
	if first < 0 {
		return Decision{}, false
	}
	lead := hits[first]
	var move game.ActionMessage
	if lead.direct {
		move = action("attack", map[string]any{"attacker_id": lead.source.ID, "target_col": h.Position.Col, "target_row": h.Position.Row})
		opts = maps.Clone(opts)
		for _, id := range reserve {
			delete(opts, id)
		}
	} else {
		move = dawnCast(lead.source, lead.target, nil, nil)
	}
	next, ok := p.fund(s, opts, move, lead.cost)
	return Decision{next, "结合直攻和法术，争取本回合击败对方人物"}, ok
}
