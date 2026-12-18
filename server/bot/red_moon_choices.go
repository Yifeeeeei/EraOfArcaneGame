package bot

import (
	"eraofarcane/game"
	"sort"
)

func (p *Policy) redMoonChoice(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	pa := s.Pending
	if pa == nil {
		return Decision{}, false
	}
	d := newMoonPosition(s, opts)
	choices := []card{}
	for _, raw := range pa.Candidates {
		if raw["can_select"] != false && text(raw["instance_id"]) != "" {
			choices = append(choices, dreamCandidate(raw))
		}
	}
	if len(choices) == 0 {
		return Decision{}, false
	}
	var value func(*card) int
	count := 1
	switch pa.Type {
	case "blood_feast_reward":
		heal := d.You.Hero.Life < d.You.Hero.MaxLife && (d.You.Hero.Life <= 2 || d.load >= 8 && sum(d.available) >= 3)
		value = func(c *card) int {
			if c.ID == "heal_hero" && heal || c.ID == "gain_shadow" && !heal {
				return 100
			}
			return 0
		}
	case "robert_black_pine_reward":
		value = func(c *card) int {
			if c.ID == "load" {
				return 100
			}
			return 0
		}
	case "okoru_observe":
		value = d.handValue
		// Looking is free. Draw only if an immediate play is worth losing
		// life, then arrange the remaining cards for future draw phases.
		count = min(1, max(0, d.You.Hero.Life-4-d.You.Hero.Statuses[game.StatusBurn]))
		if len(d.You.Hand) > 2 || sum(d.available) < 2 {
			count = 0
		}
	case "demon_summoner_search":
		value = d.handValue
	case "discard", "discard_hand", "engrave_discard":
		count = pa.Min
		value = func(c *card) int { return -d.handValue(c) }
	case "bloodsuck_buff", "red_moon_devour_life":
		value = func(c *card) int {
			if c.Type == "人物" {
				return 100
			}
			if c.Number == moonPain && c.Life == 1 && d.You.Hero.Life >= 6 {
				return 110
			}
			return sum(c.Gain) * 8
		}
	case "whisper_elf_priest_load":
		value = func(c *card) int {
			score := c.Life * 4
			if c.Position != nil {
				score += c.Position.Row * 10
			}
			if !c.Horizontal {
				score += 12
			}
			return score
		}
	case "scarlet_wings_red_moon_damage":
		value = func(c *card) int {
			if d.You.find(c.ID) != nil {
				if c.Number == moonPain && c.Life >= 2 && c.Used == 0 {
					return 45
				}
				return -100 + d.fodder(c)
			}
			if c.Type == "人物" && c.Life == 1 {
				return 500
			}
			if c.Life == 1 {
				return 100 + sum(c.Gain)*10
			}
			if c.Type == "人物" {
				return 85
			}
			return 53 + sum(c.Gain)*4
		}
	case "blood_rose_seal_mark":
		value = func(c *card) int {
			if c.Type == "人物" {
				return 0
			}
			score := 60 - c.Life*8 + sum(c.Gain)*4
			if c.Position != nil && c.Position.Row == d.Opponent.front() {
				score += 38
			}
			return score
		}
	case "bone_knight_reborn_position":
		value = func(c *card) int {
			if c.Position == nil {
				return 0
			}
			return 30 - 10*c.Position.Row - absDiff(c.Position.Col, 1)
		}
	case "blood_thorn_resummon":
		if len(d.You.units()) >= 9 {
			count = 0
		}
		value = func(*card) int { return 1 }
	case "sacrifice_unit":
		value = d.fodder
	case "demon_contract_sacrifice":
		value = func(c *card) int {
			if c.Type == "人物" {
				return -1000
			}
			return d.exchange(c, d.You.Elements, nil)
		}
	case "demon_contract_destroy":
		value = func(c *card) int {
			return sum(c.Gain)*10 + c.Life + max(0, c.Attack)*5
		}
	default:
		return Decision{}, false
	}
	sort.SliceStable(choices, func(i, j int) bool { return value(&choices[i]) > value(&choices[j]) })
	if pa.Type == "okoru_observe" && value(&choices[0]) < 75 {
		count = 0
	}
	count = min(count, pa.Max, len(choices))
	if count < pa.Min {
		return Decision{}, false
	}
	data := map[string]any{"decision_id": pa.ID}
	selected := []string{}
	for _, c := range choices[:count] {
		selected = append(selected, c.ID)
	}
	data["selected"] = selected
	if pa.Type == "okoru_observe" {
		top, bottom := []string{}, []string{}
		for _, c := range choices[count:] {
			if d.handValue(&c) >= 50 {
				top = append(top, c.ID)
			} else {
				bottom = append(bottom, c.ID)
			}
		}
		data["top_order"], data["bottom_order"] = top, bottom
	}
	move := action("resolve_action", data)
	return Decision{move, "红月暗选择：" + pa.Type}, !p.blocked[Fingerprint(move)]
}

func (d moonPosition) handValue(c *card) int {
	switch c.Number {
	case moonPain, moonKnight:
		return 96
	case moonWand, moonWing, moonCloak, moonElf, moonHusk:
		return 83
	case moonFear, moonChild:
		if d.hasUnit(moonSlave) || d.hasUnit(moonKnight) {
			return 81
		}
		return 24
	case moonWitch, moonBeast:
		if d.load >= 7 {
			return 88
		}
		return 20
	case moonContract, moonSlave:
		return 34
	}
	return 56
}
