package bot

import (
	"encoding/json"
	"eraofarcane/game"
	"sort"
)

func dreamCandidate(raw map[string]any) card {
	var c card
	data, _ := json.Marshal(raw)
	_ = json.Unmarshal(data, &c)
	return c
}

func (p *Policy) dreamChoice(d dreamPosition) (Decision, bool) {
	pa := d.Pending
	var candidates []map[string]any
	for _, c := range pa.Candidates {
		if text(c["instance_id"]) != "" && c["can_select"] != false {
			candidates = append(candidates, c)
		}
	}
	choose := func(selected []string, extra map[string]any) (Decision, bool) {
		if selected == nil {
			selected = []string{}
		}
		data := map[string]any{"selected": selected, "decision_id": pa.ID}
		for k, v := range extra {
			data[k] = v
		}
		if len(selected) > 0 && sum(pa.Cost) > 0 {
			var pay map[string]int
			var ids []string
			var ok bool
			if pa.Overexert {
				pay, ids, ok = defensivePayment(d.state, d.opts, pa.Cost, true)
			} else {
				pay, ok = payment(d.state, d.You.Elements, pa.Cost)
			}
			if !ok {
				return Decision{}, false
			}
			data["payment"] = pay
			if pa.Overexert {
				data["overexert_ids"] = ids
			}
		}
		move := action("resolve_action", data)
		return Decision{move, "幻梦水选择：" + pa.Type}, !p.blocked[Fingerprint(move)]
	}
	best := func(value func(map[string]any) int, threshold int) (Decision, bool) {
		sort.SliceStable(candidates, func(i, j int) bool { return value(candidates[i]) > value(candidates[j]) })
		for _, c := range candidates {
			if pa.Min == 0 && value(c) < threshold {
				break
			}
			if decision, ok := choose([]string{text(c["instance_id"])}, nil); ok {
				return decision, true
			}
		}
		if pa.Min == 0 {
			return choose(nil, nil)
		}
		return Decision{}, false
	}
	byCardValue := func(raw map[string]any) int {
		c := dreamCandidate(raw)
		return dreamHandValue(d.state, &c)
	}
	switch pa.Type {
	case "royal_water_use_cost_reduction":
		return best(func(raw map[string]any) int {
			switch text(raw["number"]) {
			case dreamMind:
				return 100
			case dreamRivers:
				return 50
			case dreamMirrorWall:
				return 40
			case dreamSlash:
				return 30
			}
			return 0
		}, 0)
	case "mind_sea_maze_next_area":
		return best(func(raw map[string]any) int {
			return d.bestTarget(d.NextSpellAreas[text(raw["instance_id"])])
		}, 0)
	case "water_mage_reset_skill", "reset_skill", "treading_wave_reset":
		return best(func(raw map[string]any) int {
			c := d.You.find(text(raw["instance_id"]))
			if c == nil || !c.Horizontal {
				return -100
			}
			o := d.opts[c.ID]
			if c.Number == dreamMind || c.Number == dreamSlash {
				value := 40 + d.bestTarget(o.Targets)
				if _, ok := payment(d.state, d.available, o.UseCost); !ok {
					value -= 75
				}
				if c.Number == dreamMind {
					value += 20
				}
				return value
			}
			if c.Number == dreamRivers || c.Number == dreamMirrorWall {
				if d.pressure > 0 && !d.ResumesMain {
					return 105
				}
				return 30
			}
			if dreamStarter(c) {
				return 35 + d.bestTarget(o.Targets)
			}
			return 0
		}, 0)
	case "coral_wendy_reset_spell":
		return best(func(raw map[string]any) int {
			c := d.You.find(text(raw["instance_id"]))
			if c == nil || !c.Horizontal {
				return 0
			}
			if c.Number == dreamMind || c.Number == dreamSlash {
				o := d.opts[c.ID]
				if _, ok := payment(d.state, d.available, plus(pa.Cost, o.UseCost)); !ok {
					return 0
				}
				// Wendy acts before the defender commits and before the next
				// area is selected. The current target preview is stale here.
				if c.Number == dreamMind && d.You.ID == d.Turn {
					return 100
				}
				score := d.bestTarget(o.Targets)
				for _, source := range d.You.field() {
					if source != nil && (source.Number == dreamMage && d.opts[source.ID].CanUltimate ||
						source.Number == dreamWand && d.opts[source.ID].CanConsume) {
						score -= 20
						break
					}
				}
				return score
			}
			return 0
		}, 24)
	case "mermaid_search_water_companion", "dragon_prince_search":
		return best(func(raw map[string]any) int {
			c := dreamCandidate(raw)
			if pa.Type == "dragon_prince_search" {
				c.Cost = plus(c.Cost, map[string]int{"水": -1})
			}
			return d.searchValue(&c) + d.summonValue(&c)/5
		}, 0)
	case "lost_silverleaf_discard", "discard", "discard_hand":
		if pa.Min == 1 {
			return best(func(raw map[string]any) int { return -byCardValue(raw) }, 0)
		}
	case "water_divination_search":
		searchValue := func(raw map[string]any) int { c := dreamCandidate(raw); return d.searchValue(&c) }
		sort.SliceStable(candidates, func(i, j int) bool { return searchValue(candidates[i]) > searchValue(candidates[j]) })
		selected := []string{}
		if len(candidates) > 0 && pa.Min > 0 {
			selected = append(selected, text(candidates[0]["instance_id"]))
		}
		all := append([]map[string]any(nil), pa.Candidates...)
		sort.SliceStable(all, func(i, j int) bool { return searchValue(all[i]) > searchValue(all[j]) })
		top, bottom := []string{}, []string{}
		for _, raw := range all {
			id := text(raw["instance_id"])
			if id == "" || len(selected) > 0 && id == selected[0] {
				continue
			}
			if searchValue(raw) >= 47 {
				top = append(top, id)
			} else {
				bottom = append(bottom, id)
			}
		}
		return choose(selected, map[string]any{"top_order": top, "bottom_order": bottom})
	case "flower_sea_dream_whale_search":
		return best(func(raw map[string]any) int {
			c := dreamCandidate(raw)
			return d.itemValue(&c)
		}, 0)
	case "mermaid_tear_revive":
		return best(func(raw map[string]any) int {
			c := dreamCandidate(raw)
			return d.reviveValue(&c)
		}, 0)
	case "graveyard_to_deck_top":
		return best(func(raw map[string]any) int {
			c := dreamCandidate(raw)
			return d.recoveryValue(&c)
		}, 0)
	case "mermaid_tear_position":
		bestPos, ok := d.placement(&card{Number: dreamMage})
		if ok {
			return best(func(raw map[string]any) int {
				pos := asMap(raw["position"])
				if pos != nil && number(pos["col"]) == bestPos.Col && number(pos["row"]) == bestPos.Row {
					return 1
				}
				return 0
			}, 0)
		}
	case "ice_dissolve_power_source":
		return best(func(raw map[string]any) int { return number(raw["power"]) }, 0)
	case "dispel_defense_spell":
		return best(func(raw map[string]any) int {
			if raw["opens_hit"] == true {
				return 20 + number(raw["power"])
			}
			return 0
		}, 20)
	case "frost_heart_sacrifice":
		risk := 0
		for _, u := range d.You.units() {
			if hit := d.opts[u.ID].Incoming; hit != nil {
				if hit.Damage >= u.Life {
					risk += 20 + 10*sum(u.Gain)
				} else {
					risk += 8 * hit.Damage
				}
				if u.Type == "人物" && hit.Damage > 0 && u.Life-hit.Damage-u.Statuses[game.StatusBurn]-hit.Burn <= 1 {
					risk += 60
				}
			}
		}
		return best(func(_ map[string]any) int { return risk }, 25)
	case "prevent_lethal_sacrifice":
		protected := d.You.find(text(pa.Context["target_id"]))
		return best(func(raw map[string]any) int {
			if protected == nil {
				return 0
			}
			if protected.Type == "人物" {
				return 100
			}
			value := 10 * sum(protected.Gain)
			switch protected.Number {
			case dreamWendy, dreamAntimage:
				value += 25
			case dreamMage:
				if !protected.UltimateUsed {
					value += 25
				}
			}
			if source := d.You.find(text(raw["instance_id"])); source != nil && d.opts[source.ID].CanOverexert {
				value -= 6
			}
			return value
		}, 20)
	case "dream_ripple_damage":
		var units []*card
		for _, raw := range candidates {
			if c := d.Opponent.find(text(raw["instance_id"])); c != nil {
				units = append(units, c)
			}
		}
		if ids, amounts, score := d.rippleAllocation(units); score > 0 {
			return choose(ids, map[string]any{"allocations": amounts})
		}
	}
	return Decision{}, false
}

