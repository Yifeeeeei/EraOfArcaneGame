package bot

import (
	"eraofarcane/game"
	"sort"
)

// The three plans adapt ArcaneCoach's storm, brahma and bigearth openings
// to the published decks. Every action and target comes from our seat's
// observation. Recompute after each consume, response or draw.
func (p *Policy) isContender() bool {
	return p.encounter == "" && (p.profile == AirAggroProfileID || p.profile == BigEarthProfileID || p.profile == TournamentFireProfileID)
}

func (p *Policy) contenderKeep(s state) bool {
	score := 0
	earlyEarth := false
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		switch p.profile {
		case AirAggroProfileID:
			switch c.Number {
			case "1321002", "1321110", "2021101", "1021001":
				score += 3
			case "1321010", "1011103", "1321003", "2321007", "1321108":
				score += 2
			case "2321103", "1321102", "1321113":
				score++
			}
		case BigEarthProfileID:
			switch c.Number {
			case corBear, corDeer, "1421005", "2421014":
				score += 3
				earlyEarth = earlyEarth || s.First != s.You.ID
			case corRoot, corGardener, corSapling, corLizard:
				score += 2
				earlyEarth = true
			case corCommunion, corMerchant, "1421015", "2421002", "1421013":
				score++
			}
		case TournamentFireProfileID:
			switch c.Number {
			case "1121001", "2121001", "1121002":
				score += 3
			case "1021001", "1121108", "2121107":
				score += 2
			case "1121006", "1121014", "2121003":
				score++
			}
		}
	}
	return score >= 5 && (p.profile != BigEarthProfileID || earlyEarth)
}

func (p *Policy) contenderMain(s state, opts map[string]game.DecisionCard) Decision {
	if p.profile == BigEarthProfileID {
		return p.bigEarthMain(s, opts)
	}
	d := newDawnPosition(s, opts)
	air := p.profile == AirAggroProfileID
	var moves dawnMoves
	if air {
		d.available = thunderAvailable(s, opts, "")
		d.airAggro(&moves, p.cycled)
	} else {
		d.tournamentFire(&moves, p.cycled)
	}
	d.contenderAttacks(&moves, air)
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 90 {
		for _, m := range moves {
			var a game.ActionMessage
			var ok bool
			if air {
				if !d.payable(m.cost) {
					continue
				}
				a, ok = p.thunderFund(s, opts, thunderIntent{intent: m.intent})
			} else {
				a, ok = p.fund(s, opts, m.move, m.cost)
			}
			if ok {
				return Decision{a, m.reason}
			}
		}
	}
	return Decision{action("end_turn", nil), "结束回合，保留下轮攻势"}
}

func (d dawnPosition) contenderLearn(moves *dawnMoves, cycled map[string]bool, priorities map[string]int) {
	count := 0
	for _, c := range d.You.Skills {
		if c != nil {
			count++
		}
	}
	for _, c := range d.You.Pool {
		if c == nil || cycled[c.ID] || !d.options[c.ID].CanLearn || priorities[c.Number] <= 0 {
			continue
		}
		score := priorities[c.Number]
		replace := ""
		if count >= d.You.SkillSlots {
			lowest := score - 120
			for _, id := range d.options[c.ID].LearnReplacementIDs {
				old := d.You.find(id)
				if old == nil || cycled[id] || !old.Sorcery && (old.Attack > old.PrintedAttack || old.Number == primalFlame || d.options[id].CanCast) {
					continue
				}
				if rank := priorities[old.Number]; rank < lowest {
					replace, lowest = id, rank
				}
			}
			if replace == "" {
				continue
			}
		}
		moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.LearnCost, score, "学习"+c.Name)
	}
}

