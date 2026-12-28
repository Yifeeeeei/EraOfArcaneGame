package bot

import (
	"eraofarcane/game"
	"maps"
)

func (d dreamPosition) impactValue(t game.DecisionTarget) int {
	value := 0
	front := d.Opponent.front()
	behindFront := d.Opponent.Hero != nil && d.Opponent.Hero.Position != nil && d.Opponent.Hero.Position.Row > front
	finishControl := d.mind != nil && d.discounted() && d.nextWater >= 8
	for _, hit := range t.Impacts {
		unit := d.Opponent.find(hit.InstanceID)
		if unit == nil {
			continue
		}
		damage := hit.Damage + hit.EffectDamage
		if unit.Number == dawnPegasus && damage > 0 && unit.Statuses[game.StatusPetrify] == 0 {
			// Keep successive area centres on the protector. Stunning the
			// front row while the opponent heals it never opens a kill.
			value += 135
		}
		blocker := behindFront && unit.Position != nil && unit.Position.Row == front && !unit.Stealth
		if damage > 0 && damage >= unit.Life {
			if unit.Type == "人物" {
				return 500
			}
			value += 29 + 10*sum(unit.Gain) + 5*max(0, unit.Attack)
			if blocker {
				value += 24
			}
			continue
		}
		value += spellStatusLoss(unit, hit, d.opts[unit.ID].CanOverexert)
		if unit.Type == "人物" {
			value += 14 * damage
			if finishControl && damage > 0 {
				// The area can be changed after each cast. Keep the enemy
				// hero in the selected shape while wearing down the board.
				value += 32 * damage
			}
			if unit.Life-damage <= 3 {
				value += 24 * damage
			}
		} else {
			value += 3 * damage
			if blocker && finishControl {
				value += damage * max(5, 26-6*unit.Life)
			}
		}
	}
	return value
}

func (d dreamPosition) bestTarget(targets []game.DecisionTarget) int {
	best := 0
	for _, t := range targets {
		value := d.impactValue(t)
		if t.Power <= d.enemyDefense {
			value /= 2
		}
		best = max(best, value)
	}
	return best
}

func (d dreamPosition) attackMoves(add dreamMoveAdder) {
	for _, c := range d.You.spells() {
		if c == nil || c.Sorcery || !d.opts[c.ID].CanCast {
			continue
		}
		for _, target := range d.opts[c.ID].Targets {
			value := d.impactValue(target)
			if c.Number == dreamMind {
				follow := d.mindFollowup(target.Cost)
				if value == 0 && (d.mindActive || follow > 0) {
					value = shieldPressure(d.state, target)
				}
				if value == 0 {
					continue
				}
				// A blocked opening shot spends the once-per-match choice of
				// area. Only offer it with a funded answer or a second cast.
				base := 385
				switch {
				case target.Power > d.enemyDefense && value >= 500:
					base = 1350
				case d.mindActive:
					base = 705
				case follow > 0:
					base = 565 + 30*min(3, follow)
				case target.Power > d.enemyDefense:
					base += 55
				}
				if target.Power > d.enemyDefense || follow > 0 || d.mindActive && value >= 18 {
					add(dawnCast(c, target, nil, nil), target.Cost, base+value, "用心海迷离切断可见的行动与负载")
				} else if reserve := d.dispelReserve(target); reserve != nil {
					add(dawnCast(c, target, nil, nil), target.Cost, max(base, 490)+value, "先留费用用冰封消解拆掉最强防御来源", reserve)
				}
				if reserve := d.wendyReserve(target.Cost); reserve != nil && (value >= 24 || target.Power <= d.enemyDefense) {
					add(dawnCast(c, target, nil, nil), target.Cost, base+value+48, "用心海迷离打开雯迪连发窗口", reserve)
				}
				for _, boost := range d.You.spells() {
					if boost != nil && boost != c && d.opts[boost.ID].CanAttackBoost && target.Power <= d.enemyDefense && target.Power+d.opts[boost.ID].AttackBoostPower+waterBoost(c, boost) > d.enemyDefense && value >= 15 {
						add(dawnCast(c, target, nil, []string{boost.ID}), plus(target.Cost, d.opts[boost.ID].AttackBoostCost), max(base+5, 465)+value, "强化恰好跨过公开防御威力")
					}
				}
				continue
			}
			if value >= 500 && target.Power > d.enemyDefense {
				add(dawnCast(c, target, nil, nil), target.Cost, 1350, "公开防御过不了斩杀法术")
				continue
			}
			if dreamStarter(c) && d.supportSpellCompletesHeroFinish(target) {
				add(dawnCast(c, target, nil, nil), target.Cost, 940, "先用低费法术补伤害，留足心海迷离收尾")
				continue
			}
			if d.waveRefreshCost(c) > 0 && d.mind != nil && d.mind.Horizontal && d.opts[d.mind.ID].CanCastAfterReset {
				follow := plus(target.Cost, d.waveAdjustedMindCost(c))
				if _, ok := payment(d.state, d.available, follow); ok && d.bestTarget(d.opts[d.mind.ID].Targets) > 0 {
					add(dawnCast(c, target, nil, nil), target.Cost, 690+min(45, value), "用低费法术触发踏浪术并留足下一发心海迷离")
				}
			}
			followup := d.mindActive && dreamStarter(c) && c.Attack > 0
			if d.Adventure.Node == "" && dreamStarter(c) && d.mind == nil && value >= 32 && target.Power > d.enemyDefense && d.nextWater >= 6 {
				add(dawnCast(c, target, nil, nil), target.Cost, 355+value, "趁对方缺少防守，用小法术打掉负载")
			}
			if value >= 44 && d.nextWater >= 8 && target.Power > d.enemyDefense && (c.Number == dreamSlash || c.Number == dreamDragon || followup) {
				add(dawnCast(c, target, nil, nil), target.Cost, 405+value, "处理可见威胁或补人物伤害")
			}
		}
	}
	for _, unit := range d.You.units() {
		if unit.Number != dreamWendy {
			continue
		}
		for _, pos := range d.opts[unit.ID].AttackTargets {
			target := d.Opponent.Units[pos.Col][pos.Row]
			if target == nil {
				continue
			}
			damage := unit.Attack
			if damage <= 0 || damage < target.Life && (target.Type != "人物" || !d.mindActive) {
				continue
			}
			score := 390 + 19*sum(target.Gain)
			if target.Type == "人物" && damage >= target.Life {
				score = 1450
			}
			add(action("attack", map[string]any{"attacker_id": unit.ID, "target_col": pos.Col, "target_row": pos.Row}), d.opts[unit.ID].DirectAttackCost, score, "雯迪清除前排或追击人物")
		}
	}
}

