package bot

import "eraofarcane/game"

type dreamMoveAdder func(game.ActionMessage, map[string]int, int, string)

func (d dreamPosition) develop(cycled map[string]bool, add dreamMoveAdder) {
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		o := d.opts[c.ID]
		switch {
		case c.Type == "伙伴" && o.CanSummon:
			if pos, ok := dreamPlacement(d.You, c); ok {
				add(dawnSummon(c, pos), c.Cost, d.summonValue(c), "部署："+c.Name)
			}
		case c.Equipment:
			if replace, ok := d.equipmentSlot(c); ok {
				add(action("equip", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.Cost, d.itemValue(c), "装备："+c.Name)
			}
		case o.CanUseItem:
			add(action("use_item", map[string]any{"instance_id": c.ID}), c.Cost, d.itemValue(c), "使用："+c.Name)
		}
	}
	for _, c := range d.You.Pool {
		if c == nil || !d.opts[c.ID].CanLearn || cycled[c.ID] {
			continue
		}
		if replace, ok := d.skillSlot(c); ok {
			add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.LearnCost, d.learnValue(c), "学习："+c.Name)
		}
	}
	for _, c := range d.You.spells() {
		if c != nil && c.Number == dreamDivination && d.opts[c.ID].CanCast && d.You.DeckCount > 0 && len(d.You.Hand) < 5 {
			score := 330
			if len(d.You.Hand) <= 2 || d.nextWater < 5 || d.mind != nil && !d.discounted() && len(d.You.Hand) <= 4 {
				score = 510
			}
			add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), d.opts[c.ID].UseCost, score, "水占术补齐下一步需要的牌")
		}
	}
	for _, c := range d.You.Equipment {
		if c == nil || c.Number != dreamTear || !d.opts[c.ID].CanUltimate || len(d.You.units()) >= 9 {
			continue
		}
		best := 0
		for _, target := range d.You.Graveyard {
			if target != nil && target.Type == "伙伴" {
				best = max(best, d.reviveValue(target))
			}
		}
		if best >= 60 {
			add(dawnAbility(c, "ultimate"), nil, 355+best, "复活仍能提供保护、刷新或主要负载的伙伴")
		}
	}
}

func (d dreamPosition) summonValue(c *card) int {
	cost := sum(c.Cost)
	value := 270 + 25*c.Gain["水"] - 9*cost
	if d.nextWater < 7 {
		value += 70 + 20*c.Gain["水"]
	}
	if len(d.You.units()) >= 8 && c.Gain["水"] <= 1 && d.mind != nil {
		value -= 100
	}
	switch c.Number {
	case dreamDolphin, dreamFish:
		if d.nextWater < 6 {
			value += 130
		}
		if c.Number == dreamFish {
			value += 8
		}
	case dreamWolf:
		if d.nextWater < 7 {
			value += 100
		}
	case dreamPrince:
		if ownTurn(d.state) <= 3 {
			value += 135
		}
	case dreamMermaid:
		if ownTurn(d.state) <= 3 {
			if pos, ok := dreamPlacement(d.You, c); ok && dreamNeighbors(d.You, pos) == 0 {
				return value + 35
			}
		}
		value -= 150
	case dreamSprite:
		best := 0
		for _, grave := range d.You.Graveyard {
			if grave != nil {
				best = max(best, dreamHandValue(d.state, grave))
			}
		}
		value += best - 90
	case dreamGuard:
		if !d.Suppressed && d.pressure > 0 {
			if d.pressure > d.defense || d.You.Hero != nil && d.You.Hero.Life <= 4 {
				return 680
			}
			return 470
		}
		value -= 40
	case dreamMage:
		if d.discounted() {
			value += 140
		}
	case dreamWendy:
		if d.discounted() && d.nextWater >= 7 {
			value += 155
		} else {
			value -= 120
		}
	case dreamAntimage:
		if d.mind != nil && d.nextWater >= 8 {
			value += 135
		}
	case dreamMammoth:
		if d.nextWater < 10 {
			value += 100
		}
	case dreamWhale:
		if d.nextWater < 8 || d.mind == nil || d.pressure > d.defense {
			value -= 110
		} else if len(d.You.Hand) <= 3 {
			value += 90
		}
	case dreamWarlock:
		if len(d.You.units()) > 1 {
			value += 32
		}
	}
	return value
}

