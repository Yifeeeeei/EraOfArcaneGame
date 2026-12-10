package bot

import (
	"encoding/json"
	"eraofarcane/game"
	"maps"
	"sort"
)

func (p *Policy) choose(s state, opts map[string]game.DecisionCard) Decision {
	pa := s.Pending
	if pa == nil {
		return Decision{}
	}
	if p.profile == DreamWaterProfileID {
		if decision, ok := p.dreamChoice(newDreamPosition(s, opts)); ok {
			return decision
		}
	}
	var dawn dawnPosition
	if p.profile == DawnProfileID {
		dawn = newDawnPosition(s, opts)
		if decision, handled := p.dawnSpecialChoice(dawn); handled {
			return decision
		}
	}
	var candidates []map[string]any
	for _, c := range pa.Candidates {
		if c["can_select"] != false && text(c["instance_id"]) != "" {
			candidates = append(candidates, c)
		}
	}
	value := func(c map[string]any) int {
		var ci card
		raw, _ := json.Marshal(c)
		_ = json.Unmarshal(raw, &ci)
		score := p.keepValue(&ci, s)
		if text(c["side"]) == "enemy" || number(c["owner"]) == s.Opponent.ID && c["owner"] != nil {
			score = targetScore(&ci, s, 1, false, false)
		}
		if ci.Type == "人物" {
			score += 100
		}
		if pa.Type == "swordsmanship_teacher_buff" && ci.Position != nil {
			score += 100 - ci.Position.Row*40 + ci.Life*3
		}
		if pa.Type == "discard" || pa.Type == "discard_hand" {
			score = -p.keepValue(&ci, s)
		}
		if pa.Type == "insight_eye_destroy_equipment" {
			if !ci.SetCounter {
				score = -1000
			}
		}
		if p.isThunderlight() {
			score = p.thunderChoiceValue(c, ci, s, score)
		}
		if p.profile == DawnProfileID {
			score = dawn.choiceValue(&ci, c, score)
		}
		if p.profile == DreamWaterProfileID && (pa.Type == "discard" || pa.Type == "discard_hand") {
			score = -dreamHandValue(s, &ci)
		}
		return score
	}
	sort.SliceStable(candidates, func(i, j int) bool { return value(candidates[i]) > value(candidates[j]) })
	count := pa.Min
	if p.isThunderlight() && pa.Type == "thunderlight_warrior_rewards" {
		return p.thunderWarriorChoice(s)
	}
	switch pa.Type {
	case "embers_free_cast_target", "fire_arrow_damage", "nur_eye_fire_damage", "swordsmanship_teacher_buff":
		count = max(count, 1)
	case "spark_moth_reveal":
		count = min(pa.Max, len(candidates))
	case "speckled_sparrow_discard_summon":
		if p.isThunderlight() {
			if _, ok := payment(s, s.You.Elements, pa.Cost); ok {
				count = max(count, 1)
			}
		}
	case "counter_trigger":
		source := asMap(pa.Context["source"])
		if number(pa.Context["source_player"]) == s.Opponent.ID && source != nil {
			life := number(source["current_life"])
			burn := number(asMap(source["statuses"])["点燃"])
			if text(source["type"]) == "人物" || life == 1 && burn == 0 {
				count = 1
			}
		}
	}
	count = min(count, min(pa.Max, len(candidates)))
	// Retry different candidates after authoritative resyncs, retaining the
	// number/uniqueness contracts rather than replaying the same failed payload.
	for variant := 0; variant < max(1, len(candidates)); variant++ {
		selected := []string{}
		for i := 0; i < count; i++ {
			selected = append(selected, text(candidates[(variant+i)%len(candidates)]["instance_id"]))
		}
		if text(pa.UI["unique_by"]) == "side" {
			seen := map[string]bool{}
			selected = nil
			for _, c := range candidates {
				side := text(c["side"])
				if !seen[side] {
					selected = append(selected, text(c["instance_id"]))
					seen[side] = true
				}
				if len(selected) == count {
					break
				}
			}
		}
		data := map[string]any{"selected": selected, "decision_id": pa.ID}
		switch text(pa.UI["kind"]) {
		case "reorder":
			ids := []string{}
			for _, c := range candidates {
				ids = append(ids, text(c["instance_id"]))
			}
			data["top_order"] = ids
			data["bottom_order"] = []string{}
		case "allocation":
			amounts := map[string]int{}
			remaining := number(pa.UI["total"])
			for i, id := range selected {
				n := 1
				if i == 0 {
					n = remaining - len(selected) + 1
				}
				amounts[id] = n
				remaining -= n
			}
			if len(selected) > 0 {
				data["allocations"] = amounts
			}
		case "load_distribution":
			distribution := map[string]any{}
			for _, id := range selected {
				element := "火"
				if p.isThunderlight() {
					element = "气"
				}
				distribution[id] = map[string]int{element: 1}
			}
			data["load_distribution"] = distribution
		case "resource_distribution":
			data["payments"] = []any{}
			for _, id := range selected {
				for _, c := range candidates {
					if text(c["instance_id"]) != id {
						continue
					}
					load := elements(c["payable_load"])
					if sum(load) > 0 {
						for _, e := range []string{"火", "无", "地", "气", "水", "光", "暗"} {
							if load[e] > 0 {
								data["payments"] = append(data["payments"].([]any), map[string]any{"instance_id": id, "amount": 1, "mode": "load", "element": e})
								break
							}
						}
					} else {
						data["payments"] = append(data["payments"].([]any), map[string]any{"instance_id": id, "amount": 1, "mode": "life"})
					}
				}
			}
		}
		cost := pa.Cost
		candidateCost := map[string]int{}
		hasCost := false
		for _, id := range selected {
			for _, c := range candidates {
				if text(c["instance_id"]) == id && c["payment_cost"] != nil {
					hasCost = true
					candidateCost = plus(candidateCost, elements(c["payment_cost"]))
				}
			}
		}
		if hasCost {
			cost = candidateCost
		}
		if len(selected) == 0 {
			cost = nil
		}
		pay, ids, ok := defensivePayment(s, opts, cost, pa.Min > 0)
		if ok {
			data["payment"] = pay
			if pa.Overexert {
				data["overexert_ids"] = ids
			} else if len(ids) > 0 {
				continue
			}
		} else {
			continue
		}
		move := action("resolve_action", data)
		if !p.blocked[Fingerprint(move)] {
			if p.profile == DawnProfileID && pa.Type == "permanent_skill_buff_mode" && len(selected) == 1 {
				if selected[0] == "power" {
					return Decision{move, "大法师选择加威，打开当回合有明确战果的破晓攻击"}
				}
				return Decision{move, "大法师选择加攻，提高破晓整组伤害"}
			}
			return Decision{move, "处理选择：已知效果按策略，其他效果使用合法默认项"}
		}
	}
	if pa.Min == 0 {
		move := action("resolve_action", map[string]any{"selected": []string{}, "decision_id": pa.ID})
		if !p.blocked[Fingerprint(move)] {
			return Decision{move, "放弃无收益或无法支付的可选效果"}
		}
	}
	// A broken/unsupported mandatory callback must never spin forever. This is
	// a visible terminal failure, not a fabricated successful rules resolution.
	return Decision{action("surrender", nil), "AI 异常退出：强制选择的默认方案均被规则拒绝，请保留房间日志"}
}

