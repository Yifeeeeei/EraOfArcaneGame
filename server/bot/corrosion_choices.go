package bot

import (
	"sort"
	"strings"

	"eraofarcane/game"
)

func corrosionGrowthScore(c *card) int {
	score := 10*sum(c.Gain) + c.Life*4
	if c.Position != nil {
		score += 6 * c.Position.Row
	}
	switch c.Number {
	case corDeer:
		score += 62
	case corRoot, corLizard:
		score -= 28
	}
	return score
}

func corrosionPair(units []*card) (host, donor *card) {
	best := -1000
	for _, a := range units {
		if a.Horizontal || !corrosionResettable(a) {
			continue
		}
		for _, b := range units {
			if b == a || b.Type != "伙伴" || b.Category != "地" || b.Horizontal || sum(b.Gain) == 0 {
				continue
			}
			// The abandoned root regrows next prayer. A lizard can instead turn
			// into two new sources even after losing its entire load.
			score := corrosionGrowthScore(a) + 11*sum(b.Gain)
			if b.Number == corRoot || b.Number == corLizard {
				score += 20
			}
			if b.Number == corDeer {
				score -= 40
			}
			if score > best {
				host, donor, best = a, b, score
			}
		}
	}
	return
}

func corrosionLoadCost(c *card, element string) int {
	if c == nil {
		return -500
	}
	if element == "" {
		if c.Type == "人物" {
			if c.Life >= 5 {
				return 22
			}
			return -500
		}
		if c.Life <= 1 {
			if sum(c.Gain) == 0 && len(c.Bound) == 0 {
				return 50
			}
			return -200
		}
		return 55 + 5*c.Life - 4*sum(c.Gain)
	}
	if c.Number == corRoot && sum(c.Gain) == 1 {
		return 180
	}
	score := 44 - 4*sum(c.Gain)
	if c.Horizontal {
		score += 16
	}
	if element == "暗" || c.Number == corDeer {
		score -= 40
	}
	if c.Number == corLizard {
		score += 25
	}
	if c.Type == "人物" {
		score -= 14
	}
	return score
}

func (p *Policy) corrosionChoice(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	pa := s.Pending
	if pa == nil {
		return Decision{}, false
	}
	var candidates []map[string]any
	for _, raw := range pa.Candidates {
		if text(raw["instance_id"]) != "" && raw["can_select"] != false {
			candidates = append(candidates, raw)
		}
	}
	choose := func(ids []string, load map[string]map[string]int) (Decision, bool) {
		data := map[string]any{"decision_id": pa.ID, "selected": ids}
		if load != nil {
			data["load_distribution"] = load
		}
		a := action("resolve_action", data)
		return Decision{a, "腐蚀地选择：" + pa.Type}, !p.blocked[Fingerprint(a)]
	}
	if pa.Type == "natural_communion_distribute" {
		var units []*card
		byID := map[string]map[string]any{}
		for _, raw := range candidates {
			id := text(raw["instance_id"])
			if c := s.You.find(id); c != nil {
				units = append(units, c)
				byID[id] = raw
			}
		}
		a, b := corrosionPair(units)
		if a == nil {
			return Decision{}, false
		}
		total := plus(elements(byID[a.ID]["elements_gain"]), elements(byID[b.ID]["elements_gain"]))
		fixed := elements(byID[b.ID]["fixed_load"])
		for k, v := range fixed {
			total[k] -= v
		}
		return choose([]string{a.ID, b.ID}, map[string]map[string]int{a.ID: total, b.ID: fixed})
	}
	d := newCorrosionPosition(s, opts)
	var ids []string
	ranks := map[string]int{}
	count := max(1, pa.Min)
	for _, raw := range candidates {
		id := text(raw["instance_id"])
		c := s.You.find(id)
		score := 0
		switch pa.Type {
		case "dragon_blood_treant_remove_load", "rotten_ancient_tree_heart_remove_load":
			key, elem, _ := strings.Cut(id, "|")
			score = corrosionLoadCost(s.You.find(key), elem)
		case "blood_sand_array_payment":
			score = corrosionLoadCost(s.You.find(text(raw["source_instance_id"])), text(raw["load_element"]))
		case "natural_echo_remove_load":
			score = corrosionLoadCost(c, "地")
		case "emerald_fruit_element":
			if id == "暗" {
				score = 90
			}
		case "growing_treant_mastery_choice":
			if strings.Contains(id, ":load:") {
				score = 90
			}
		case "natural_growth", "emerald_fruit_target", "blood_rose_contract_host":
			if c != nil {
				score = corrosionGrowthScore(c)
			}
		case "autumn_maple_gem_reset", "regeneration_reset":
			if c == nil || !c.Horizontal || !corrosionResettable(c) {
				continue
			}
			score = 100*sum(c.Gain) + c.Gain["暗"]
		case "cave_elf_pickaxe_kind":
			if (id == "item") == (d.partners >= 3) {
				score = 40
			}
		case "blood_rose_contract_spell":
			switch text(raw["number"]) {
			case corDecay:
				score = 80
			case corEcho:
				score = 70
			case corAge:
				score = 60
			case corStrike:
				score = 50
			}
		case "phantom_lizard_first_position", "phantom_lizard_second_position":
			pos := asMap(raw["position"])
			score = 20 - 8*number(pos["row"]) - absDiff(1, number(pos["col"]))
		case "forest_insight_shuffle_hand", "discard", "discard_hand":
			if c != nil {
				value := d.handScore(c)
				// Partners spent this turn will stand up before the next
				// opportunity to play these cards.
				if c.Number == corCommunion && d.partners >= 2 {
					value = max(value, 755)
				}
				if c.Number == corGem && d.strongest >= 3 {
					value = max(value, 675)
				}
				score = -value
			}
		default:
			return Decision{}, false
		}
		ids = append(ids, id)
		ranks[id] = score
	}
	if count > len(ids) {
		return Decision{}, false
	}
	sort.SliceStable(ids, func(i, j int) bool { return ranks[ids[i]] > ranks[ids[j]] })
	return choose(ids[:count], nil)
}
