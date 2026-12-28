package bot

import (
	"eraofarcane/game"
	"slices"
	"sort"
)

const (
	stormChimera   = "1321010"
	suSparrow      = "1311101"
	windBreath     = "2321103"
	severedFinger  = "1011103"
	thunderBeast   = "1321006"
	stormWind      = "3321007"
	stormQuickBolt = "3321013"
	stormVortex    = "3321101"
	stormFalcon    = "3321108"
	stormFlower    = "2021101"
)

// storm's discard candidates are also the rider's resource plan.
func airDiscardPriority(s state, c *card) int {
	switch c.Number {
	case windBreath:
		return 200
	case "1321102":
		return 150
	}
	return 6*max(0, sum(c.Cost)-planLoad(s.You)) - stormPlan.keepValue(s, c)
}
func airSingleHit(u *card) int {
	if u.Type == "人物" {
		if u.Life <= 1 {
			return 1000
		}
		return 14 + 20/u.Life
	}
	if u.Life <= 1 || u.Life == 2 && u.Statuses[game.StatusBurn] > 0 {
		return 25 + 17*sum(u.Gain) + 6*u.Attack
	}
	return 4 * sum(u.Gain)
}

// Return a real income move before casting. Source Wind pays for the draw
// during resolution and cannot collect unspent load at that point.
func (d dawnPosition) sourceWindIncome() game.ActionMessage {
	if sum(d.You.Elements) < min(6-len(d.You.Hand), sum(d.available)) {
		for _, in := range incomes(d.state, d.options, nil) {
			if in.gain["气"]+in.gain["无"] > 0 {
				return in.move
			}
		}
	}
	return game.ActionMessage{}
}

func (d dawnPosition) airAggro(moves *dawnMoves, cycled map[string]bool) {
	plan := &stormPlan
	units := d.You.units()
	d.airDiscardFinish(moves)
	throw, junk := 0, 0
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		if c.Number == windBreath || c.Number == "1321102" {
			throw++
		}
		if airDiscardPriority(d.state, c) > plan.w(29) {
			junk++
		}
		score := plan.body(d.state, c)
		switch c.Number {
		case "1321002", "1321003", "1021001", "1321110", "2321007", "1321005", "1021106", "1321102", "1321113", thunderBeast:
		case severedFinger:
			if d.You.Hero == nil || d.Opponent.Hero == nil || d.You.Hero.Life <= d.Opponent.Hero.Life {
				score -= 60
			}
		case stormChimera:
			if len(units) < 3 {
				score -= 60
			}
		case "1321108":
			if len(d.You.Hand) > 3 {
				score -= 60
			}
		case "1011002":
			if ownTurn(d.state) < 5 {
				score -= 60
			}
		case stormFlower:
			if d.You.DeckCount == 0 {
				continue
			}
			score = plan.w(18) + plan.liking(d.state, c) - 7*sum(c.Cost)
		case "2321006":
			if len(units) < 2 {
				continue
			}
			score = plan.w(18) + plan.liking(d.state, c) - 7*sum(c.Cost)
		case suSparrow:
			if d.You.Discarded == 0 && dawnFind(d.You.Hand, stormFlower) == nil {
				continue
			}
			if len(d.Opponent.units()) < 2 {
				score -= 60
			}
		default:
			continue // Thunder Breath is a funding option.
		}
		d.deployContender(moves, c, score)
	}
	for _, c := range units {
		o := d.options[c.ID]
		switch c.Number {
		case "1021106":
			if o.CanPerTurn && len(d.You.Hand) <= 3 && d.You.DeckCount > 0 {
				moves.add(dawnAbility(c, "per_turn"), nil, 352, "富豪补牌")
			}
		case "4311001":
			if !o.CanUltimate {
				continue
			}
			hit := 0
			for _, u := range d.Opponent.units() {
				hit = max(hit, airSingleHit(u))
			}
			if hit >= 1000 {
				moves.add(dawnAbility(c, "ultimate"), nil, 1700, "雷术士肃的绝技收尾")
			} else if hit >= 40 || throw > 0 {
				score := plan.w(28) + hit + 45*min(2, throw) - 12*max(0, 4-len(d.You.Hand))
				moves.add(dawnAbility(c, "ultimate"), nil, score, "利用弃牌收益，造成1点伤害")
			}
		case "1321005":
			if o.CanUltimate && junk > 0 {
				moves.add(dawnAbility(c, "ultimate"), nil, 400+20*junk, "驭风师将余牌转成大气，继续施法")
			}
		}
	}
	if w := dawnFind(d.You.Skills, stormWind); w != nil && len(d.You.Hand) <= 3 && d.You.DeckCount > 0 {
		if o := d.options[w.ID]; o.CanCast && sum(d.available) > sum(o.UseCost) {
			moves.add(dawnCast(w, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, plan.w(7)+plan.liking(d.state, w)-6*sum(o.UseCost), "源力之风补充手牌")
		}
	}
	d.contenderLearn(moves, cycled, plan.learnScores(d))
	d.airQuickSwaps(moves, cycled)
}