func (p *Policy) defend(s state, opts map[string]game.DecisionCard) Decision {
	decline := Decision{action("no_defend", nil), "快攻保留进攻技能：此次不防御"}
	if p.isThunderlight() {
		decline.Reason = "雷光保留下一轮资源：此次不防御"
	}
	protected := s.You
	if s.Spell == nil || protected.Hero == nil {
		return decline
	}
	risk, lethal := incomingSpellThreat(s, opts)
	damage := 0
	if s.Spell.Skill != nil {
		damage = max(0, s.Spell.Skill.Attack)
	}
	// Pending spell cards expose printed attack as well as current_attack;
	// state.card uses the latter. Inspect the permitted envelope for that field.
	if damage == 0 && s.Spell.Skill != nil {
		damage = max(0, s.Spell.Skill.PrintedAttack)
	}
	threatensHero := false
	for _, pos := range s.Spell.Affected {
		if pos.Owner == protected.ID && protected.Hero.Position != nil && pos.Col == protected.Hero.Position.Col && pos.Row == protected.Hero.Position.Row {
			threatensHero = true
		}
	}
	// Burn stacks are future one-point ticks, not immediate damage. Reserve
	// life for all outstanding ticks; a successful defense prevents only the
	// new spell's damage/marks, never the marks already on the hero. Shield
	// absorbs spell attack damage only, not current or newly applied burn.
	burn := max(0, protected.Hero.Statuses[game.StatusBurn])
	remaining := protected.Hero.Life - burn
	if threatensHero {
		remaining -= max(0, damage-protected.Shield) + s.IncomingBurn
	}
	impact := opts[protected.Hero.ID].Incoming
	if impact != nil {
		remaining = protected.Hero.Life - impact.Damage - impact.EffectDamage - burn - impact.Burn
		damage = impact.Damage + impact.EffectDamage
	}
	critical := lethal || risk >= 35
	heavyHit := false
	if p.isThunderlight() {
		critical = critical || thunderBoardThreat(s, opts) || threatensHero && remaining <= 2 && (damage > 0 || s.IncomingBurn > 0)
		heavyHit = threatensHero && damage >= 3
	}
	posture := s.Suppressed && impact != nil && (impact.Damage > 0 || impact.Burn > 0)
	if !threatensHero && !critical {
		return decline
	}
	if remaining > 1 && s.IncomingBurn == 0 && !critical && !heavyHit && !posture {
		return decline
	}
	if threatensHero && impact != nil && impact.Damage == 0 && impact.Burn == 0 && !critical {
		return decline
	}
	if s.Mode == game.ModeTeams {
		return p.singleMainDefense(s, opts, max(70, risk), decline)
	}
	var spells []*card
	for _, c := range append(s.You.spells(), s.You.Hand...) {
		if c != nil && opts[c.ID].CanDefend && !c.Sorcery {
			spells = append(spells, c)
		}
	}
	if len(spells) > 12 {
		spells = spells[:12]
	}
	best := 100000
	var result Decision
	preferredPayment := opts
	if p.isThunderlight() {
		front := s.You.front()
		for _, c := range s.You.units() {
			if c.Attack > 0 && c.Position != nil && c.Position.Row == front && opts[c.ID].CanOverexert {
				if len(preferredPayment) == len(opts) {
					preferredPayment = maps.Clone(opts)
				}
				delete(preferredPayment, c.ID)
			}
		}
	}
	for mask := 1; mask < (1 << len(spells)); mask++ {
		power := 0
		cost := map[string]int{}
		ids := []string{}
		scrolls := []string{}
		penalty := 0
		for i, c := range spells {
			if mask&(1<<i) == 0 {
				continue
			}
			power += c.DefensePower
			cost = plus(cost, opts[c.ID].DefenseCost)
			penalty += 5
			if c.Number == "3121109" {
				penalty += 8
			}
			if c.Scroll {
				scrolls = append(scrolls, c.ID)
				penalty += 8
			} else {
				ids = append(ids, c.ID)
			}
		}
		if power < s.defensePower() {
			continue
		}
		allowHero := remaining <= 0 || critical || posture
		pay, overexert, ok := defensivePayment(s, preferredPayment, cost, allowHero)
		if !ok && len(preferredPayment) < len(opts) {
			pay, overexert, ok = defensivePayment(s, opts, cost, allowHero)
		}
		if !ok {
			continue
		}
		penalty += sum(cost)*2 + len(overexert)*8
		for _, id := range overexert {
			if id == s.You.Hero.ID {
				penalty += 30
			}
		}
		budget := 18
		if p.isThunderlight() {
			budget = 26
		}
		if critical || posture {
			budget = 55
		}
		if remaining > 0 && penalty > budget {
			continue
		}
		move := action("defend", map[string]any{"skill_ids": ids, "scroll_ids": scrolls, "boost_ids": []string{}, "overexert_ids": overexert, "payment": pay})
		if penalty < best && !p.blocked[Fingerprint(move)] {
			best = penalty
			result = Decision{move, "比较伤害、负面状态和可用负载后，选择低成本防御"}
		}
	}
	if result.Action.Action != "" {
		return result
	}
	return decline
}
