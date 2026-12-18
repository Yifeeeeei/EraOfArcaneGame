package bot

import "eraofarcane/game"

// Choose which attacks actually benefit from spending a second spell as a
// boost. Repeated targets of Natural Echo are evaluated as a single kill.
func (d corrosionPosition) combat(moves *dawnMoves) {
	for _, c := range d.You.spells() {
		if c == nil || c.Sorcery || !d.options[c.ID].CanCast {
			continue
		}
		for _, target := range d.options[c.ID].Targets {
			damage := map[string]int{}
			for _, hit := range target.Impacts {
				damage[hit.InstanceID] += hit.Damage
			}
			var hits []game.DecisionImpact
			for id, amount := range damage {
				hits = append(hits, game.DecisionImpact{InstanceID: id, Damage: amount})
			}
			result := d.damageValue(hits)
			score := 380 + min(330, 3*result.points)
			if len(damage) > 0 && d.Number >= 4 {
				score += 98
			}
			if d.Number >= 6 {
				score += 95
			}
			if d.Opponent.Shield > 0 && target.Damage > 0 {
				score += 70
			}
			switch c.Number {
			case corAge:
				if targetUnit := d.Opponent.find(target.InstanceID); targetUnit != nil {
					score += min(600, 155*sum(targetUnit.Gain))
					if targetUnit.Type == "人物" && sum(targetUnit.Gain) > 0 {
						score += 100
					}
				}
			case corDecay:
				score += 425 + 30*corrosionSpells(d.Opponent)
			case corSand:
				score += 173 + 55*len(hits)
			case corEcho:
				if c.Used == 0 {
					score += 105
				}
				if target.ExtraTarget != nil {
					score += 218
				}
			case corStrike:
				score += 71
			}
			if result.lethal {
				score += 1300
			}
			// Erosion weakens spells and Aging Touch drains load even when
			// damage is prevented. Echo can still trigger the medium engine.
			if result.points == 0 && d.Opponent.Shield == 0 && c.Number != corDecay && c.Number != corAge && c.Number != corEcho {
				continue
			}
			cost, boosts, ok := d.attackBudget(c, target, 0, nil)
			if ok {
				moves.add(dawnCast(c, target, nil, boosts), cost, score-8*sum(cost)-30*len(boosts), "施放"+c.Name+"，按可见防御和命中收益选择目标")
			} else if target.Power > 0 && d.payable(target.Cost) {
				probe := 265 + min(200, result.points)
				if c.Number == corEcho {
					probe = 525 + min(180, result.points)
					if target.ExtraTarget != nil {
						probe += 92
					}
				}
				if c.Number == corAge || c.Number == corDecay || result.lethal {
					probe += 130 + min(230, score/4)
					if (c.Number == corAge && score >= 940) || (c.Number == corDecay && corrosionSpells(d.Opponent) >= 2) {
						probe += 215
					}
				}
				moves.add(dawnCast(c, target, nil, nil), target.Cost, probe, "以"+c.Name+"消耗对手防御")
			}
		}
	}
}

func corrosionResettable(c *card) bool {
	return c.Type == "伙伴" && c.Category == "地" && c.Statuses[game.StatusFreeze] == 0 && c.Statuses[game.StatusStun] == 0 && c.Statuses[game.StatusCooldown] == 0
}

