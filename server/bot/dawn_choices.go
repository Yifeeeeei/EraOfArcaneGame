package bot

import (
	"eraofarcane/game"
	"sort"
)

// The starter deck carries items absent from the regular Dawn list.
func (d dawnPosition) addExpeditionMoves(moves *dawnMoves) {
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		switch c.Number {
		case "2521001":
			if score := d.bestAlly(func(u *card) int { return d.healValue(u, 2) }); score > 0 && d.options[c.ID].CanUseItem {
				moves.add(action("use_item", map[string]any{"instance_id": c.ID}), c.Cost, score+20, "生命药剂回复伤势")
			}
		case "2521006":
			if c.CanPlace && d.nextLight < 9 {
				moves.add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, 776, "绿玉权杖补光负载")
			}
		case "2521008":
			for _, target := range d.options[c.ID].Targets {
				if d.Opponent.Hero == nil || target.InstanceID != d.Opponent.Hero.ID {
					continue
				}
				move := dawnCast(c, target, nil, nil)
				move.Action = "use_item"
				moves.add(move, target.Cost, d.damageValue(target.Impacts).attackPriority(), "惩戒之箭越过前排")
			}
		}
	}
	if skill := dawnFind(d.You.Skills, dawnMissile); d.dawn == nil && skill != nil && skill.Horizontal && d.options[skill.ID].CanCastAfterReset && d.payable(d.options[skill.ID].UseCost) {
		for _, c := range d.You.units() {
			if c.Number == dawnSunwheel && d.options[c.ID].CanUltimate {
				moves.add(dawnAbility(c, "ultimate"), nil, 715, "日轮法师重置光铸飞弹")
			}
		}
	}
}

func (d dawnPosition) addItemMoves(moves *dawnMoves) {
	if score := d.resetAttackAfter(nil); score > 0 {
		for _, c := range d.You.units() {
			if c.Number == dawnSunwheel && d.options[c.ID].CanUltimate {
				moves.add(dawnAbility(c, "ultimate"), nil, score+30, "日轮法师重置破晓，当前可支付且第二击有战果")
			}
		}
	}
	for _, c := range d.You.Equipment {
		if c == nil || c.Number != dawnBone || !d.options[c.ID].CanPerTurn || d.You.DeckCount < 1 ||
			len(d.You.Hand) >= 4 || d.companions >= 2 || d.nextLight <= 4 && len(d.You.Hand) > 1 {
			continue
		}
		if d.options[c.ID].CanConsume {
			moves.add(action("consume", map[string]any{"instance_id": c.ID}), nil, 575, "黄金龙骨先提供负载，再考虑献祭补牌")
		} else {
			moves.add(dawnAbility(c, "per_turn"), nil, 570, "手牌缺乏后续，献祭黄金龙骨抽牌")
		}
	}
	for _, c := range d.You.Hand {
		if c == nil || !d.options[c.ID].CanUseItem {
			continue
		}
		use := action("use_item", map[string]any{"instance_id": c.ID})
		switch c.Number {
		case dawnRune:
			if c.CanPlace && d.visibleSpellPressure() > 0 {
				moves.add(use, nil, 605, "盖放庇护符文，应对可见法术")
			}
		case dawnAngelPrayer:
			if !d.deckHas(true) {
				continue
			}
			if c.CanPlace && d.visibleSpellPressure() > 0 {
				moves.add(use, nil, 610, "盖放天使之祈祷，等待免费翻取和减费")
			} else if d.space > 0 && len(d.You.Hand) < 5 && d.companions <= 1 {
				normal := action("use_item", map[string]any{"instance_id": c.ID, "normal_use": true})
				moves.add(normal, c.Cost, 510, "天使之祈祷立即补一名光辉精灵")
			}
		case dawnStar:
			if score := d.bestAlly(d.blessValue); score > 0 {
				moves.add(use, c.Cost, score+1, "赐福之孤星为合适的伙伴增加血和光负载")
			}
		case dawnBone:
			if c.CanPlace && (d.nextLight < 9 || d.space <= 2) {
				moves.add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, 494, "装备黄金龙骨补光负载和后续手牌")
			}
		case dawnCrystal:
			if !c.CanPlace || d.Adventure.Node != "" {
				continue
			}
			score := 425
			if d.companions == 0 || d.space == 0 {
				score = 530
			}
			// Equip before the first hit only if both fit the same budget.
			if d.dawn != nil && d.options[d.dawn.ID].CanCast && d.payable(plus(c.Cost, d.options[d.dawn.ID].UseCost)) &&
				len(d.Opponent.units()) > 1 && !d.heroAtRisk() {
				score = 735
			}
			moves.add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, score, "闪耀水晶让群体命中同时晕眩多个敌人")
		case dawnPanacea:
			mode, score := d.panaceaMode(c)
			moves.add(use, c.Cost, score, "万灵药："+dawnPanaceaReason(mode))
		case dawnRebirth:
			d.addRebirth(moves, c, use)
		}
	}
}