func (d dreamPosition) supportSpellCompletesHeroFinish(target game.DecisionTarget) bool {
	hero := d.Opponent.Hero
	if d.mind == nil || hero == nil || hero.Life > 4 || target.Power <= d.enemyDefense || !d.opts[d.mind.ID].CanCast {
		return false
	}
	finishingDamage := 0
	for _, hit := range target.Impacts {
		if hit.InstanceID == hero.ID {
			finishingDamage = hit.Damage
		}
	}
	if finishingDamage <= 0 {
		return false
	}
	for _, next := range d.opts[d.mind.ID].Targets {
		if next.Power <= d.enemyDefense {
			continue
		}
		for _, hit := range next.Impacts {
			if hit.InstanceID != hero.ID || hit.Damage <= 0 {
				continue
			}
			combined := plus(target.Cost, next.Cost)
			if _, ok := payment(d.state, d.available, combined); ok &&
				finishingDamage+hit.Damage*(1+d.mindFollowup(combined)) >= hero.Life {
				return true
			}
		}
	}
	return false
}

func (d dreamPosition) wendyReserve(castCost map[string]int) map[string]int {
	wendy := dawnFind(d.You.units(), dreamWendy)
	if wendy == nil || wendy.Used >= 2 || wendy.Statuses[game.StatusPetrify] > 0 || sum(castCost) >= 3 {
		return nil
	}
	reserve := plus(castCost, map[string]int{"水": 2})
	// The next-use prayer is consumed by the first cast. Budget with the
	// recurring cost when it exceeds the currently quoted one-shot cost.
	second := max(d.opts[d.mind.ID].UseCost["水"], d.mind.AttackCost["水"])
	if _, ok := payment(d.state, d.available, plus(reserve, map[string]int{"水": second})); ok {
		return reserve
	}
	return nil
}

func (d dreamPosition) dispelReserve(target game.DecisionTarget) map[string]int {
	c := dawnFind(d.You.Skills, dreamDispel)
	if !dawnReady(c) || target.Power <= d.afterDispel {
		return nil
	}
	reserve := plus(target.Cost, d.opts[c.ID].UseCost)
	if _, ok := payment(d.state, d.available, reserve); ok {
		return reserve
	}
	return nil
}

