package bot

import (
	"eraofarcane/game"
	"slices"
)

func (d moonPosition) moonCombat(moves *dawnMoves) {
	for _, u := range d.You.units() {
		o := d.options[u.ID]
		for _, pos := range o.AttackTargets {
			t := d.Opponent.Units[pos.Col][pos.Row]
			if t == nil || d.growing && !d.urgentHit(t, u.Attack) {
				continue
			}
			score := 530
			if t.Life <= u.Attack {
				if t.Type == "人物" {
					score = 2000
				} else {
					score = 795
				}
			}
			moves.add(action("attack", map[string]any{"attacker_id": u.ID, "target_col": pos.Col, "target_row": pos.Row}), o.DirectAttackCost, score, "以直攻击破前排或补足致命伤害")
		}
	}
	d.launch(moves)
	for _, c := range d.You.spells() {
		if c == nil || !d.options[c.ID].CanCast || c.Sorcery {
			continue
		}
		o := d.options[c.ID]
		if c.Number == moonPledge || c.Number == moonFeast || c.Number == moonSuck {
			for _, t := range o.FriendlyTargets {
				d.selfSpell(moves, c, t)
			}
		}
		if c.Number == moonFeast {
			continue
		}
		for _, t := range o.Targets {
			if !d.payable(t.Cost) || d.growing && !d.urgentSpell(c, t) {
				continue
			}
			score := d.damageScore(c, t)
			if score <= 0 {
				continue
			}
			// Boost a single main spell only enough to beat the defense
			// visible to this player. Keep attacks separate if it cannot.
			if t.Power <= d.enemyDefense {
				if cost, boosts, ok := d.attackBudget(c, t, 0, nil); ok && len(boosts) > 0 && score >= 600 {
					moves.add(dawnCast(c, t, nil, boosts), cost, d.burstScore(score-22*len(boosts)), "集中强化"+c.Name+"越过当前防御")
				}
				// Preserve target ranking even when a block is possible. A
				// flat ceiling made a single hit tie with two on the same hero.
				score = min(820, 125+score/2)
			}
			moves.add(dawnCast(c, t, nil, nil), t.Cost, d.burstScore(score), "红月暗以"+c.Name+"压制敌方战场")
		}
	}
}

// During development, don't cash in a spell or a direct attack just
// because there is a valid enemy. Preserve it for defense unless it can
// finish the game, remove an immediate threat or sustain a wounded count.
func (d moonPosition) urgentHit(target *card, damage int) bool {
	if target == nil || damage < target.Life {
		return false
	}
	return target.Type == "人物" || d.exposed || d.You.Hero.Life <= 3 || target.Attack >= d.You.Hero.Life
}

func (d moonPosition) urgentSpell(c *card, t game.DecisionTarget) bool {
	if c.Number == moonSuck && d.You.Hero.Life <= 4 {
		return true
	}
	damage := map[string]int{}
	for _, hit := range t.Impacts {
		damage[hit.InstanceID] += hit.Damage
		if d.urgentHit(d.Opponent.find(hit.InstanceID), damage[hit.InstanceID]) {
			return true
		}
	}
	return false
}

// Once Red Moon is active, even an attack into a possible defense takes
// precedence over further development. Otherwise we could spend the reserved
// attack fee on a support unit after committing the rite.
func (d moonPosition) burstScore(score int) int {
	if d.active {
		return score + 800
	}
	return score
}

