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
	// bigearth's Base selects the corrosion policy, including its mulligan.
	if p.profile == BigEarthProfileID {
		return corrosionKeepsHand(s)
	}
	points, cheap, sources := 0, 0, 0
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		points += brahmaPlan.keep[c.Number]
		if sum(c.Cost) <= 3 {
			cheap++
		}
		if sum(c.Cost) <= 2 && sum(c.Gain) > 0 {
			sources++
		}
	}
	if p.profile == TournamentFireProfileID {
		return points >= brahmaPlan.keepAt
	}
	// storm has keep_at=0 and follows genericKeepsHand.
	return sources >= 2 || sources >= 1 && cheap >= 3
}

func (p *Policy) contenderMain(s state, opts map[string]game.DecisionCard) Decision {
	if p.profile == BigEarthProfileID {
		return p.bigEarthMain(s, opts)
	}
	d := newDawnPosition(s, opts)
	air := p.profile == AirAggroProfileID
	var moves dawnMoves
	if air {
		d.contenderAttacks(&moves, &stormPlan)
		d.airAggro(&moves, p.cycled)
		// As in genericMain, only the storm plan has a self-play policy.
		// Rank complete plans before sorting or committing a payment.
		d.stormOrder(moves)
		moves = p.coachRank(d, moves, 100)
	} else {
		d.contenderAttacks(&moves, &brahmaPlan)
		d.tournamentFire(&moves, p.cycled)
	}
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
				if ok && a.Action == "cast_spell" && text(a.Data["instance_id"]) == dawnID(d.You.Skills, "3321007") {
					// Each card costs another air inside resolution.
					if pay := d.sourceWindIncome(); pay.Action != "" && !p.blocked[Fingerprint(pay)] {
						a = pay
					}
				}
			} else {
				a, ok = p.fund(s, opts, m.move, m.cost)
				if ok && (a.Action == "cast_spell" || a.Action == "use_item") && m.followUp == "fire-hit" && s.You.Hero != nil && opts[s.You.Hero.ID].CanUltimate {
					activate := dawnAbility(s.You.Hero, "ultimate")
					if !p.blocked[Fingerprint(activate)] {
						return Decision{activate, "梵天在火焰法术命中前开启绝技"}
					}
				}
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
	if count >= d.You.SkillSlots && d.You.Hero != nil && d.You.Hero.Number == "4311001" {
		return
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
			score += 30 - 24*load - 6*(len(ids)-1)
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

func (d dawnPosition) contenderAttacks(moves *dawnMoves, plan *contenderPlan) {
	d.directStrikes(moves)
	for _, c := range append(d.You.spells(), d.You.Hand...) {
		if c == nil || c.Sorcery || !d.options[c.ID].CanCast || c.Scroll && !d.options[c.ID].CanUseItem {
			continue
		}
		if c.Number == "2121112" && len(d.Opponent.units()) < 2 {
			continue
		}
		for _, t := range d.options[c.ID].Targets {
			v := plan.damage(d, c, t)
			if !v.lethal && (v.points <= 0 || d.Suppressed && d.Opponent.Shield == 0) {
				continue
			}
			send := func(cost map[string]int, boosts []string, score int) {
				if score <= 0 {
					return
				}
				move := dawnCast(c, t, nil, boosts)
				if c.Scroll {
					move.Action = "use_item"
				}
				moves.add(move, cost, score, "施放"+c.Name)
				if c.Category == "火" && (t.Power > d.enemyDefense || len(boosts) > 0) {
					(*moves)[len(*moves)-1].followUp = "fire-hit"
				}
			}
			priority := plan.priority(d, v)
			if t.Power > d.enemyDefense {
				send(t.Cost, nil, priority-4*sum(t.Cost))
				continue
			}
			if c.Scroll || !d.payable(t.Cost) {
				continue
			}
			cost, boosts, ok := d.attackBudget(c, t, 0, nil)
			if ok {
				score := priority - 4*sum(cost) - plan.w(11)*len(boosts)
				if plan == &stormPlan && !v.lethal {
					score -= plan.w(26) * len(boosts)
				}
				send(cost, boosts, score)
			}
			if plan == &stormPlan && (!ok || !v.lethal) {
				send(t.Cost, nil, plan.w(25)+min(120, v.points)-9*sum(t.Cost)-5*t.Power)
			} else if !ok {
				send(t.Cost, nil, plan.w(10)+min(150, v.points)-6*sum(t.Cost)-8*max(0, plan.w(6)-planLoad(d.You)))
			}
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