func (d dreamPosition) waveRefreshCost(cast *card) int {
	wave := dawnFind(d.You.Skills, dreamWave)
	if wave == nil || wave.Statuses[game.StatusAbilityDuration] == 0 || cast == nil || cast.Number == dreamMind || cast.Sorcery {
		return 0
	}
	return 1 + wave.Statuses["treading_wave_trigger_count"]
}

func (d dreamPosition) waveAdjustedMindCost(cast *card) map[string]int {
	return plus(d.opts[d.mind.ID].UseCost, map[string]int{"水": d.waveRefreshCost(cast)})
}

func (d dreamPosition) mindFollowup(firstCost map[string]int) int {
	if d.mind == nil || d.bestTarget(d.opts[d.mind.ID].Targets) == 0 {
		return 0
	}
	use := d.mind.AttackCost
	if use == nil {
		use = d.opts[d.mind.ID].UseCost
	}
	budget, available := firstCost, d.available
	repeats := 0
	tryAdd := func(cost map[string]int) {
		next := plus(budget, cost)
		if _, ok := payment(d.state, available, next); ok {
			budget = next
			repeats++
		}
	}
	for _, c := range d.You.field() {
		if c == nil || !d.usableRefresh(c) {
			continue
		}
		switch {
		case c.Number == dreamMage && sum(use) < 3:
			tryAdd(use)
		case c.Number == dreamWand && sum(use) < 3 && d.opts[c.ID].CanConsume:
			before, previousAvailable := repeats, available
			available = plus(available, nil)
			for element, load := range d.opts[c.ID].ConsumeGain {
				available[element] -= load
			}
			tryAdd(use)
			if repeats == before {
				available = previousAvailable
			}
		case c.Number == dreamWendy && (sum(d.opts[d.mind.ID].UseCost) < 3 || sum(use) < 3):
			for i := c.Used; i < 2; i++ {
				tryAdd(plus(use, map[string]int{"水": 2}))
				if sum(use) >= 3 {
					break
				}
			}
		}
	}
	wave := dawnFind(d.You.Skills, dreamWave)
	for _, c := range d.You.spells() {
		if !dreamStarter(c) || !d.opts[c.ID].CanCast || wave == nil {
			continue
		}
		extra := d.waveRefreshCost(c)
		if extra > 0 {
			tryAdd(plus(d.opts[c.ID].UseCost, plus(use, map[string]int{"水": extra})))
			break
		}
		if d.opts[wave.ID].CanCast {
			tryAdd(plus(d.opts[wave.ID].UseCost, plus(d.opts[c.ID].UseCost, plus(use, map[string]int{"水": 1}))))
			break
		}
	}
	return repeats
}

func (d dreamPosition) refreshMoves(add dreamMoveAdder) {
	if d.mind == nil {
		return
	}
	mind := d.opts[d.mind.ID]
	value := d.bestTarget(mind.Targets)
	if d.mind.Horizontal && mind.CanCastAfterReset && (value >= 18 || d.mindActive && value > 0) {
		for _, c := range d.You.field() {
			if c == nil {
				continue
			}
			var move game.ActionMessage
			score := 465 + min(110, value)
			if d.mindActive {
				score += 250
			}
			switch {
			case c.Number == dreamMage && sum(mind.UseCost) < 3 && d.opts[c.ID].CanUltimate:
				move = dawnAbility(c, "ultimate")
			case c.Number == dreamWand && sum(mind.UseCost) < 3 && d.opts[c.ID].CanPerTurn && d.opts[c.ID].CanConsume:
				move = dawnAbility(c, "per_turn")
				score += 15
			default:
				continue
			}
			if _, ok := payment(d.state, d.available, mind.UseCost); ok {
				add(move, nil, score, "重置心海迷离，当前范围还有值得命中的目标")
			}
		}
		wave := dawnFind(d.You.Skills, dreamWave)
		if wave != nil && d.opts[wave.ID].CanCast {
			for _, c := range d.You.Skills {
				if !dreamStarter(c) || !d.opts[c.ID].CanCast || len(d.opts[c.ID].Targets) == 0 {
					continue
				}
				budget := plus(d.opts[wave.ID].UseCost, plus(d.opts[c.ID].UseCost, plus(mind.UseCost, map[string]int{"水": 1})))
				if _, ok := payment(d.state, d.available, budget); ok {
					add(dawnCast(wave, game.DecisionTarget{Type: "none"}, nil, nil), d.opts[wave.ID].UseCost, 670+min(value, 70), "开启踏浪术，已预算触发牌、加费和下一发")
				}
			}
		}
	}
	if mind.CanCast {
		wave := dawnFind(d.You.Skills, dreamWave)
		if wave != nil && d.opts[wave.ID].CanCast && value >= 28 {
			for _, starter := range d.You.Skills {
				if !dreamStarter(starter) || !d.opts[starter.ID].CanCastAfterReset || len(d.opts[starter.ID].Targets) == 0 {
					continue
				}
				budget := plus(d.opts[wave.ID].UseCost, plus(mind.UseCost, plus(d.opts[starter.ID].UseCost, plus(d.mind.AttackCost, map[string]int{"水": 3}))))
				if _, ok := payment(d.state, d.available, budget); ok {
					add(dawnCast(wave, game.DecisionTarget{Type: "none"}, nil, nil), d.opts[wave.ID].UseCost, 560, "先启动踏浪术，让心海迷离和小法术交替重置")
					break
				}
			}
		}
		for _, c := range d.You.units() {
			if c.Number == dreamWarlock && d.opts[c.ID].CanUltimate && d.frostBonus(mind.Targets) >= 24 {
				if _, ok := payment(d.state, d.available, mind.UseCost); ok && value >= 18 {
					add(dawnAbility(c, "ultimate"), nil, 485+min(90, value), "凛冬城术士让这次心海迷离附带有效冻结")
				}
			}
		}
	}
}