func (d moonPosition) launch(moves *dawnMoves) {
	rite := dawnFind(d.You.Skills, moonRite)
	if rite == nil {
		return
	}
	if d.active {
		body := dawnFind(d.You.units(), moonBody)
		if body != nil && d.options[body.ID].CanPerTurn && d.ready > 0 && len(d.Opponent.units()) >= 2 {
			for _, mod := range d.You.Modifiers {
				if mod.Type == game.TempModNextSpellExtraTarget && mod.RemainingUses != 0 {
					return
				}
			}
			// Will Erosion already offers a second target. Keep the
			// marker's power unless a different spell can use the extra hit.
			for _, c := range d.You.spells() {
				if c == nil || c.Sorcery || c.Number == moonWill || c.Number == moonFeast {
					continue
				}
				o := d.options[c.ID]
				if o.CanCast && len(o.Targets) > 0 && d.payable(o.Targets[0].Cost) {
					moves.add(dawnAbility(body, "per_turn"), nil, 1760, "血影之躯为下一击争取额外目标")
					break
				}
			}
		}
		return
	}
	if !d.options[rite.ID].CanCast {
		return
	}
	fee := d.options[rite.ID].UseCost
	wing := ownCount(d.state, moonWing) > 0
	lethalWing := wing && d.Opponent.Hero.Life == 1 && d.Opponent.Hero.Position != nil && d.Opponent.Hero.Position.Row == d.Opponent.front() && !d.Opponent.Hero.Stealth
	// Do not spend the cooldown to power a friendly Pledge. Budget at
	// least one real attack after the rite, or finish with Scarlet Wings.
	var first, second map[string]int
	for _, c := range d.You.spells() {
		if c == nil || c.Sorcery || c.Number == moonFeast || !d.options[c.ID].CanCast {
			continue
		}
		if c.Number == moonPledge && d.ready < 2 && d.Number <= 3 {
			continue
		}
		o := d.options[c.ID]
		for _, target := range o.Targets {
			if d.payable(plus(fee, target.Cost)) && d.damageScore(c, target) > 0 && (!d.Suppressed || c.Number == moonDevour || d.Opponent.Shield > 0) {
				if first == nil || sum(target.Cost) < sum(first) {
					first, second = target.Cost, first
				} else if second == nil || sum(target.Cost) < sum(second) {
					second = target.Cost
				}
				break
			}
		}
	}
	burst := first != nil
	followup := first
	if second != nil && d.payable(plus(plus(fee, first), second)) {
		followup = plus(first, second)
	}
	// A piercing double hit can close a game even when the economy
	// never reached full size. Keep the rite ready for development otherwise.
	will := dawnFind(d.You.Skills, moonWill)
	finish := will != nil && d.options[will.ID].CanCast && d.Opponent.Hero.Life <= 2 && !d.Opponent.Hero.Stealth && d.Opponent.Shield <= 0 && d.payable(plus(fee, d.options[will.ID].UseCost))
	if !lethalWing && (!burst || d.growing && !finish) {
		return
	}
	// Deploy a payoff before activation only when both the rite and the
	// follow-up spell remain affordable. Wings must already be on board
	// when the rite resolves for their extra damage to trigger.
	if burst && !lethalWing && !finish {
		for _, c := range d.You.Hand {
			if c == nil || !d.payable(plus(plus(fee, followup), c.Cost)) {
				continue
			}
			switch c.Number {
			case moonWing, moonBeast, moonWitch:
				if !d.options[c.ID].CanSummon || c.Number == moonBeast && d.enemyDefense < 5 {
					continue
				}
				if pos, ok := d.place(c, nil); ok {
					score := 1068
					if c.Number == moonWing {
						score = 1073
					}
					moves.add(dawnSummon(c, pos), c.Cost, score, "预留红月与进攻费用，先部署"+c.Name)
				}
			case moonPendant:
				if c.CanPlace && d.options[c.ID].CanUseItem && dawnFind(d.You.Equipment, moonPendant) == nil {
					moves.add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, 1067, "预留后续攻击费用，提前佩戴红月吊坠")
				}
			}
		}
	}
	if pendant := dawnFind(d.You.Equipment, moonPendant); pendant != nil && d.options[pendant.ID].CanPerTurn {
		d.tapBeforeLoss(moves, []string{pendant.ID}, 1083)
		moves.add(dawnAbility(pendant, "per_turn"), nil, 1083, "献祭红月吊坠，延长本次红月")
	}
	// The witch becomes a body with no load when Red Moon resolves.
	// Tap her before the transformation so both follow-ups stay funded.
	if witch := dawnFind(d.You.units(), moonWitch); witch != nil && d.options[witch.ID].CanConsume {
		moves.add(action("consume", map[string]any{"instance_id": witch.ID}), nil, 1061, "魔巫变身前取走暗元素，留给红月连击")
	}
	moves.add(dawnCast(rite, game.DecisionTarget{Type: "none"}, nil, nil), fee, 1060, "攻击法术和费用齐备，开启红月")
}