func dreamNeighbors(p player, pos game.Position) int {
	count := 0
	for _, offset := range []game.Position{{Col: 1}, {Col: -1}, {Row: 1}, {Row: -1}} {
		other := game.Position{Col: pos.Col + offset.Col, Row: pos.Row + offset.Row}
		if other.Valid() && p.Units[other.Col][other.Row] != nil && p.Units[other.Col][other.Row].Type == "伙伴" {
			count++
		}
	}
	return count
}

func dreamPlacement(p player, c *card) (game.Position, bool) {
	existingFront := p.front()
	best, found := -1000, false
	var chosen game.Position
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			if p.Units[col][row] != nil {
				continue
			}
			pos := game.Position{Col: col, Row: row}
			score := 4*row - 2*dreamNeighbors(p, pos)
			if p.Hero != nil && p.Hero.Position != nil {
				if row < p.Hero.Position.Row && (existingFront < 0 || existingFront >= p.Hero.Position.Row) {
					score += 26
				}
				if col == p.Hero.Position.Col {
					score -= 4
				}
			}
			if c.Number == dreamMermaid {
				score -= 22 * dreamNeighbors(p, pos)
			}
			if row <= existingFront && (c.Number == dreamWendy || c.Number == dreamMage || c.Number == dreamAntimage || c.Number == dreamMermaid) {
				score -= 24
			}
			if row == 0 && (c.Number == dreamMammoth || c.Number == dreamGuard || c.Number == dreamFish) {
				score += 9
			}
			if score > best {
				best, found, chosen = score, true, pos
			}
		}
	}
	return chosen, found
}

func (d dreamPosition) itemValue(c *card) int {
	switch c.Number {
	case dreamHeart:
		if d.pressure > d.defense || d.pressure > 0 && d.You.Hero != nil && d.You.Hero.Life <= 4 {
			return 630
		}
		if d.pressure > 0 {
			return 535
		}
		if d.nextWater < 6 {
			return 440
		}
		return 290
	case dreamBracelet:
		if d.nextWater < 7 {
			return 493
		}
		return 270
	case dreamAria:
		if d.nextWater < 9 && d.pressure <= d.defense {
			return 508
		}
		return 310
	case dreamSpring, dreamMirror:
		if d.mind != nil {
			switch d.opts[d.mind.ID].UseCost["水"] {
			case 3:
				if c.Number == dreamSpring {
					return 715
				}
				return 700
			case 2:
				return 610
			case 1:
				if c.Number == dreamSpring && d.nextWater < 9 {
					return 515
				}
			}
		}
	case dreamWand:
		if d.discounted() && d.nextWater >= 6 {
			return 505
		}
	case dreamLeaf:
		if d.You.DeckCount > 1 && len(d.You.Hand) <= 4 {
			return 473 - 22*len(d.You.Hand)
		}
	case dreamTear:
		for _, dead := range d.You.Graveyard {
			if dead != nil && dead.Type == "伙伴" && len(d.You.units()) < 9 && d.reviveValue(dead) >= 65 {
				return 507
			}
		}
	case dreamBloom:
		if d.You.DeckCount > 1 && len(d.You.Hand) <= 4 {
			return 540
		}
	case dreamMana:
		for _, hand := range d.You.Hand {
			if hand != nil && hand.Cost["无"] > 0 && hand.ID != c.ID {
				return 555
			}
		}
	case dreamRipple:
		return d.rippleTargetScore()
	}
	return 0
}

func (d dreamPosition) equipmentSlot(c *card) (string, bool) {
	if c.CanPlace {
		return "", true
	}
	for _, id := range c.ReplacementIDs {
		old := d.You.find(id)
		if old == nil || old.Number == c.Number && c.Number != dreamAria {
			continue
		}
		switch old.Number {
		case dreamAria:
			if old.Statuses["水之咏叹标记物"] > 0 {
				continue
			}
		case dreamMirror:
			if c.Number != dreamTear || d.itemValue(c) == 0 {
				continue
			}
		case dreamTear:
			if c.Number != dreamMirror || !old.UltimateUsed && d.opts[old.ID].CanUltimate {
				continue
			}
		default:
			continue
		}
		return id, true
	}
	return "", false
}

func dreamStarter(c *card) bool {
	return c != nil && (c.Number == dreamSnow || c.Number == dreamIcicle || c.Number == dreamCold)
}