func (d dreamPosition) frostBonus(targets []game.DecisionTarget) int {
	value := 0
	for _, t := range targets {
		if t.Power <= d.enemyDefense {
			continue
		}
		total := 0
		for _, hit := range t.Impacts {
			unit := d.Opponent.find(hit.InstanceID)
			if unit != nil && hit.Damage < unit.Life {
				total += spellStatusLoss(unit, game.DecisionImpact{Freeze: 1}, false)
			}
		}
		value = max(value, total)
	}
	return value
}

func (p *Policy) dreamDefend(s state, opts map[string]game.DecisionCard) Decision {
	decline := Decision{action("no_defend", nil), "保留水负载与防御，等待更有影响的命中"}
	if s.Spell == nil {
		return decline
	}
	risk, lethal := incomingSpellThreat(s, opts)
	if dreamDragonThreat(s) {
		if dragon := dawnFind(s.You.Skills, dreamDragon); dragon != nil && opts[dragon.ID].CanDefend {
			// A successful main defense can finish an exposed hero even
			// when the incoming attack itself does not warrant defending.
			choices := maps.Clone(opts)
			for id, option := range choices {
				if id != dragon.ID && option.CanDefend {
					option.CanDefend = false
					choices[id] = option
				}
			}
			if counter := p.dreamDefenseForPower(s, choices, 150, decline); counter.Action.Action == "defend" {
				counter.Reason = "用蛟龙主防，防御成功即可反击对方人物"
				return counter
			}
		}
	}
	if hero := s.You.Hero; hero != nil {
		if hit := opts[hero.ID].Incoming; hit != nil && hit.Damage+hit.Burn > 0 {
			followUp := dreamPublicFollowUp(s)
			if followUp > 0 && hero.Life-hit.Damage-hit.Burn-hero.Statuses[game.StatusBurn] <= followUp+1 {
				risk += 35
			}
		}
	}
	if risk < 26 {
		return decline
	}
	if heart := dawnFind(s.You.Equipment, dreamHeart); heart != nil && s.You.Hero != nil && s.You.Hero.Life > 0 {
		hit := opts[s.You.Hero.ID].Incoming
		if hit != nil && (hit.Damage >= 3 || lethal && hit.Damage > 0) && hit.Stun == 0 && hit.Freeze == 0 && hit.Burn == 0 && hit.EffectDamage == 0 && opts[heart.ID].CanReact {
			move := action("react_spell", map[string]any{"instance_id": heart.ID})
			if !p.blocked[Fingerprint(move)] {
				return Decision{move, "冰霜之心抵消这次伤害，保留学习区的防御和控制"}
			}
		}
	}
	defense := p.dreamDefenseForPower(s, opts, risk, decline)
	if defense.Action.Action == "defend" {
		return defense
	}
	dispel := dawnFind(s.You.Skills, dreamDispel)
	if dispel == nil || !opts[dispel.ID].CanReact {
		return decline
	}
	reduction := 0
	for _, source := range s.Spell.Sources {
		reduction = max(reduction, source.Power)
	}
	if reduction == 0 {
		return decline
	}
	pay, tapped, ok := defensivePayment(s, opts, opts[dispel.ID].UseCost, lethal || risk >= 35)
	if !ok {
		return decline
	}
	remaining := s
	after := *s.Spell
	after.Power, after.Required = max(0, s.Spell.Power-reduction), max(0, s.defensePower()-reduction)
	remaining.Spell = &after
	remaining.You.Elements = plus(s.You.Elements, nil)
	remainingOpts := make(map[string]game.DecisionCard, len(opts))
	for id, opt := range opts {
		remainingOpts[id] = opt
	}
	for _, id := range tapped {
		if payer := s.You.find(id); payer != nil {
			remaining.You.Elements = plus(remaining.You.Elements, payer.Gain)
		}
		opt := remainingOpts[id]
		opt.CanOverexert = false
		remainingOpts[id] = opt
	}
	// Excess overexerted load is lost after paying for the reaction.
	for elem, amount := range remaining.You.Elements {
		remaining.You.Elements[elem] = min(s.You.Elements[elem], max(0, amount-pay[elem]))
	}
	if followUp := p.dreamDefenseForPower(remaining, remainingOpts, risk, decline); followUp.Action.Action != "defend" {
		return decline
	}
	data := map[string]any{"instance_id": dispel.ID, "payment": pay, "overexert_ids": tapped}
	if s.Spell.WindowID != 0 {
		data["window_id"] = s.Spell.WindowID
	}
	move := action("react_spell", data)
	if p.blocked[Fingerprint(move)] {
		return decline
	}
	return Decision{move, "冰封消解降威后，剩余负载仍能支付完整防御"}
}