// Quote damage and cost against the actual friendly target. Bloodsuck
// grants +2 life on hit even when used defensively on our own board.
// Pledge, in contrast, requires actual damage and can become lethal after
// a friendly hit. Never sacrifice a load engine for its refund.
func (d moonPosition) selfSpell(moves *dawnMoves, c *card, t game.DecisionTarget) {
	u := d.You.find(t.InstanceID)
	if u == nil || len(t.Impacts) != 1 || !d.payable(t.Cost) {
		return
	}
	damage := t.Impacts[0].Damage
	life := u.Life - damage
	suck, pledge := c.Number == moonSuck, c.Number == moonPledge
	if damage <= 0 && pledge {
		return
	}
	score := 0
	switch {
	case u.Type == "人物":
		if life <= u.Statuses[game.StatusBurn] {
			return
		}
		_, incoming, direct := dreamPublicPressure(d.state)
		if suck {
			if damage <= 1 && (d.growing || d.You.Hero.Life <= 4) {
				score = 842
				if d.You.Hero.Life <= 4 {
					score = 1070
				} else if soul := dawnFind(d.You.units(), moonPain); soul != nil && soul.Life == 1 && life > incoming+direct {
					// A wounded spirit can't take the hit. Draw on the count
					// instead and redirect the life gain to the spirit.
					score = 1030
				}
			}
		} else if d.growing && damage <= 1 && life >= 5 && life-u.Statuses[game.StatusBurn] > incoming+direct {
			// Only draw on the hero if the spell actually funds a board play.
			for _, ally := range d.You.Hand {
				if ally != nil && d.options[ally.ID].CanSummon && !d.payable(ally.Cost) && sum(ally.Cost) <= d.economy.Liquid+2-sum(t.Cost) {
					score = 666
					break
				}
			}
		}
	case u.Number == moonPain && u.Used == 0 && damage > 0 && life > 0:
		score = 1090
		if suck {
			score = 1115
		}
	case life <= 0 && d.fodder(u) >= 35:
		score = 892 + d.fodder(u)
		if d.canSearch {
			score += 52
		}
		if u.Number == moonSlave && dawnFind(d.You.Hand, moonFear) != nil {
			return
		}
		if u.Number == moonThorn && suck && sum(t.Cost)+1 > d.economy.Liquid {
			return
		}
	case life > 0 && d.fodder(u) > 0:
		score = 851
		if d.growing && (u.Number == moonPigeon || u.Number == moonThorn || u.Number == moonElf) {
			score = 937
		}
	case life > 0 && (d.hasUnit(moonRobert) || u.Number == moonPain) && (life >= 2 || suck):
		score = 725
	case damage == 0:
		score = 807
	}
	if score == 0 {
		return
	}
	reason := "以" + c.Name + "触发友方受伤或遗言，回收暗元素"
	if suck {
		reason = "噬血命中友方，触发伙伴效果并提高友方生命上限"
		if !d.growing && d.You.Hero.Life > 4 {
			score -= 432
		}
	} else if pledge && (damage > 1 && !d.growing || d.active || !d.growing && d.attackSpells > 1) {
		score -= 360
	} else if !pledge {
		score += 10
	}
	if life <= 0 {
		d.tapBeforeLoss(moves, []string{u.ID}, score)
		if suck {
			d.bankRevival(moves, []string{u.ID}, t.Cost, score)
		}
	}
	moves.add(dawnCast(c, t, &d.You.ID, nil), t.Cost, score, reason)
}

func (d moonPosition) damageScore(c *card, t game.DecisionTarget) int {
	total := map[string]int{}
	for _, hit := range t.Impacts {
		total[hit.InstanceID] += hit.Damage
	}
	score := 0
	for id, damage := range total {
		u := d.Opponent.find(id)
		if u == nil {
			continue
		}
		if u.Type == "人物" {
			if damage >= u.Life && damage > 0 {
				return 1800
			}
			value := 98
			if d.active || d.economy.Committed {
				value = 161
			}
			score += min(damage, u.Life) * value
			if damage > 0 && u.Life-damage <= 2 {
				score += 70
			}
		} else if damage >= u.Life || c.Number == moonDevour {
			score += 95 + sum(u.Gain)*49 + max(0, u.Attack)*35
			if u.Aura || len(u.Bound) > 0 {
				score += 75
			}
			if seal := dawnFind(d.You.Skills, moonSeal); seal != nil && u.Statuses["blood_rose_seal_mark:"+seal.ID] > 0 {
				score += 16
			}
			if c.Number == moonDevour && d.active {
				score += 45 * max(0, u.Life-damage)
			}
		} else {
			score += damage * 40
		}
	}
	if score <= 0 {
		if d.Opponent.Shield > 0 && t.Damage > 0 || c.Number == moonSuck {
			return 430
		}
		return 0
	}
	if d.active {
		score += 120
	}
	if c.Number == moonSuck {
		score += 105
		if d.You.Hero.Life <= 4 {
			score += 125
		}
	}
	if t.ExtraTarget != nil {
		// A second legal target is free. Don't drop it when the two
		// candidate scores would otherwise both reach the same cap.
		return min(990, 555+score)
	}
	return min(950, 525+score)
}