func dawnAbility(c *card, abilityType string) game.ActionMessage {
	return action("use_ability", map[string]any{"instance_id": c.ID, "ability_type": abilityType})
}

func (d dawnPosition) addRebirth(moves *dawnMoves, item *card, use game.ActionMessage) {
	if d.space == 0 {
		return
	}
	for _, c := range d.You.Graveyard {
		if c == nil || c.Type != "伙伴" || c.Category != "光" || !d.lastSpaceUseful(c) {
			continue
		}
		budget := plus(item.Cost, c.EntryCost)
		score := d.rebirthValue(c)
		if d.payable(budget) && score > 0 {
			*moves = append(*moves, dawnIntent{intent: intent{use, item.Cost, score, "新生卷轴复活：" + c.Name}, preload: budget})
		}
	}
}

func (d dawnPosition) rebirthValue(c *card) int {
	// The graveyard retains printed entry cost. Revival has its own payment
	// window and cannot use consume once that window opens.
	revived := *c
	revived.Cost = c.EntryCost
	score := d.summonValue(&revived)
	if score == 0 {
		return 0
	}
	return score - 22
}

func (d dawnPosition) panaceaMode(item *card) (string, int) {
	var cost map[string]int
	hand := len(d.You.Hand)
	if item != nil {
		cost = item.Cost
		hand--
	}
	pay, ok := payment(d.state, d.available, cost)
	if !ok {
		return "", 0
	}
	available := plus(d.available, nil)
	for elem, n := range pay {
		available[elem] = max(0, available[elem]-n)
	}
	mode := ""
	best := 0
	for _, u := range d.You.units() {
		score := d.healValue(u, u.MaxLife-u.Life)
		if score >= 650 && score > best {
			mode, best = "heal", score
		}
	}
	if score := d.resetAttackAfter(cost); score > best {
		mode, best = "reset", score
	}
	if hand <= 3 && d.You.DeckCount > 0 && d.companions <= 1 {
		draw := 450 + 24*(3-hand) + 14*min(4, d.You.DeckCount)
		if d.space == 0 {
			draw -= 95
		}
		if draw > best {
			mode, best = "draw", draw
		}
	}
	after := plus(available, map[string]int{"无": 5})
	for _, c := range d.You.Hand {
		if c == nil || !d.options[c.ID].CanSummon || d.space == 0 || d.summonValue(c) < 500 {
			continue
		}
		_, already := payment(d.state, available, c.Cost)
		_, unlocked := payment(d.state, after, c.Cost)
		if score := d.summonValue(c) - 54; !already && unlocked && score > best {
			mode, best = "gain", score
		}
	}
	if d.dawn != nil && d.options[d.dawn.ID].CanCast {
		for _, t := range d.options[d.dawn.ID].Targets {
			value := d.damageValue(t.Impacts)
			if !value.important() || t.Power <= d.enemyDefense {
				continue
			}
			_, already := payment(d.state, available, t.Cost)
			_, unlocked := payment(d.state, after, t.Cost)
			if score := value.attackPriority() - 25; !already && unlocked && score > best {
				mode, best = "gain", score
			}
		}
	}
	return mode, best
}