func dreamDragonThreat(s state) bool {
	h := s.Opponent.Hero
	return s.Mode != game.ModeTeams && s.Adventure.Node == "" && h != nil && h.Life == 1 &&
		h.Position != nil && !h.Stealth && h.Position.Row == s.Opponent.front() && h.Statuses["防止致命"] == 0
}

func (p *Policy) dreamDefenseForPower(s state, opts map[string]game.DecisionCard, risk int, decline Decision) Decision {
	if s.Mode == game.ModeTeams {
		return p.singleMainDefense(s, opts, risk, decline)
	}
	sources := availableDefenseSources(s, opts)
	chosen, best := decline, 10000
	eachDefense(sources[:min(10, len(sources))], func(main *card, boosts []string, cost map[string]int, power int) {
		if power < s.defensePower() {
			return
		}
		penalty := sum(cost)*4 + 4 + 7*len(boosts)
		if main.Number == dreamMind {
			penalty += 31
		}
		if penalty >= best {
			return
		}
		pay, overexert, ok := defensivePayment(s, opts, cost, risk >= 35)
		if !ok {
			return
		}
		penalty += 7 * len(overexert)
		for _, id := range overexert {
			if source := s.You.find(id); source != nil {
				penalty += 3 * sum(source.Gain)
			}
		}
		move := defenseAction(main, boosts, overexert, pay)
		if penalty < best && (risk >= 70 || penalty < risk) && !p.blocked[Fingerprint(move)] {
			chosen, best = Decision{move, "用够威的最低成本防御保住人物和主要水源"}, penalty
		}
	})
	return chosen
}

func dreamPublicFollowUp(s state) int {
	hero := s.You.Hero
	if hero == nil || hero.Position == nil {
		return 0
	}
	available := plus(s.EnemyDefenseLoad, nil)
	strict := s.EnemyDefenseStrict
	damage := 0
	covered := hero.Position.Row > s.You.front()
	for _, skill := range s.Opponent.spells() {
		if !dawnReady(skill) || !skill.CanAttack || skill.Sorcery || skill.Attack <= 0 || covered && !skill.Pierce && skill.Area == "single" {
			continue
		}
		pay, ok := game.DecisionPayment(available, skill.AttackCost, strict, s.Opponent.Light, s.Opponent.LightCost)
		if !ok {
			continue
		}
		for element, n := range pay {
			if element == "无" {
				strictSpent := min(n, strict)
				strict -= strictSpent
				n -= strictSpent
			}
			available[element] -= n
		}
		damage += skill.Attack
	}
	return damage
}
