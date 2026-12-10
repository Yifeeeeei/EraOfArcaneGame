package bot

import (
	"eraofarcane/game"
	"fmt"
)

func (p *Policy) thunderChoiceValue(raw map[string]any, c card, s state, score int) int {
	if own := s.You.find(c.ID); own != nil {
		c = *own
	}
	switch s.Pending.Type {
	case "five_color_coral_load":
		if c.ID == "气" || c.ID == "光" {
			return 1000
		}
		return -1000
	case "disarm_destroy_equipment":
		if item := s.Opponent.find(c.ID); item != nil {
			return disarmTargetValue(item)
		}
		return disarmTargetValue(&c)
	case "search_deck":
		items, armor := thunderItems(s)
		_, light, arcane, _ := thunderResources(s)
		switch c.Number {
		case "2321105":
			if armor == 0 && items >= 2 {
				return 1000
			}
			if armor == 0 {
				return 650
			}
			if s.You.Duplicates {
				return 550
			}
			return 120
		case "2021104":
			if light+arcane < 2 {
				return 900
			}
			return 630
		case "2321104", "2321101":
			return 620
		case "2021105":
			if armor > 0 {
				return 700
			}
			return 100
		}
	case "lost_silverleaf_discard", "discard", "discard_hand":
		v := -p.keepValue(&c, s)
		if c.Number == "2321103" {
			v += 150
		}
		if c.Number == "1321102" && s.You.Elements["气"] > 0 && len(s.You.units()) < 9 {
			v += 80
		}
		return v
	case "speckled_sparrow_discard_summon":
		pos := asMap(raw["position"])
		return 100 - number(pos["row"])*30
	case "spell_square_area":
		var col, row int
		if _, err := fmt.Sscanf(c.ID, "square:%d:%d", &col, &row); err == nil {
			value := 0
			for _, u := range s.Opponent.units() {
				if u.Position.Col >= col && u.Position.Col <= col+1 && u.Position.Row >= row && u.Position.Row <= row+1 {
					value += thunderUnitValue(u, s, 1)
				}
			}
			return value
		}
	}
	return score
}

func (p *Policy) thunderWarriorChoice(s state) Decision {
	front := 0
	frontRow := 3
	warriorRow := 3
	for _, c := range s.You.units() {
		frontRow = min(frontRow, c.Position.Row)
		if c.Number == "1321111" && c.Attack <= 0 {
			warriorRow = min(warriorRow, c.Position.Row)
		}
		if c.Type != "人物" && c.Position.Row <= 1 && c.Life >= 2 {
			front++
		}
	}
	air, light, arcane, _ := thunderResources(s)
	canPressure := warriorRow < 3 && warriorRow == frontRow && air+arcane >= 7 && len(s.Opponent.units()) > 0
	selected := []string{}
	for i := 0; i < s.Pending.Min; i++ {
		reward := "air"
		if i == 0 && front < 2 {
			reward = "life"
		} else if light+arcane < 2 {
			reward = "light"
			light++
		} else if canPressure {
			reward = "attack"
		}
		id := fmt.Sprintf("%s#%d", reward, i)
		selected = append(selected, id)
	}
	return Decision{action("resolve_action", map[string]any{"decision_id": s.Pending.ID, "selected": selected}), "雷光战士按前排位置、气光缺口和直接攻击机会选择奖励"}
}

// Only public ready spells and visible resource sources contribute to this
// estimate. Hidden scrolls, reactions and future draws are not inspected.
func publicDefensePower(s state) int {
	if s.EnemyDefensePower != nil {
		return *s.EnemyDefensePower
	}
	available := plus(s.Opponent.Elements, nil)
	for _, c := range s.Opponent.field() {
		if c != nil && !c.Horizontal && c.Statuses["眩晕"] == 0 {
			available = plus(available, c.Gain)
		}
	}
	var spells []*card
	for _, c := range s.Opponent.spells() {
		if c != nil && c.CanDefend && !c.Horizontal && c.Statuses["冷却"] == 0 && c.Statuses["眩晕"] == 0 {
			spells = append(spells, c)
		}
	}
	if len(spells) > 10 {
		spells = spells[:10]
	}
	best := 0
	for mask := 1; mask < 1<<len(spells); mask++ {
		power := 0
		cost := map[string]int{}
		for i, c := range spells {
			if mask&(1<<i) != 0 {
				power += c.DefensePower
				cost = plus(cost, c.DefenseCost)
			}
		}
		if power <= best {
			continue
		}
		if _, ok := game.DecisionPayment(available, cost, s.Opponent.Strict, s.Opponent.Light, s.Opponent.LightCost); ok {
			best = power
		}
	}
	return best
}

