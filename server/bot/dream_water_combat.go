package bot

import "eraofarcane/game"

func (d dreamPosition) impactValue(t game.DecisionTarget) int {
	value := 0
	for _, hit := range t.Impacts {
		unit := d.Opponent.find(hit.InstanceID)
		if unit == nil {
			continue
		}
		damage := hit.Damage + hit.EffectDamage
		if damage > 0 && damage >= unit.Life {
			if unit.Type == "人物" {
				return 500
			}
			value += 29 + 10*sum(unit.Gain) + 5*max(0, unit.Attack)
			continue
		}
		value += spellStatusLoss(unit, hit, d.opts[unit.ID].CanOverexert)
		if unit.Type == "人物" {
			value += 14 * damage
			if unit.Life-damage <= 2 {
				value += 14 * damage
			}
		} else {
			value += 3 * damage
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
				if value < 15 && (d.mindFollowup(target.Cost) == 0 || d.enemyDefense >= target.Power) {
					continue
				}
				base := 385
				if target.Power > d.enemyDefense {
					base += 55
				} else if d.mindFollowup(target.Cost) == 0 && !d.canOpenWithDispel(target) {
					base -= 180
					value /= 3
				}
				add(dawnCast(c, target, nil, nil), target.Cost, base+value, "用心海迷离切断可见的行动与负载")
				for _, boost := range d.You.spells() {
					if boost != nil && boost != c && d.opts[boost.ID].CanAttackBoost && target.Power <= d.enemyDefense && target.Power+d.opts[boost.ID].AttackBoostPower > d.enemyDefense && value >= 26 {
						add(dawnCast(c, target, nil, []string{boost.ID}), plus(target.Cost, d.opts[boost.ID].AttackBoostCost), 465+value, "强化恰好跨过公开防御威力")
					}
				}
				continue
			}
			if value >= 500 && target.Power > d.enemyDefense {
				add(dawnCast(c, target, nil, nil), target.Cost, 1350, "公开防御过不了斩杀法术")
				continue
			}
			if d.waveRefreshCost(c) > 0 && d.mind != nil && d.mind.Horizontal && d.opts[d.mind.ID].CanCastAfterReset {
				follow := plus(target.Cost, d.waveAdjustedMindCost(c))
				if _, ok := payment(d.state, d.available, follow); ok && d.bestTarget(d.opts[d.mind.ID].Targets) >= 18 {
					add(dawnCast(c, target, nil, nil), target.Cost, 480+min(45, value), "用低费法术触发踏浪术并留足下一发心海迷离")
				}
			}
			if value >= 44 && d.nextWater >= 8 && target.Power > d.enemyDefense && (c.Number == dreamSlash || c.Number == dreamDragon) {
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
			if target == nil || target.Life+d.Opponent.Shield > unit.Attack {
				continue
			}
			score := 390 + 19*sum(target.Gain)
			if target.Type == "人物" {
				score = 1450
			}
			add(action("attack", map[string]any{"attacker_id": unit.ID, "target_col": pos.Col, "target_row": pos.Row}), d.opts[unit.ID].DirectAttackCost, score, "雯迪攻击可以击杀当前目标")
		}
	}
}

func (d dreamPosition) canOpenWithDispel(target game.DecisionTarget) bool {
	c := dawnFind(d.You.Skills, dreamDispel)
	if c == nil || !dawnReady(c) || target.Power <= 0 {
		return false
	}
	_, ok := payment(d.state, d.available, plus(target.Cost, d.opts[c.ID].UseCost))
	return ok && target.Power+4 >= d.enemyDefense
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
	use := d.opts[d.mind.ID].UseCost
	if sum(use) < 3 {
		for _, c := range d.You.field() {
			if c == nil {
				continue
			}
			budget := plus(firstCost, use)
			available := d.available
			switch {
			case c.Number == dreamMage && !c.UltimateUsed && c.Statuses[game.StatusPetrify] == 0:
			case c.Number == dreamWand && d.opts[c.ID].CanConsume:
				available = plus(available, map[string]int{"无": -c.Gain["无"]})
			case c.Number == dreamWendy && c.Used < 2 && c.Statuses[game.StatusPetrify] == 0 && sum(firstCost) < 3:
				budget = plus(budget, map[string]int{"水": 2})
			default:
				continue
			}
			if _, ok := payment(d.state, available, budget); ok {
				return 1
			}
		}
	}
	for _, c := range d.You.spells() {
		if dreamStarter(c) && d.opts[c.ID].CanCast && d.waveRefreshCost(c) > 0 {
			budget := plus(plus(firstCost, d.opts[c.ID].UseCost), d.waveAdjustedMindCost(c))
			if _, ok := payment(d.state, d.available, budget); ok {
				return 1
			}
		}
	}
	return 0
}

func (d dreamPosition) refreshMoves(add dreamMoveAdder) {
	if d.mind == nil {
		return
	}
	mind := d.opts[d.mind.ID]
	value := d.bestTarget(mind.Targets)
	if d.mind.Horizontal && mind.CanCastAfterReset && value >= 18 {
		for _, c := range d.You.field() {
			if c == nil {
				continue
			}
			var move game.ActionMessage
			score := 465 + min(110, value)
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
					add(dawnCast(wave, game.DecisionTarget{Type: "none"}, nil, nil), d.opts[wave.ID].UseCost, 486+min(value, 70), "开启踏浪术，已预算触发牌、加费和下一发")
				}
			}
		}
	}
	if mind.CanCast {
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
	defense := p.singleMainDefense(s, opts, risk, decline)
	if defense.Action.Action == "defend" {
		return defense
	}
	dispel := dawnFind(s.You.Skills, dreamDispel)
	if dispel == nil || !opts[dispel.ID].CanReact {
		return decline
	}
	for _, c := range s.You.spells() {
		if c == nil || !opts[c.ID].CanDefend {
			continue
		}
		for _, source := range s.Spell.Sources {
			if source.Power <= 0 || c.DefensePower < s.defensePower()-source.Power {
				continue
			}
			cost := opts[dispel.ID].UseCost
			if _, _, ok := defensivePayment(s, opts, plus(cost, opts[c.ID].DefenseCost), true); !ok {
				continue
			}
			pay, tapped, ok := defensivePayment(s, opts, cost, lethal || risk >= 35)
			if !ok {
				continue
			}
			data := map[string]any{"instance_id": dispel.ID, "payment": pay, "overexert_ids": tapped}
			if s.Spell.WindowID != 0 {
				data["window_id"] = s.Spell.WindowID
			}
			move := action("react_spell", data)
			remaining := s
			remaining.You.Elements = plus(s.You.Elements, nil)
			remainingOpts := make(map[string]game.DecisionCard, len(opts))
			for id, opt := range opts {
				remainingOpts[id] = opt
			}
			for _, id := range tapped {
				payer := s.You.find(id)
				if payer != nil {
					remaining.You.Elements = plus(remaining.You.Elements, payer.Gain)
				}
				opt := remainingOpts[id]
				opt.CanOverexert = false
				remainingOpts[id] = opt
			}
			// Excess from an overexerted card is lost. Only existing pool
			// elements not used by the reaction can pay the later defense.
			for elem, amount := range remaining.You.Elements {
				remaining.You.Elements[elem] = min(s.You.Elements[elem], max(0, amount-pay[elem]))
			}
			if _, _, ok := defensivePayment(remaining, remainingOpts, opts[c.ID].DefenseCost, true); ok && !p.blocked[Fingerprint(move)] {
				return Decision{move, "冰封消解将可见威力降至当前主防可挡的范围"}
			}
		}
	}
	return decline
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