func (d dreamPosition) learnValue(c *card) int {
	switch c.Number {
	case dreamMind:
		if d.nextWater >= 6 && (d.pressure <= d.defense || d.You.Hero == nil || d.You.Hero.Life >= 5) {
			return 596
		}
		return 360
	case dreamRivers:
		if d.pressure > d.defense || d.You.Hero != nil && d.You.Hero.Life <= 3 {
			return 645
		}
		if d.nextWater >= 5 {
			return 516
		}
		return 392
	case dreamMirrorWall:
		if d.pressure > 0 && (d.defense < 5 || d.You.Hero != nil && d.You.Hero.Life <= 4) {
			return 565
		}
	case dreamDivination:
		if d.You.DeckCount > 1 && (d.nextWater <= 5 || len(d.You.Hand) <= 3) {
			return 421
		}
	case dreamWave:
		if d.discounted() && d.nextWater >= 6 {
			return 480
		}
	case dreamSnow, dreamIcicle, dreamCold:
		for _, skill := range d.You.Skills {
			if dreamStarter(skill) {
				if c.Number == dreamCold && d.pressure > d.defense && d.nextWater >= 7 {
					return 435
				}
				return 0
			}
		}
		if d.mind != nil && d.nextWater >= 6 {
			return map[string]int{dreamSnow: 505, dreamIcicle: 470, dreamCold: 470}[c.Number]
		}
	case dreamDispel:
		if d.nextWater >= 7 && (d.pressure > d.defense && d.defense > 0 || d.discounted() && d.enemyDefense >= 6) {
			return 518
		}
	case dreamDragon:
		if d.nextWater >= 8 && d.pressure > d.defense && d.pressure >= 6 {
			return 510
		}
	case dreamSlash:
		if d.mind != nil && d.nextWater >= 8 && (d.Opponent.Hero != nil && d.Opponent.Hero.Life <= 3 || len(d.Opponent.units()) >= 4) {
			return 465
		}
	}
	return 0
}

func (d dreamPosition) skillSlot(c *card) (string, bool) {
	used := 0
	for _, old := range d.You.Skills {
		if old != nil {
			used++
		}
	}
	if used < d.You.SkillSlots {
		return "", true
	}
	value := d.learnValue(c)
	best, replace := value-35, ""
	for _, id := range d.opts[c.ID].LearnReplacementIDs {
		old := d.You.find(id)
		if old == nil || old.Number == dreamMind || old.Number == dreamRivers || old.Number == dreamWave {
			continue
		}
		if dreamStarter(old) && (c.Number == dreamWave || d.discounted() && !dreamStarter(c)) {
			continue
		}
		rank := d.learnValue(old)
		if rank < best {
			replace, best = id, rank
		}
	}
	return replace, replace != ""
}

func (d dreamPosition) reviveValue(c *card) int {
	switch c.Number {
	case dreamGuard:
		if d.pressure > 0 && !d.Suppressed {
			return 120
		}
	case dreamMage, dreamWendy:
		if d.discounted() {
			return 90
		}
	case dreamDolphin:
		if d.You.Hero != nil && d.You.Hero.Life <= 2 {
			return 80
		}
	}
	return 30 + 13*c.Gain["水"]
}

func (d dreamPosition) discounted() bool {
	return d.mind != nil && sum(d.opts[d.mind.ID].UseCost) < 3
}

func dreamHandValue(s state, c *card) int {
	if c == nil {
		return 0
	}
	value := 35 + 12*c.Gain["水"] - 3*sum(c.Cost)
	switch c.Number {
	case dreamFish, dreamDolphin, dreamPrince, dreamWolf, dreamBracelet:
		if nextWaterSupply(s.You) < 7 {
			value += 43
		}
	case dreamSpring, dreamMirror:
		value += 51
	case dreamHeart, dreamGuard:
		if s.You.Hero != nil && s.You.Hero.Life <= 3 {
			value += 52
		}
	case dreamMage, dreamWendy, dreamWand, dreamAntimage:
		if dawnFind(s.You.Skills, dreamMind) != nil {
			value += 34
		}
	case dreamMermaid:
		if ownTurn(s) > 3 {
			value -= 25
		}
	case dreamLeaf, dreamBloom:
		if len(s.You.Hand) <= 3 {
			value += 35
		}
	}
	return value
}