// Chimera and dragon each require three load of one element. Prefer spent
// low-value companions, making room on a full board without losing auras.
func (d dawnPosition) deployContender(moves *dawnMoves, c *card, score int) {
	o := d.options[c.ID]
	if score <= 0 {
		return
	}
	switch {
	case o.CanSummon:
		var ids []string
		if c.Number == "1321010" || c.Number == "1111001" {
			var donors []*card
			for _, id := range o.DevourCandidates {
				u := d.You.find(id)
				if u != nil && u.Gain[c.Category] > 0 && !u.Aura && u.Number != "1321010" && u.Number != "1321006" {
					donors = append(donors, u)
				}
			}
			loss := func(u *card) int {
				v := sum(u.Gain)*5 + u.Life + max(0, u.Attack)*3
				if !u.Horizontal {
					v += 5
				}
				if u.Number == "1321002" || u.Number == "1121014" {
					v -= 10
				}
				return v
			}
			sort.SliceStable(donors, func(i, j int) bool { return loss(donors[i]) < loss(donors[j]) })
			load := 0
			for _, u := range donors {
				ids = append(ids, u.ID)
				load += u.Gain[c.Category]
				if load >= 3 {
					break
				}
			}
			if load < 3 {
				return
			}
			if d.payable(c.Cost) {
				for _, u := range donors[:len(ids)] {
					if d.options[u.ID].CanConsume {
						moves.add(action("consume", map[string]any{"instance_id": u.ID}), nil, score+1, "吞噬前先收取"+u.Name+"的负载")
					}
				}
			}
		}
		if pos, ok := thunderPlacement(d.state, c, ids); ok {
			moves.add(action("summon", map[string]any{"instance_id": c.ID, "col": pos.Col, "row": pos.Row, "devour_ids": ids}), c.Cost, score, "召唤"+c.Name)
		}
	case o.CanUseItem && c.Equipment:
		if c.CanPlace {
			moves.add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, score, "装备"+c.Name)
		}
	case o.CanUseItem && !c.Scroll:
		moves.add(action("use_item", map[string]any{"instance_id": c.ID}), c.Cost, score, "使用"+c.Name)
	}
}

func (d dawnPosition) contenderAttacks(moves *dawnMoves, air bool) {
	d.directStrikes(moves)
	passion := dawnFind(d.You.spells(), firePassion)
	chain := d.You.Hero != nil && d.You.Hero.Statuses["梵天火焰命中"] > 0 || passion != nil && passion.Statuses[game.StatusAbilityDuration] > 0
	for _, c := range append(d.You.spells(), d.You.Hand...) {
		if c == nil || c.Sorcery {
			continue
		}
		o := d.options[c.ID]
		if !o.CanCast || c.Scroll && !o.CanUseItem {
			continue
		}
		for _, t := range o.Targets {
			v := d.damageValue(t.Impacts)
			bonus := 0
			for _, hit := range t.Impacts {
				if u := d.Opponent.find(hit.InstanceID); u != nil {
					bonus += min(u.Life, hit.Burn)*35 + min(1, hit.Stun)*sum(u.Gain)*16
					if u.Type == "人物" && hit.Damage > 0 {
						bonus += 65
					}
				}
			}
			if v.points == 0 && bonus == 0 && d.Opponent.Shield == 0 {
				continue
			}
			score := 700 + min(390, 2*v.points+bonus) - 12*sum(t.Cost)
			if air {
				score += 115
				if c.Number == "3321001" && t.ExtraTarget != nil {
					score += 35
				}
			} else if chain {
				// Spend the hit bonuses this turn, before buying more skills.
				score += 420 - 30*sum(t.Cost)
			}
			if c.Scroll && !v.lethal {
				score -= 65
			}
			if c.Number == "2121111" && !v.lethal {
				score -= 200
			}
			var boosts []string
			cost := t.Cost
			if v.lethal {
				score += 1200
			}
			if t.Power <= d.enemyDefense {
				// Trade a cheap opener for the visible defense before spending
				// the stronger spell. Commit boosts to a kill or a large hit.
				score -= 60 + sum(t.Cost)*15
				if v.lethal || v.points >= 65 {
					if paid, ids, ok := d.attackBudget(c, t, 0, nil); ok {
						cost, boosts = paid, ids
						score += 90
					}
				}
			}
			moves.add(dawnCast(c, t, nil, boosts), cost, score, "施放"+c.Name)
		}
	}
}

func (d dawnPosition) directStrikes(moves *dawnMoves) {
	for _, c := range d.You.units() {
		o := d.options[c.ID]
		for _, pos := range o.AttackTargets {
			target := d.Opponent.Units[pos.Col][pos.Row]
			if target == nil {
				continue
			}
			score := 480
			if c.Attack >= target.Life && d.Opponent.Shield == 0 {
				score += 120 + 35*sum(target.Gain)
				if target.Type == "人物" {
					score += 1800
				}
			}
			moves.add(action("attack", map[string]any{"attacker_id": c.ID, "target_col": pos.Col, "target_row": pos.Row}), o.DirectAttackCost, score, c.Name+"攻击前排")
		}
	}
}