func dawnPanaceaReason(mode string) string {
	return map[string]string{"heal": "回复重要单位", "draw": "补充手牌", "gain": "补足已计划的元素费用", "reset": "重置破晓"}[mode]
}

func (d dawnPosition) addSelfClear(moves *dawnMoves) {
	if d.space != 0 || d.dawn == nil || d.dawn.AttackPower >= dawnAttackPower || d.heroAtRisk() || d.dawn.Horizontal {
		return
	}
	for _, newcomer := range d.You.Hand {
		if newcomer == nil || !d.options[newcomer.ID].CanSummon || newcomer.Gain["光"] <= 0 {
			continue
		}
		gain := 1
		if newcomer.Number == dawnArchmage {
			gain += 3
		}
		if d.dawn.AttackPower+gain < dawnAttackPower || !d.liveDawnTargets(gain) {
			continue
		}
		for _, skill := range d.You.Skills {
			if skill == nil || skill.Sorcery || skill.Number == dawnSpell || !d.options[skill.ID].CanCast {
				continue
			}
			for _, target := range d.options[skill.ID].FriendlyTargets {
				u := d.You.find(target.InstanceID)
				if u == nil || !d.fodder(u) || u.Position == nil || len(target.Impacts) != 1 ||
					target.Impacts[0].InstanceID != u.ID || target.Impacts[0].Damage < u.Life ||
					!d.payable(plus(plus(newcomer.Cost, target.Cost), d.options[d.dawn.ID].UseCost)) {
					continue
				}
				if _, ok := d.placement(newcomer, u.ID); ok {
					*moves = append(*moves, dawnIntent{
						intent: intent{dawnCast(skill, target, &d.You.ID, nil), target.Cost, 790 - 9*u.Life - 5*sum(target.Cost),
							"满场自打腾位，已预留入场和破晓费用：" + newcomer.Name},
						followUp: newcomer.ID,
					})
				}
			}
		}
	}
}

func (d dawnPosition) preferPower() bool {
	if d.dawn == nil || d.Turn != d.You.ID || !d.ResumesMain {
		return false
	}
	opt := d.options[d.dawn.ID]
	if !opt.CanCastWithMorePower {
		return false
	}
	var refreshFee map[string]int
	if d.dawn.Horizontal {
		var ok bool
		refreshFee, ok = d.refreshFee()
		if !ok {
			return false
		}
	}
	morePower := opt.PowerWithBuff - d.dawn.AttackPower
	powerResult, attackResult := 0, 0
	ready := opt.CanCast || opt.CanCastAfterReset
	for _, t := range opt.Targets {
		value := d.damageValue(t.Impacts)
		_, _, hitsNow := d.attackBudget(d.dawn, t, 0, refreshFee)
		if value.important() && !(ready && hitsNow) {
			if _, _, ok := d.attackBudget(d.dawn, t, morePower, refreshFee); ok {
				powerResult = max(powerResult, value.attackPriority())
			}
		}
		stronger := d.damageValue(t.StrongerImpacts)
		if !stronger.important() {
			continue
		}
		if ready && hitsNow {
			attackResult = max(attackResult, stronger.attackPriority())
			continue
		}
		additional, summonCosts := d.additionalSummons(plus(t.Cost, refreshFee))
		canBuild := additional > 0 && (ready || d.dawn.AttackPower < dawnAttackPower && d.dawn.AttackPower+additional >= dawnAttackPower)
		if canBuild {
			if _, _, ok := d.attackBudget(d.dawn, t, additional, plus(refreshFee, summonCosts)); ok {
				attackResult = max(attackResult, stronger.attackPriority())
			}
		}
	}
	return powerResult > attackResult
}