func thunderBoostMoves(s state, opts map[string]game.DecisionCard, main *card, target game.DecisionTarget, data map[string]any, score, defense int, lethal bool) []thunderIntent {
	if target.Power > defense || s.Suppressed {
		return nil
	}
	type boost struct {
		id            string
		cost          map[string]int
		power         int
		lightRequired int
	}
	var boosts []boost
	for _, c := range s.You.spells() {
		if c == nil || c.ID == main.ID || !opts[c.ID].CanAttackBoost {
			continue
		}
		cost := opts[c.ID].AttackBoostCost
		lightRequired := 0
		if c.Number == disarmNumber {
			if !thunderSpareLight(s, opts, cost) {
				continue
			}
			cost = thunderLightCost(cost)
			lightRequired = cost["光"]
		}
		boosts = append(boosts, boost{c.ID, cost, opts[c.ID].AttackBoostPower, lightRequired})
	}
	if len(boosts) > 8 {
		boosts = boosts[:8]
	}
	priority := thunderAttack
	if lethal {
		priority = thunderFinish
	}
	available := thunderAvailable(s, opts, "")
	var moves []thunderIntent
	for mask := 1; mask < 1<<len(boosts); mask++ {
		var ids []string
		cost, power, lightRequired := target.Cost, target.Power, 0
		for i, b := range boosts {
			if mask&(1<<i) != 0 {
				ids = append(ids, b.id)
				cost = plus(cost, b.cost)
				power += b.power
				lightRequired += b.lightRequired
			}
		}
		if power <= defense {
			continue
		}
		if pay, ok := thunderPay(s, available, cost); !ok || pay["光"] < lightRequired {
			continue
		}
		copy := map[string]any{}
		for k, v := range data {
			copy[k] = v
		}
		copy["boost_ids"] = ids
		// Once development is spent, a payable spell that can get through
		// ready public defenses is worth more than several easily blocked casts.
		boostScore := score + 80 - len(ids)*15 - max(0, sum(cost)-sum(target.Cost))*3
		moves = append(moves, thunderIntent{
			intent:   intent{action("cast_spell", copy), cost, boostScore, "集中强化：用足以越过已知防御的费用打关键一发"},
			priority: priority, lightRequired: lightRequired,
		})
	}
	return moves
}

func disarmTargetValue(equipment *card) int {
	if equipment == nil || !equipment.Equipment || equipment.SetCounter {
		return 0
	}
	value := 380 + sum(equipment.Gain)*20
	if equipment.Statuses[game.StatusPetrify] == 0 {
		value += max(0, equipment.Attack) * 30
		if equipment.Aura || equipment.HasPerTurn || equipment.HasPrayer {
			value += 35
		}
	}
	return value
}

func bestDisarmTarget(p player) int {
	best := 0
	for _, item := range p.Equipment {
		best = max(best, disarmTargetValue(item))
	}
	return best
}

func thunderBoardThreat(s state, opts map[string]game.DecisionCard) bool {
	items, _ := thunderItems(s)
	if s.Spell.Skill != nil && s.Spell.Skill.Number == disarmNumber && items >= 2 {
		return true
	}
	air, light, arcane, _ := thunderResources(s)
	for _, c := range s.You.units() {
		incoming := opts[c.ID].Incoming
		if c.Type == "人物" || incoming == nil {
			continue
		}
		// With no future draws and enough load after this loss, keeping
		// skills ready for the next attack is worth trading an enabler.
		core := (c.Number == "1321006" || c.Number == "1321010") &&
			(len(s.You.Deck) > 0 || air+arcane-c.Gain["气"]-c.Gain["无"] < 6)
		protect := core ||
			c.Gain["光"] > 0 && light+arcane-c.Gain["光"] <= 0 ||
			c.Gain["气"] > 0 && air+arcane-c.Gain["气"] <= 0
		harm := incoming.Damage + incoming.Burn
		if protect && (harm > 0 && harm+c.Statuses[game.StatusBurn] >= c.Life || incoming.Stun > 0 && !c.Horizontal) {
			return true
		}
	}
	return false
}
