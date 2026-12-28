package bot

import (
	"eraofarcane/game"
)

func readyCard(c *card) bool {
	return c != nil && !c.Horizontal && c.Statuses[game.StatusCooldown] == 0 && c.Statuses[game.StatusPetrify] == 0 && c.Statuses[game.StatusSeal] == 0
}

type defenseSource struct {
	c               *card
	main, boost     bool
	cost, boostCost map[string]int
}

func availableDefenseSources(s state, opts map[string]game.DecisionCard) []defenseSource {
	var sources []defenseSource
	for _, c := range append(s.You.spells(), s.You.Hand...) {
		if c == nil || c.Sorcery {
			continue
		}
		opt := opts[c.ID]
		if opt.CanDefend || opt.CanDefenseBoost {
			sources = append(sources, defenseSource{c, opt.CanDefend, opt.CanDefenseBoost, opt.DefenseCost, opt.DefenseBoostCost})
		}
	}
	return sources
}

func defenseAction(main *card, boosts, overexert []string, payment map[string]int) game.ActionMessage {
	mainKey := "skill_ids"
	if main.Scroll {
		mainKey = "scroll_ids"
	}
	return action("defend", map[string]any{mainKey: []string{main.ID}, "boost_ids": boosts, "overexert_ids": overexert, "payment": payment})
}

func eachDefense(sources []defenseSource, visit func(*card, []string, map[string]int, int)) {
	// Published starter decks have ten skills. Very large public skill areas
	// can still be estimated using the first twelve active sources.
	sources = sources[:min(12, len(sources))]
	for i, main := range sources {
		if !main.main {
			continue
		}
		boosts := make([]defenseSource, 0, len(sources))
		for j, c := range sources {
			if elem := main.c.OnlyBoostElement; elem != "" && (!c.c.DefenseOnly || c.c.Category != elem) {
				continue
			}
			if main.c.CanBeBoosted && i != j && c.boost {
				boosts = append(boosts, c)
			}
		}
		for mask := 0; mask < 1<<len(boosts); mask++ {
			cost, power := main.cost, main.c.DefensePower
			var ids []string
			for j, boost := range boosts {
				if mask&(1<<j) != 0 {
					ids = append(ids, boost.c.ID)
					cost = plus(cost, boost.boostCost)
					power += boost.c.DefenseBoostPower
				}
			}
			visit(main.c, ids, cost, power)
		}
	}
}

func publicDefense(p player, available map[string]int) int {
	return estimatePublicDefense(p, available, false)
}

func estimatePublicDefense(p player, available map[string]int, nullifyStrongest bool) int {
	var sources []defenseSource
	boostPower := map[string]int{}
	for _, c := range p.spells() {
		if readyCard(c) && (c.CanDefend || c.CanDefenseBoost) {
			sources = append(sources, defenseSource{c, c.CanDefend, c.CanDefenseBoost, c.DefenseCost, c.DefenseBoostCost})
			boostPower[c.ID] = c.DefenseBoostPower
		}
	}
	best := 0
	eachDefense(sources, func(main *card, boosts []string, cost map[string]int, power int) {
		if nullifyStrongest {
			strongest := main.DefensePower
			for _, id := range boosts {
				strongest = max(strongest, boostPower[id])
			}
			power -= strongest
		}
		if power > best {
			if _, ok := game.DecisionPayment(available, cost, p.Strict, p.Light, p.LightCost); ok {
				best = power
			}
		}
	})
	return best
}

func castAction(c *card, target game.DecisionTarget, owner *int, boosts []string) game.ActionMessage {
	data := map[string]any{"instance_id": c.ID, "target_type": target.Type, "boost_ids": boosts}
	if target.Type == "unit" {
		data["target_col"], data["target_row"] = target.Position.Col, target.Position.Row
	}
	if owner != nil {
		data["target_owner"] = *owner
	}
	if target.Area != "" {
		data["area"] = string(target.Area)
	}
	if target.AreaOrigin != nil {
		data["area_col"], data["area_row"] = target.AreaOrigin.Col, target.AreaOrigin.Row
	}
	if target.ExtraTarget != nil {
		data["extra_target_col"], data["extra_target_row"] = target.ExtraTarget.Col, target.ExtraTarget.Row
	}
	return action("cast_spell", data)
}

func (d combatPosition) attackBudget(c *card, target game.DecisionTarget, powerGain int, reserved map[string]int) (map[string]int, []string, bool) {
	var candidates []*card
	for _, a := range d.You.spells() {
		if c.CanBeBoosted && a != nil && a != c && (a.Number != dawnSpell || c.Number == dawnSpell) && d.options[a.ID].CanAttackBoost {
			candidates = append(candidates, a)
		}
	}
	candidates = candidates[:min(9, len(candidates))]
	var best map[string]int
	var bestIDs []string
	for mask := 0; mask < 1<<len(candidates); mask++ {
		cost, power := plus(target.Cost, nil), target.Power+powerGain
		var ids []string
		for i, a := range candidates {
			if mask&(1<<i) != 0 {
				opt := d.options[a.ID]
				cost = plus(cost, opt.AttackBoostCost)
				power += opt.AttackBoostPower
				ids = append(ids, a.ID)
			}
		}
		if power > d.enemyDefense && d.payable(plus(cost, reserved)) &&
			(best == nil || sum(cost) < sum(best) || sum(cost) == sum(best) && len(ids) < len(bestIDs)) {
			best, bestIDs = cost, ids
			if len(ids) == 0 {
				break
			}
		}
	}
	return best, bestIDs, best != nil
}

func (p *Policy) singleMainDefense(s state, opts map[string]game.DecisionCard, risk int, decline Decision) Decision {
	best, chosen := 10000, decline
	eachDefense(availableDefenseSources(s, opts), func(main *card, boosts []string, cost map[string]int, power int) {
		if power < s.defensePower() {
			return
		}
		pay, sources, ok := defensivePayment(s, opts, cost, true)
		if !ok {
			return
		}
		penalty := 4*sum(cost) + 6*len(sources) + 8*len(boosts)
		if main.Number == dawnSpell {
			penalty += 12
		}

		for _, id := range sources {
			if s.You.Hero != nil && id == s.You.Hero.ID {
				penalty += 13
			}
		}
		move := defenseAction(main, boosts, sources, pay)
		if penalty < best && (risk >= 70 || penalty < risk) && !p.blocked[Fingerprint(move)] {
			best, chosen = penalty, Decision{move, "防守：用同一席的主防和强化覆盖来袭威力"}
		}
	})
	return chosen
}

const dawnSpell = "3511010"
const dawnSunwheel = "1521011"