func (p *Policy) redMoonDefend(s state, opts map[string]game.DecisionCard) Decision {
	decline := Decision{action("no_defend", nil), "让可承受的伤害触发负载或遗言，保留下一回合的暗元素"}
	if s.Spell == nil {
		return decline
	}
	risk, lethal := incomingSpellThreat(s, opts)
	remaining := s.You.Hero.Life - s.You.Hero.Statuses[game.StatusBurn]
	for _, u := range s.You.units() {
		h := opts[u.ID].Incoming
		if h == nil {
			continue
		}
		if u.Type == "人物" {
			remaining -= h.Damage + h.Burn + h.EffectDamage
		}
		if u.Type == "人物" && h.Damage+h.Burn+h.EffectDamage > 0 && u.Life-h.Damage-h.EffectDamage-h.Burn <= 2 {
			risk += 60
		}
		if u.Type == "伙伴" && sum(u.Gain) >= 2 && (h.Destroyed || h.Damage+h.EffectDamage+h.Burn >= u.Life) {
			risk += 38
		}
	}
	if risk < 36 && !lethal {
		return decline
	}
	if lethal || remaining < 3 && remaining < s.You.Hero.Life {
		return p.singleMainDefense(s, opts, risk, decline)
	}
	// Overexertion lasts through our next main phase. Against a repeatable
	// attack, trading every source to save one small body locks us out of
	// the game. Keep a counterattack available while the hero can take a hit.
	reserve := 2
	rite := dawnFind(s.You.Skills, moonRite)
	if dawnReady(rite) && dawnReady(dawnFind(s.You.Skills, moonWill)) {
		reserve = 3
	}
	// A healthy hero can trade a hit for a ready attack. This matters
	// even with ample income: defending with every skill leaves no spell
	// for the rite, regardless of how many sources remain untapped.
	var counter *card
	if p.growth.committed && remaining >= 5 && rite != nil {
		for _, n := range []string{moonWill, moonSuck, moonReap, moonPledge} {
			if c := dawnFind(s.You.spells(), n); dawnReady(c) {
				counter = c
				break
			}
		}
	}
	income := 0
	for _, c := range s.You.field() {
		if c != nil && opts[c.ID].CanOverexert {
			income += c.Gain["暗"] + c.Gain["无"]
		}
	}
	best, chosen := 10000, decline
	eachDefense(availableDefenseSources(s, opts), func(main *card, boosts []string, cost map[string]int, power int) {
		if power < s.defensePower() || counter != nil && (counter.ID == main.ID || slices.Contains(boosts, counter.ID)) {
			return
		}
		consider := func(pay map[string]int, ids []string) {
			spent := 0
			for _, id := range ids {
				if c := s.You.find(id); c != nil {
					spent += c.Gain["暗"] + c.Gain["无"]
				}
			}
			if spent > 0 && income-spent < reserve {
				return
			}
			penalty := spent*5 + len(boosts)*9 + sum(cost)*2
			if main.Number == moonWill && dawnReady(rite) {
				penalty += 16
			}
			if penalty >= best || risk < 70 && penalty >= risk {
				return
			}
			move := defenseAction(main, boosts, ids, pay)
			if !p.blocked[Fingerprint(move)] {
				best, chosen = penalty, Decision{move, "保留反击负载，以最低透支抵消伤害"}
			}
		}
		if pay, ids, ok := defensivePayment(s, opts, cost, false); ok {
			consider(pay, ids)
		}
		if hero := s.You.Hero; opts[hero.ID].CanOverexert {
			if pay, ok := payment(s, plus(s.You.Elements, hero.Gain), cost); ok {
				consider(pay, []string{hero.ID})
			}
		}
	})
	return chosen
}