// The Su + Sparrow branch of zz_turnkill.go. Our server exposes the
// current discard count directly, so reevaluate it after each decision.
func (d dawnPosition) airDiscardFinish(moves *dawnMoves) {
	foe := d.Opponent.Hero
	y := dawnFind(d.You.Hand, suSparrow)
	if d.Mode == game.ModeTeams || foe == nil || foe.Position == nil || foe.Stealth || foe.Statuses["防止致命"] > 0 || d.Opponent.Shield > 0 || d.Opponent.front() != foe.Position.Row || y == nil || d.space == 0 || !d.options[y.ID].CanSummon || !d.payable(y.Cost) {
		return
	}
	if min(d.You.Discarded, 3) >= foe.Life {
		d.deployContender(moves, y, 1700)
		return
	}
	hero := d.You.Hero
	if hero == nil || !d.options[hero.ID].CanUltimate || 1+min(3, d.You.Discarded+2) < foe.Life {
		return
	}
	air := 0
	for _, c := range d.You.Hand {
		if c != nil && c != y && c.Category == "气" {
			air++
		}
	}
	if air >= 2 {
		moves.add(dawnAbility(hero, "ultimate"), nil, 1700, "肃弃两张牌，再由斯帕罗收尾")
	}
}

// Replace a spent attack only if both learning and casting a fast spell fit
// the budget. A spent Source Wind can also yield its slot late in the game.
func (d dawnPosition) airQuickSwaps(moves *dawnMoves, cycled map[string]bool) {
	var spare, spent []*card
	known := 0
	for _, u := range d.You.Skills {
		if u == nil {
			continue
		}
		known++
		if cycled[u.ID] {
			continue
		}
		if u.Number == stormWind {
			if u.Horizontal || len(d.You.Hand) >= 4 || d.You.DeckCount <= 5 {
				spare = append(spare, u)
			}
		} else if u.Horizontal {
			spent = append(spent, u)
		}
	}
	if known < d.You.SkillSlots {
		return
	}
	sort.SliceStable(spent, func(i, j int) bool { return sum(spent[i].LearnCost) < sum(spent[j].LearnCost) })
	replace := append(spare, spent...)
	for _, c := range d.You.Pool {
		if c == nil || cycled[c.ID] || !d.options[c.ID].CanLearn {
			continue
		}
		o := d.options[c.ID]
		score := stormPlan.w(27) + 8*c.Power + 20*max(0, c.PrintedAttack) - 7*sum(c.LearnCost) + stormPlan.liking(d.state, c)
		options := replace
		if c.Number == stormQuickBolt || c.Number == stormVortex {
			if !d.payable(plus(c.LearnCost, o.UseCost)) {
				continue
			}
		} else {
			if c.Sorcery || c.DefenseOnly || planLoad(d.You) < 9 {
				continue
			}
			options = spare
			score -= 60
		}
		for _, old := range options {
			if slices.Contains(o.LearnReplacementIDs, old.ID) {
				moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": old.ID}), c.LearnCost, score, "换上"+c.Name)
			}
		}
	}
}

func (d dawnPosition) stormOrder(moves dawnMoves) {
	ready, top, finish := 0, 0, false
	var all, cheapest map[string]int
	for _, c := range d.You.Skills {
		if c == nil || c.Horizontal || c.Sorcery {
			continue
		}
		o := d.options[c.ID]
		if !o.CanCast || len(o.Targets) == 0 {
			continue
		}
		ready++
		cost := o.Targets[0].Cost
		all = plus(all, cost)
		if ready == 1 || sum(cost) < sum(cheapest) {
			cheapest = cost
		}
		for _, t := range o.Targets {
			for _, hit := range t.Impacts {
				u := d.Opponent.find(hit.InstanceID)
				if u != nil && hit.Damage > 0 && u.Life == hit.Damage+1 && t.Power+1 > d.enemyDefense && (u.Type == "人物" || sum(u.Gain) >= 2) {
					finish = true
				}
			}
		}
	}
	for _, m := range moves {
		if m.score < 1000 && (m.move.Action == "cast_spell" || m.move.Action == "attack") {
			top = max(top, m.score)
		}
	}
	for i := range moves {
		m := &moves[i]
		c := d.You.find(text(m.move.Data["instance_id"]))
		if c == nil || m.score >= 1000 {
			continue
		}
		switch c.Number {
		case stormFalcon:
			if m.move.Action == "learn_skill" && (finish && d.payable(plus(m.cost, cheapest)) || ready >= 2 && d.payable(plus(m.cost, all))) {
				m.score = max(m.score, top+25)
			}
		case severedFinger, thunderBeast:
			if m.move.Action == "summon" && ready >= 2 && d.payable(plus(m.cost, cheapest)) {
				m.score = max(m.score, top+25)
			}
		case stormFlower:
			if y := dawnFind(d.You.Hand, suSparrow); y != nil && d.payable(plus(m.cost, y.Cost)) {
				m.score = max(420, m.score)
			}
		case suSparrow:
			if f := dawnFind(d.You.Hand, stormFlower); f != nil && d.payable(plus(m.cost, f.Cost)) {
				m.score = min(415, m.score)
			}
		case stormWind:
			w := dawnFind(d.You.units(), "1321005")
			if m.move.Action == "cast_spell" && w != nil && d.options[w.ID].CanUltimate && d.payable(plus(plus(m.cost, all), map[string]int{"气": 2})) {
				m.score = max(m.score, top+20)
			}
		}
	}
}