func (d dreamPosition) recoveryValue(c *card) int {
	if c.Number == dreamRipple {
		if score := d.rippleTargetScore(); score > 0 {
			return 90 + (score-430)/2
		}
	}
	return d.searchValue(c)
}

func (d dreamPosition) rippleTargetScore() int {
	var targets []*card
	for _, c := range d.Opponent.units() {
		if c.Position != nil && c.Position.Row == d.Opponent.front() {
			targets = append(targets, c)
		}
	}
	_, _, score := d.rippleAllocation(targets)
	if score < 22 {
		return 0
	}
	return 430 + score
}

func (d dreamPosition) rippleAllocation(targets []*card) ([]string, map[string]int, int) {
	var ids []string
	var allocation map[string]int
	best := 0
	for i := range targets {
		for j := i; j < len(targets); j++ {
			for k := j; k < len(targets); k++ {
				amounts := map[string]int{}
				order := []string{}
				for _, unit := range []*card{targets[i], targets[j], targets[k]} {
					if amounts[unit.ID] == 0 {
						order = append(order, unit.ID)
					}
					amounts[unit.ID]++
				}
				t := game.DecisionTarget{}
				shield := d.Opponent.Shield
				for _, id := range order {
					block := min(shield, amounts[id])
					shield -= block
					t.Impacts = append(t.Impacts, game.DecisionImpact{InstanceID: id, EffectDamage: amounts[id] - block})
				}
				if score := d.impactValue(t); score > best {
					ids, allocation, best = order, amounts, score
				}
			}
		}
	}
	return ids, allocation, best
}