func (d dawnPosition) additionalSummons(reserve map[string]int) (int, map[string]int) {
	var companions []*card
	for _, c := range d.You.Hand {
		if c != nil && d.options[c.ID].CanSummon && c.Gain["光"] > 0 {
			companions = append(companions, c)
		}
	}
	sort.SliceStable(companions, func(i, j int) bool { return sum(companions[i].Cost) < sum(companions[j].Cost) })
	count := 0
	var costs map[string]int
	for _, c := range companions {
		next := plus(costs, c.Cost)
		if count == d.space || !d.payable(plus(reserve, next)) {
			break
		}
		costs = next
		count++
		if c.Number == dawnTwins && count < d.space && d.payable(plus(plus(reserve, costs), dawnLight(1))) {
			costs = plus(costs, dawnLight(1))
			count++
		}
	}
	return count, costs
}

func (d dawnPosition) keepValue(c *card) int {
	if c == nil {
		return 0
	}
	if c.Type == "伙伴" {
		value := d.summonValue(c)
		if ownTurn(d.state) <= 2 {
			value -= 16 * sum(c.Cost)
		}
		if c.Number == dawnArchmage || c.Number == dawnSunwheel || c.Number == dawnPegasus {
			value += 70
		}
		return value
	}
	switch c.Number {
	case dawnUnity:
		return 475
	case dawnCrystal:
		return 360
	case dawnPanacea:
		return 530
	case dawnRune:
		if d.visibleSpellPressure() > 0 {
			return 545
		}
	case dawnAngelPrayer:
		if d.deckHas(true) {
			return 440
		}
	case dawnRebirth:
		if d.space > 0 {
			return 420
		}
	case dawnBone:
		if c.CanPlace && d.nextLight < 8 {
			return 455
		}
	case dawnStar:
		return d.bestAlly(d.blessValue) - 105
	}
	return 190
}

func (d dawnPosition) choiceValue(c *card, raw map[string]any, fallback int) int {
	pa := d.Pending
	u := d.You.find(c.ID)
	if u == nil {
		u = c
	}
	switch pa.Type {
	case "discard", "discard_hand":
		return -d.keepValue(u)
	case "united_hope_search":
		score := d.summonValue(u) - 12*sum(c.EntryCost)
		if d.companions == 0 && sum(c.EntryCost) <= d.nextLight {
			score += 45
		}
		if d.dawn != nil && d.dawn.AttackPower >= 7 && d.nextLight >= 7 && c.Number == dawnArchmage {
			score += 135
		}
		if d.dawn != nil && d.dawn.AttackPower >= dawnAttackPower && d.nextLight >= 8 && c.Number == dawnSunwheel {
			score += 140
		}
		return score
	case "permanent_skill_buff_target", "ember_witch_power", "reset_skill", "panacea_reset":
		if d.Adventure.Node != "" && pa.Type == "reset_skill" && d.dawn == nil && u.Number == dawnMissile && u.Horizontal {
			return 1900
		}
		if u.Number == dawnSpell {
			return 2000
		}
		if u.Sorcery {
			return -500
		}
		return 20*u.Attack + u.DefensePower
	case "permanent_skill_buff_mode":
		preferred := "attack"
		if d.preferPower() {
			preferred = "power"
		}
		if c.ID == preferred {
			return 1000
		}
		return 0
	case "holy_child_bonus":
		preferred := "gain_light_load"
		if child := d.You.find(text(raw["source_instance_id"])); child != nil && d.healthNeeded(child) == child.Life {
			preferred = "gain_life"
		}
		if c.ID == preferred {
			return 1000
		}
		return 0
	case "life_flower_buff", "lone_star_guardian_life":
		// ArcaneCoach zz_life.go protects against a sudden fire volley.
		if d.Adventure.Node == "" && u.Type == "人物" && d.Opponent.Hero != nil && d.Opponent.Hero.Category == "火" {
			return 1800
		}
		if d.healthNeeded(u) == u.Life {
			if u.Type == "人物" {
				return 1800
			}
			return 1000 + 20*sum(u.Gain)
		}
		if u.Number == dawnChild && !u.UltimateUsed {
			return 950
		}
		return 100 + 15*sum(u.Gain) + u.Life
	case "blessing_of_light", "blessed_lone_star_target":
		return d.blessValue(u)
	case "lone_star_guardian_load":
		return d.blessValue(u) + 20*u.Life
	case "panacea_mode":
		mode, _ := d.panaceaMode(nil)
		if c.ID == mode {
			return 1000
		}
		if c.ID == "draw" && d.You.DeckCount > 0 {
			return 150
		}
		return 0
	case "panacea_heal":
		return d.healValue(u, u.MaxLife-u.Life)
	case "heal_unit":
		return d.healValue(u, 2)
	case "rebirth_scroll":
		return d.rebirthValue(u)
	case "rebirth_scroll_position":
		return d.rebirthPositionValue(raw)
	case "counter_use_mode":
		if c.ID == "set" {
			return 1000
		}
	case "set_counter_from_effect":
		if c.ID == "set" {
			return 1000
		}
		return -d.keepValue(u)
	}
	return fallback
}