func (d corrosionPosition) supportEarth(moves *dawnMoves) {
	var tapped, ready, growing *card
	for _, c := range d.You.units() {
		if !corrosionResettable(c) {
			continue
		}
		if c.Horizontal {
			if tapped == nil || sum(c.Gain) > sum(tapped.Gain) {
				tapped = c
			}
			if sum(c.Gain) < 4 && (growing == nil || corrosionGrowthScore(c) > corrosionGrowthScore(growing)) {
				growing = c
			}
		} else if d.options[c.ID].CanConsume && (ready == nil || sum(c.Gain) > sum(ready.Gain)) {
			ready = c
		}
	}
	for _, c := range append(d.You.field(), d.You.spells()...) {
		if c == nil {
			continue
		}
		o := d.options[c.ID]
		if o.CanPerTurn {
			switch c.Number {
			case corGardener:
				if c.Statuses["地脉标记"] >= 2 && d.You.DeckCount > 0 {
					moves.add(dawnAbility(c, "per_turn"), nil, 865, "种植园丁消耗标记补牌")
				}
			case corPickaxe:
				if d.You.DeckCount > 0 {
					moves.add(dawnAbility(c, "per_turn"), nil, 854, "地穴精灵矿镐寻找组合牌")
				}
			case corGem:
				if tapped != nil && sum(tapped.Gain) >= 2 && c.Statuses["秋枫宝钻标记物"] > 0 && d.needRefresh(tapped, nil) {
					moves.add(dawnAbility(c, "per_turn"), nil, 812, "秋枫宝钻重置高负载伙伴")
				}
			case corEcho:
				if c.Horizontal && c.Used == 0 && o.CanCastAfterReset && d.payable(o.UseCost) {
					root := dawnFind(d.You.units(), corRoot)
					canRestore := root != nil && root.Gain["地"] == 1
					if !canRestore && d.earth <= 4 {
						continue
					}
					// Reserve a spendable earth before paying the permanent cost.
					move := dawnAbility(c, "per_turn")
					if canRestore && d.options[root.ID].CanConsume {
						move = action("consume", map[string]any{"instance_id": root.ID})
					} else if _, ok := payment(d.state, d.You.Elements, o.UseCost); !ok {
						for _, in := range d.sources {
							if in.gain["地"] > 0 {
								move = in.move
								break
							}
						}
					}
					moves.add(move, nil, 831, "收取闲置负载后重置自然回响，追加第二个目标")
				}
			}
		}
		if !o.CanCast || !c.Sorcery {
			continue
		}
		cast := dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil)
		switch c.Number {
		case corReset:
			if tapped != nil && (sum(tapped.Gain) > sum(o.UseCost) || tapped.Gain["暗"] > 0 && d.available["暗"] == 0) && d.needRefresh(tapped, o.UseCost) {
				moves.add(cast, o.UseCost, 818, "再生之力重置负载最高的伙伴，再次获得元素")
			}
		case corGrowth:
			if growing != nil {
				score := 688
				if d.strongest < 3 || growing.Number == corDeer || d.Number <= 3 {
					score = 837
				}
				moves.add(cast, o.UseCost, score, "自然生长强化即将重置的伙伴")
			} else if ready != nil && sum(ready.Gain) > 0 && sum(ready.Gain) < 4 && d.payable(o.UseCost) {
				moves.add(action("consume", map[string]any{"instance_id": ready.ID}), nil, 525, "横置伙伴，为自然生长准备目标")
			}
		case corInsight:
			if d.partners == 0 {
				continue
			}
			score := 0
			if d.You.DeckCount > 0 && len(d.You.Hand) > 0 {
				score = 355
			}
			if deer := dawnFind(d.You.units(), corDeer); deer != nil && deer.Used == 0 {
				score = 842
			}
			if lizard := dawnFind(d.You.units(), corLizard); lizard != nil && d.options[lizard.ID].CanConsume && d.space > 0 {
				score = max(score, 605)
			}
			moves.add(cast, o.UseCost, score, "森之洞察调整手牌并触发灵媒联动")
		}
	}
}

func (d corrosionPosition) needRefresh(host *card, fee map[string]int) bool {
	// Hold the two gem charges until the second harvest can fund another play.
	after := plus(d.available, host.Gain)
	unlocks := func(cost map[string]int) bool {
		_, ok := payment(d.state, after, plus(fee, cost))
		return ok && !d.payable(cost)
	}
	var casts []map[string]int
	for _, list := range [][]*card{d.You.spells(), d.You.Pool, d.You.Hand} {
		for _, c := range list {
			if c == nil {
				continue
			}
			o := d.options[c.ID]
			var cost map[string]int
			switch {
			case o.CanCast && !c.Sorcery:
				cost = o.UseCost
				// Two affordable spells may still require refreshing before
				// the first cast, or the reset fee will no longer be available.
				for _, other := range casts {
					if unlocks(plus(other, cost)) {
						return true
					}
				}
				casts = append(casts, cost)
			case o.CanLearn && d.earthLearn(c) > 0:
				cost = c.LearnCost
			case (o.CanSummon && d.space > 0 || o.CanUseItem || c.Equipment && c.CanPlace) && d.handScore(c) > 0:
				cost = c.Cost
			default:
				continue
			}
			if unlocks(cost) {
				return true
			}
		}
	}
	return false
}
