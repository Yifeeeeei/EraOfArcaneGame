package bot

import (
	"encoding/json"
	"eraofarcane/game"
	"maps"
	"slices"
	"sort"
)

func (p *Policy) choose(s state, opts map[string]game.DecisionCard) Decision {
	pa := s.Pending
	if pa == nil {
		return Decision{}
	}
	switch p.profile {
	case CorrosionProfileID:
		if decision, ok := p.corrosionChoice(s, opts); ok {
			return decision
		}
	case RedMoonProfileID:
		if decision, ok := p.redMoonChoice(s, opts); ok {
			return decision
		}
	}
	if pa.Type == "entry_devour" {
		return p.chooseEntryDevour(pa)
	}
	if pa.Type == "divine_fire_rider_spell_bonus" && p.encounter == "" && s.Adventure.Node == "" && (p.profile == "" || p.profile == ProfileID) {
		bonus, _ := newDawnPosition(s, opts).riderBonus(nil)
		for _, c := range pa.Candidates {
			if text(c["instance_id"]) == bonus && c["can_select"] != false {
				move := action("resolve_action", map[string]any{"selected": []string{bonus}, "decision_id": pa.ID})
				if !p.blocked[Fingerprint(move)] {
					return Decision{move, "神火兽骑手：能突破防守时增加攻击，否则补足威力"}
				}
			}
		}
	}
	if pa.Type == "ice_dissolve_boost" {
		return p.chooseIceBoost(s, opts)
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
		if pa.Type == "blood_sand_array_payment" || pa.Type == "rotten_ancient_tree_heart_remove_load" {
			return fieldPaymentValue(&ci, text(c["load_element"]))
		}
		score := p.keepValue(&ci, s)
		if text(c["side"]) == "enemy" || number(c["owner"]) == s.Opponent.ID && c["owner"] != nil {
			score = targetScore(&ci, s, 1, false, false)
		}
		if ci.Type == "人物" {
			score += 100
		}
		if pa.Type == "nur_eye_fire_damage" && text(c["side"]) != "enemy" {
			return -10000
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
		if p.encounter != "" {
			score = p.riverChoice(s, &ci, score)
		}
		return score
	}
	sort.SliceStable(candidates, func(i, j int) bool { return value(candidates[i]) > value(candidates[j]) })
	count := pa.Min
	if p.encounter != "" {
		count = p.adventureChoiceCount(s, candidates)
	}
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
			for _, candidate := range candidates {
				id := text(candidate["instance_id"])
				if slices.Contains(selected, id) {
					distribution[id] = elements(candidate["elements_gain"])
				}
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

// Losing spare life on a companion usually costs less than permanently
// reducing income. Never sacrifice the hero when another payment exists.
func fieldPaymentValue(c *card, element string) int {
	if element == "" {
		if c.Type == "人物" {
			if c.Life <= 1 {
				return -1000
			}
			return c.Life*5 - 22
		}
		if c.Life > 1 {
			return 40 + c.Life - sum(c.Gain)
		}
		return -30 - sum(c.Gain)
	}
	if c.Type == "人物" {
		return -15
	}
	if c.Number == "1421105" { // 失活的根须 regains its load at prayer.
		return 80
	}
	if c.Statuses["冻结"] > 0 || c.Statuses["眩晕"] > 0 {
		return 25
	}
	return 12 - sum(c.Gain)
}

// Restore the attack's declared power or reach the defense threshold.
// Do not spend another card once the goal is met.
func (p *Policy) chooseIceBoost(s state, opts map[string]game.DecisionCard) Decision {
	pa := s.Pending
	goal := number(pa.Context["initial_power"])
	if pa.Context["defending"] == true {
		goal = number(pa.Context["required_power"])
	}
	gap := goal - number(pa.Context["power"])
	best := Decision{action("resolve_action", map[string]any{"decision_id": pa.ID, "selected": []string{}}), "结束强化，保留剩余法术"}
	if gap <= 0 {
		return best
	}
	if pa.Context["defending"] == true {
		possible := 0
		for _, candidate := range pa.Candidates {
			possible += number(candidate["power"])
		}
		if possible < gap {
			return best
		}
	}
	bestScore := 0
	for _, card := range pa.Candidates {
		power := number(card["power"])
		cost := elements(card["payment_cost"])
		if card["can_select"] == false || power <= 0 {
			continue
		}
		pay, units, ok := defensivePayment(s, opts, cost, pa.Overexert)
		if !ok || (!pa.Overexert && len(units) > 0) {
			continue
		}
		data := map[string]any{"decision_id": pa.ID, "selected": []string{text(card["instance_id"])}, "payment": pay}
		if pa.Overexert {
			data["overexert_ids"] = units
		}
		move := action("resolve_action", data)
		score := 20*min(power, gap) - 2*sum(cost) - len(units)
		if score > bestScore && !p.blocked[Fingerprint(move)] {
			bestScore = score
			best = Decision{move, "冰封消解后追加法术强化"}
		}
	}
	return best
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
	penalties := map[string]int{}
	sources := availableDefenseSources(s, opts)
	for _, source := range sources {
		if source.c.Number == "3121109" || source.c.Scroll {
			penalties[source.c.ID] = 8
		}
	}
	eachDefense(sources, func(main *card, boosts []string, cost map[string]int, power int) {
		if power < s.defensePower() {
			return
		}
		penalty := 5*(1+len(boosts)) + penalties[main.ID] + sum(cost)*2
		for _, id := range boosts {
			penalty += penalties[id]
		}
		if penalty >= best {
			return
		}
		allowHero := remaining <= 0 || critical || posture
		pay, overexert, ok := defensivePayment(s, preferredPayment, cost, allowHero)
		if !ok && len(preferredPayment) < len(opts) {
			pay, overexert, ok = defensivePayment(s, opts, cost, allowHero)
		}
		if !ok {
			return
		}
		penalty += len(overexert) * 8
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
		// With both libraries exhausted, spending the whole next turn
		// defending a nonlethal hit just repeats the same exchange. Keep
		// enough upright spells and load to break through on the return.
		if p.isThunderlight() && s.Adventure.Node == "" && s.You.DeckCount == 0 && s.Opponent.DeckCount == 0 &&
			s.Number >= 10 && remaining >= 3 && !lethal {
			budget = min(budget, 25)
		}
		if remaining > 0 && penalty > budget {
			return
		}
		move := defenseAction(main, boosts, overexert, pay)
		if penalty < best && !p.blocked[Fingerprint(move)] {
			best = penalty
			result = Decision{move, "比较伤害、负面状态和可用负载后，选择低成本防御"}
		}
	})
	if result.Action.Action != "" {
		return result
	}
	return decline
}