func (d dawnPosition) rebirthPositionValue(raw map[string]any) int {
	position := asMap(raw["position"])
	pos := game.Position{Col: number(position["col"]), Row: number(position["row"])}
	reviveID := text(d.Pending.Context["reviving_instance_id"])
	for _, c := range d.You.Graveyard {
		if c != nil && c.ID == reviveID && c.Number == dawnArchmage {
			revived := *c
			revived.Life = max(c.Life, c.MaxLife)
			return d.placementScore(d.You, &revived, pos, d.needsArchmageLoad(&revived))
		}
	}
	front := d.You.front()
	if h := d.You.Hero; h != nil && h.Position != nil && front == h.Position.Row && pos.Row < front {
		return 100 + pos.Row
	}
	return 10*pos.Row + pos.Col
}

func (p *Policy) dawnSpecialChoice(d dawnPosition) (Decision, bool) {
	pa := d.Pending
	switch pa.Type {
	case "counter_trigger":
		for _, candidate := range pa.Candidates {
			id := text(candidate["instance_id"])
			kind := text(candidate["number"])
			value := kind == dawnRune && d.incomingThreat() >= 35 ||
				kind == dawnAngelPrayer && d.deckHas(true) && len(d.You.Hand) <= 7
			if id == "" || !value || candidate["can_select"] == false {
				continue
			}
			pay, ids, ok := defensivePayment(d.state, d.options, pa.Cost, true)
			if ok {
				move := action("resolve_action", map[string]any{"selected": []string{id}, "decision_id": pa.ID, "payment": pay, "overexert_ids": ids})
				if !p.blocked[Fingerprint(move)] {
					return Decision{move, "发动反制：" + text(candidate["name"]) + "，按当前目标和实际费用决定"}, true
				}
			}
		}
		move := action("resolve_action", map[string]any{"selected": []string{}, "decision_id": pa.ID})
		return Decision{move, "破晓光保留无明确收益或无法支付的反制"}, !p.blocked[Fingerprint(move)]
	case "rose_prophet_reorder":
		top, bottom := []string{}, []string{}
		for _, candidate := range pa.Candidates {
			id := text(candidate["instance_id"])
			if id == "" {
				continue
			}
			cost := elements(candidate["elements_cost"])
			_, playable := game.DecisionPayment(d.enemyBudget, cost, d.Opponent.Strict, d.Opponent.Light, d.Opponent.LightCost)
			if playable && text(candidate["type"]) == "伙伴" && sum(elements(candidate["elements_gain"])) > 0 {
				bottom = append(bottom, id)
			} else {
				top = append(top, id)
			}
		}
		move := action("resolve_action", map[string]any{"decision_id": pa.ID, "selected": []string{}, "top_order": top, "bottom_order": bottom})
		return Decision{move, "洛莉将可立即补敌方负载的揭示牌移至牌底"}, !p.blocked[Fingerprint(move)]
	}
	return Decision{}, false
}
