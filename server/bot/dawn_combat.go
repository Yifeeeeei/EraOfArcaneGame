package bot

import (
	"maps"

	"eraofarcane/game"
)

func dawnReady(c *card) bool {
	return c != nil && !c.Horizontal && c.Statuses[game.StatusCooldown] == 0 && c.Statuses[game.StatusPetrify] == 0 && c.Statuses[game.StatusSeal] == 0
}

func dawnPublicBudget(p player) map[string]int {
	available := plus(p.Elements, nil)
	for _, c := range p.field() {
		if c != nil && !c.Horizontal && !c.SetCounter && c.Statuses[game.StatusStun] == 0 && c.Statuses[game.StatusCooldown] == 0 {
			available = plus(available, c.Gain)
		}
	}
	return available
}

type defenseSource struct {
	c               *card
	main, boost     bool
	cost, boostCost map[string]int
}

func availableDefenseSources(s state, opts map[string]game.DecisionCard) []defenseSource {
	var sources []defenseSource
	for _, c := range append(s.You.spells(), s.You.Hand...) {
		if c == nil || c.Sorcery {
			continue
		}
		opt := opts[c.ID]
		if opt.CanDefend || opt.CanDefenseBoost {
			sources = append(sources, defenseSource{c, opt.CanDefend, opt.CanDefenseBoost, opt.DefenseCost, opt.DefenseBoostCost})
		}
	}
	return sources
}

func defenseAction(main *card, boosts, overexert []string, payment map[string]int) game.ActionMessage {
	mainKey := "skill_ids"
	if main.Scroll {
		mainKey = "scroll_ids"
	}
	return action("defend", map[string]any{mainKey: []string{main.ID}, "boost_ids": boosts, "overexert_ids": overexert, "payment": payment})
}

// An individual skill preview has no main spell yet. A water main changes
// Freezing Current's contribution in both attack and defense.
func waterBoost(main, boost *card) int {
	if main.Category == "水" && boost.Number == dreamCold {
		return 2
	}
	return 0
}

func eachDefense(sources []defenseSource, visit func(*card, []string, map[string]int, int)) {
	// Published starter decks have ten skills. Very large public skill areas
	// can still be estimated using the first twelve active sources.
	sources = sources[:min(12, len(sources))]
	for i, main := range sources {
		if !main.main {
			continue
		}
		boosts := make([]defenseSource, 0, len(sources))
		for j, c := range sources {
			if main.c.CanBeBoosted != nil && !*main.c.CanBeBoosted {
				break
			}
			if elem := main.c.OnlyBoostElement; elem != "" && (!c.c.DefenseOnly || c.c.Category != elem) {
				continue
			}
			if i != j && c.boost {
				boosts = append(boosts, c)
			}
		}
		for mask := 0; mask < 1<<len(boosts); mask++ {
			cost, power := main.cost, main.c.DefensePower
			var ids []string
			for j, boost := range boosts {
				if mask&(1<<j) != 0 {
					ids = append(ids, boost.c.ID)
					cost = plus(cost, boost.boostCost)
					power += boost.c.DefenseBoostPower + waterBoost(main.c, boost.c)
				}
			}
			visit(main.c, ids, cost, power)
		}
	}
}

func dawnPublicDefense(p player, available map[string]int) int {
	return estimatePublicDefense(p, available, false)
}

func estimatePublicDefense(p player, available map[string]int, nullifyStrongest bool) int {
	var sources []defenseSource
	boostsByID := map[string]*card{}
	for _, c := range p.spells() {
		if dawnReady(c) && (c.CanDefend || c.CanDefenseBoost) {
			sources = append(sources, defenseSource{c, c.CanDefend, c.CanDefenseBoost, c.DefenseCost, c.DefenseBoostCost})
			boostsByID[c.ID] = c
		}
	}
	best := 0
	eachDefense(sources, func(main *card, boosts []string, cost map[string]int, power int) {
		if nullifyStrongest {
			strongest := main.DefensePower
			for _, id := range boosts {
				boost := boostsByID[id]
				strongest = max(strongest, boost.DefenseBoostPower+waterBoost(main, boost))
			}
			power -= strongest
		}
		if power > best {
			if _, ok := game.DecisionPayment(available, cost, p.Strict, p.Light, p.LightCost); ok {
				best = power
			}
		}
	})
	return best
}

func (d dawnPosition) enemyCanCast(c *card) bool {
	if !dawnReady(c) || c.Sorcery || !c.CanAttack {
		return false
	}
	_, ok := game.DecisionPayment(d.enemyBudget, c.AttackCost, d.Opponent.Strict, d.Opponent.Light, d.Opponent.LightCost)
	return ok
}

func (d dawnPosition) visibleSpellPressure() int {
	best := 0
	for _, c := range d.Opponent.spells() {
		if d.enemyCanCast(c) && c.Attack > 0 {
			best = max(best, c.AttackPower)
		}
	}
	return best
}

func (d dawnPosition) publicDirectDamage(board player, u *card, pos game.Position) int {
	if pos.Row != board.front() || u.Stealth {
		return 0
	}
	best := 0
	for _, c := range d.Opponent.field() {
		if c != nil && !c.Horizontal && c.Statuses[game.StatusStun] == 0 &&
			(c.Equipment || c.Position != nil && c.Position.Row == d.Opponent.front()) {
			best = max(best, c.Attack)
		}
	}
	return best
}

func (d dawnPosition) publicDamage(board player, u *card, pos game.Position) int {
	best := d.publicDirectDamage(board, u, pos)
	for _, guard := range board.units() {
		if guard != u && guard.Number == dawnPegasus && guard.Statuses[game.StatusPetrify] == 0 {
			return best
		}
	}
	front := board.front()
	shield := board.Shield
	if d.Turn == d.You.ID {
		shield = max(0, shield-1)
	}
	for _, skill := range d.Opponent.spells() {
		if !d.enemyCanCast(skill) {
			continue
		}
		reaches := skill.Pierce || u.Taunt || pos.Row == front && !u.Stealth
		switch game.SpellArea(skill.Area) {
		case game.SpellAreaAll, game.SpellAreaColumn:
			reaches = true
		case game.SpellAreaSquare, game.SpellAreaSplashCross:
			reaches = reaches || pos.Row == front+1
		case game.SpellAreaFrontRow:
			reaches = pos.Row == front
		}
		if reaches {
			best = max(best, skill.Attack-shield)
		}
	}
	return best
}

func (d dawnPosition) heroAtRisk() bool {
	h := d.You.Hero
	return h != nil && h.Position != nil && d.healthNeeded(h) >= h.Life
}

func (d dawnPosition) healthNeeded(u *card) int {
	burn := min(1, u.Statuses[game.StatusBurn])
	if u.Position == nil {
		return burn
	}
	return burn + d.publicDamage(d.You, u, *u.Position)
}

func (d dawnPosition) pegasusCanProtect() bool {
	h := d.You.Hero
	return h != nil && h.Position != nil && d.publicDirectDamage(d.You, h, *h.Position)+min(1, h.Statuses[game.StatusBurn]) < h.Life
}

func (d dawnPosition) placement(c *card, removeID string) (game.Position, bool) {
	board := d.You
	if removeID != "" {
		if removed := board.find(removeID); removed != nil && removed.Position != nil {
			board.Units[removed.Position.Col][removed.Position.Row] = nil
		}
	}
	protectLoad := c.Number == dawnArchmage && d.needsArchmageLoad(c)
	bestScore, best := -10000, game.Position{}
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			if board.Units[col][row] != nil {
				continue
			}
			pos := game.Position{Col: col, Row: row}
			if score := d.placementScore(board, c, pos, protectLoad); score > bestScore {
				bestScore, best = score, pos
			}
		}
	}
	return best, bestScore > -10000
}

func (d dawnPosition) blocksBlade(c *card) bool {
	return d.Adventure.BladeTarget != "" && d.You.Hero != nil && d.Adventure.BladeTarget == d.You.Hero.ID &&
		!c.Stealth && (c.Life > 2 || d.fodder(c))
}

func (d dawnPosition) placementScore(board player, c *card, pos game.Position, protectLoad bool) int {
	projected := board
	projected.Units[pos.Col][pos.Row] = c
	fodder := d.fodder(c)
	score := 5 * pos.Row
	if fodder || c.Number == dawnArchmage {
		score = 5 * (2 - pos.Row)
	}
	damage := d.publicDamage(projected, c, pos)
	if c.Number == dawnArchmage {
		// The front row enables direct attacks and makes opponents trade into the deathrattle.
		if pos.Row == projected.front() {
			score += 25
		}
		if protectLoad && damage >= c.Life {
			score -= 50
		}
	} else {
		score -= damage * 3
		if damage >= c.Life && !fodder {
			score -= 20
		}
	}
	units := board.units()
	if h := board.Hero; h != nil && h.Position != nil {
		if d.blocksBlade(c) && pos.Col == 1 && pos.Row < h.Position.Row {
			score += 120
		}
		score -= 20 * d.publicDamage(projected, h, *h.Position)
		if pos.Col == h.Position.Col && len(units) < 5 {
			score -= 3
		}
	}
	for _, u := range units {
		if u.Position != nil && (u.Gain["光"] > 1 || u.Type == "人物") &&
			absDiff(pos.Col, u.Position.Col)+absDiff(pos.Row, u.Position.Row) == 1 {
			score -= 3
		}
	}
	return score
}

func (d dawnPosition) needsArchmageLoad(c *card) bool {
	needed := func(light int) bool {
		return d.nextLight < light && d.nextLight+c.Gain["光"] >= light
	}
	// Save the load only when it pays for a concrete follow-up against the visible board.
	if pegasus := dawnFind(d.You.Hand, dawnPegasus); pegasus != nil && d.space > 1 &&
		needed(pegasus.Cost["光"]) && d.visibleSpellPressure() > 0 {
		return true
	}
	if d.dawn == nil || d.dawn.AttackPower+1 < dawnAttackPower || !d.liveDawnTargets(1) {
		return false
	}
	return needed(d.options[d.dawn.ID].UseCost["光"])
}

func absDiff(a, b int) int { return max(a-b, b-a) }

func (d dawnPosition) fodder(c *card) bool {
	switch c.Number {
	case dawnDog, dawnTwin, dawnTwins, dawnGuard, dawnFlower, dawnGuardian, dawnSupplicant:
		return c.Gain["光"] <= 1 && !c.Aura
	}
	return false
}

func (d dawnPosition) healValue(u *card, amount int) int {
	gain := min(amount, u.MaxLife-u.Life)
	if gain <= 0 {
		return 0
	}
	threat := d.healthNeeded(u)
	if u.Type == "人物" {
		if threat >= u.Life && threat < u.Life+gain {
			return 1440
		}
		if gain >= 2 && (u.Life <= 3 || threat > 0) {
			return 655 + gain*10
		}
		return 420
	}
	if u.Gain["光"] < 2 && !u.Aura && u.Number != dawnChild {
		return 0
	}
	if threat >= u.Life && threat < u.Life+gain {
		return 685
	}
	return 440 + gain*15
}

func (d dawnPosition) shelterValue(u *card) int {
	if u.Type != "伙伴" || u.Statuses["防止致命"] > 0 {
		return 0
	}
	threat := d.healthNeeded(u)
	if u.Number == dawnPegasus && u.Statuses[game.StatusPetrify] == 0 && (threat >= u.Life || d.visibleSpellPressure() > 0 && u.Life <= 2) {
		return 1080
	}
	if u.Number == dawnWitch && threat <= min(1, u.Statuses[game.StatusBurn]) && d.dawn != nil {
		return 0
	}
	if threat >= u.Life && !d.fodder(u) {
		return 725
	}
	return 0
}

func (d dawnPosition) blessValue(u *card) int {
	if u.Type != "伙伴" {
		return 0
	}
	damage := d.healthNeeded(u)
	if damage > u.Life+1 {
		return 0
	}
	if damage == u.Life {
		return 710 + 10*u.Gain["光"]
	}
	if d.nextLight >= 9 {
		return 0
	}
	if u.Number == dawnChild && !u.UltimateUsed {
		return 615
	}
	if u.Number == dawnPegasus || u.Gain["光"] >= 2 || d.nextLight < 7 {
		return 430 + 18*u.Gain["光"]
	}
	return 0
}

type dawnDamageValue struct {
	points, losses int
	lethal         bool
}

func (d dawnPosition) damageValue(impacts []game.DecisionImpact) dawnDamageValue {
	var value dawnDamageValue
	for _, hit := range impacts {
		u := d.Opponent.find(hit.InstanceID)
		if u == nil || hit.Damage <= 0 {
			continue
		}
		if u.Type == "人物" {
			value.lethal = value.lethal || hit.Damage >= u.Life
			value.points += min(u.Life, hit.Damage) * 31
		} else if hit.Damage >= u.Life {
			loss := 22 + 17*sum(u.Gain) + 6*u.Attack
			if u.Aura || len(u.Bound) > 0 {
				loss += 30
			}
			value.losses += loss
			value.points += loss
		} else {
			value.points += min(12, hit.Damage*5)
		}
	}
	return value
}

func (v dawnDamageValue) important() bool { return v.lethal || v.losses >= 67 }

func (v dawnDamageValue) attackPriority() int {
	if v.lethal {
		return 1600
	}
	return 390 + min(350, 3*v.points)
}

func dawnCast(c *card, target game.DecisionTarget, owner *int, boosts []string) game.ActionMessage {
	data := map[string]any{"instance_id": c.ID, "target_type": target.Type, "boost_ids": boosts}
	if target.Type == "unit" {
		data["target_col"], data["target_row"] = target.Position.Col, target.Position.Row
	}
	if owner != nil {
		data["target_owner"] = *owner
	}
	if target.Area != "" {
		data["area"] = string(target.Area)
	}
	if target.AreaOrigin != nil {
		data["area_col"], data["area_row"] = target.AreaOrigin.Col, target.AreaOrigin.Row
	}
	if target.ExtraTarget != nil {
		data["extra_target_col"], data["extra_target_row"] = target.ExtraTarget.Col, target.ExtraTarget.Row
	}
	if c.Scroll {
		return action("use_item", data)
	}
	return action("cast_spell", data)
}

func (d dawnPosition) attackBudget(c *card, target game.DecisionTarget, powerGain int, reserved map[string]int) (map[string]int, []string, bool) {
	var candidates []*card
	for _, a := range d.You.spells() {
		if c.CanBeBoosted != nil && !*c.CanBeBoosted {
			break
		}
		if a != nil && a != c && (a.Number != dawnSpell || c.Number == dawnSpell) && d.options[a.ID].CanAttackBoost {
			candidates = append(candidates, a)
		}
	}
	if c.Number == dawnSpell && d.Adventure.Node == "" && (c.CanBeBoosted == nil || *c.CanBeBoosted) {
		if scroll := dawnFind(d.You.Hand, dawnUnity); scroll != nil && d.options[scroll.ID].CanAttackBoost {
			candidates = append(candidates, scroll)
		}
	}
	candidates = candidates[:min(9, len(candidates))]
	var best map[string]int
	var bestIDs []string
	for mask := 0; mask < 1<<len(candidates); mask++ {
		cost, power := plus(target.Cost, nil), target.Power+powerGain
		var ids []string
		for i, a := range candidates {
			if mask&(1<<i) != 0 {
				opt := d.options[a.ID]
				cost = plus(cost, opt.AttackBoostCost)
				power += opt.AttackBoostPower
				ids = append(ids, a.ID)
			}
		}
		if power > d.enemyDefense && d.payable(plus(cost, reserved)) &&
			(best == nil || sum(cost) < sum(best) || sum(cost) == sum(best) && len(ids) < len(bestIDs)) {
			best, bestIDs = cost, ids
			if len(ids) == 0 {
				break
			}
		}
	}
	return best, bestIDs, best != nil
}

func (d dawnPosition) liveDawnTargets(powerGain int) bool {
	if d.dawn == nil {
		return false
	}
	for _, t := range d.options[d.dawn.ID].Targets {
		if t.Power+powerGain > d.enemyDefense && d.damageValue(t.Impacts).important() {
			return true
		}
	}
	return false
}

func (d dawnPosition) hasUsefulLateSpell(c *card) bool {
	for _, t := range d.options[c.ID].Targets {
		if v := d.damageValue(t.Impacts); v.important() || c.Number == dawnMissile && v.points >= 31 || d.canPressure() && v.points > 0 {
			return true
		}
	}
	return d.visibleSpellPressure() >= 7 && c.Number == dawnGospel && d.nextLight >= 9 ||
		c.Number == dawnGospel && d.canPressure() && d.dawn != nil && d.options[d.dawn.ID].CanCast && d.enemyDefense >= d.dawn.AttackPower
}

func (d dawnPosition) canPressure() bool {
	if d.Adventure.Node != "" {
		return ownTurn(d.state) >= 2 && d.nextLight >= 4
	}
	return ownTurn(d.state) >= 5 && d.nextLight >= 6 && (d.space <= 1 || d.companions == 0)
}

func (d dawnPosition) refreshFee() (map[string]int, bool) {
	for _, u := range d.You.units() {
		if u.Number == dawnSunwheel && d.options[u.ID].CanUltimate {
			return nil, true
		}
	}
	if item := dawnFind(d.You.Hand, dawnPanacea); item != nil && d.options[item.ID].CanUseItem {
		return item.Cost, true
	}
	if u := dawnFind(d.You.Hand, dawnSunwheel); u != nil && d.space > 0 && d.options[u.ID].CanSummon {
		return u.Cost, true
	}
	return nil, false
}

func (d dawnPosition) resetAttackAfter(extra map[string]int) int {
	if d.dawn == nil || !d.dawn.Horizontal || !d.options[d.dawn.ID].CanCastAfterReset {
		return 0
	}
	best := 0
	for _, t := range d.options[d.dawn.ID].Targets {
		value := d.damageValue(t.Impacts)
		if d.Adventure.Node == "" && t.Power >= dawnAttackPower && value.points > 0 && d.payable(plus(t.Cost, extra)) {
			best = max(best, 570+min(60, value.points/2))
		}
		if !value.important() {
			continue
		}
		if _, _, ok := d.attackBudget(d.dawn, t, 0, extra); ok {
			best = max(best, value.attackPriority()+90)
		}
	}
	return best
}

func (d dawnPosition) addAttacks(moves *dawnMoves) {
	spells := d.You.Skills
	if scroll := dawnFind(d.You.Hand, dawnUnity); scroll != nil && d.Adventure.Node == "" && d.options[scroll.ID].CanUseItem {
		spells = append(append([]*card(nil), spells...), scroll)
	}
	for _, c := range spells {
		if c == nil || c.Sorcery || !d.options[c.ID].CanCast {
			continue
		}
		opt := d.options[c.ID]
		for _, t := range opt.Targets {
			value := d.damageValue(t.Impacts)
			if value.points == 0 && d.Adventure.Node == "" && (c.Number == dawnSpell || d.canPressure()) {
				value.points = shieldPressure(d.state, t)
			}
			formation := d.Adventure.Node == "" && (c.Number == dawnUnity || c.Number == dawnReturn)
			if value.points == 0 || d.Adventure.Node == "" && c.Number != dawnSpell && !formation && !value.lethal && ownTurn(d.state) <= 3 {
				continue
			}
			priority := value.attackPriority()
			if !value.lethal && c.Number != dawnSpell && d.Adventure.Node == "" {
				priority = min(450, priority)
			}
			if formation && !value.lethal {
				// Use the actual discounted cost and the entire 2x2 preview.
				// Keep the scroll while developing unless it is already cheap.
				if c.Number == dawnUnity && sum(t.Cost) > 3 && !d.canPressure() {
					continue
				}
				priority = 350 + min(270, value.points*2) + 10*len(t.Impacts)
				if d.dawn != nil && d.options[d.dawn.ID].CanCast && !d.payable(plus(t.Cost, d.options[d.dawn.ID].UseCost)) {
					priority = min(priority, 345)
				}
			}
			if c.Number != dawnSpell && d.canPressure() && d.dawn != nil && d.options[d.dawn.ID].CanCast &&
				d.enemyDefense >= d.dawn.AttackPower && d.payable(plus(t.Cost, d.options[d.dawn.ID].UseCost)) {
				priority = max(priority, 445+min(45, value.points))
			}
			cost, boosts, ok := d.attackBudget(c, t, 0, nil)
			if !ok {
				// A developed Dawn forces the defender to spend load and
				// boosts even when the public board can stop this hit.
				if d.Adventure.Node == "" && c.Number == dawnSpell && t.Power >= dawnAttackPower && !d.Suppressed && d.payable(t.Cost) {
					moves.add(dawnCast(c, t, nil, nil), t.Cost, 500+min(60, value.points/2), "用破晓迫使对方交出防御和负载")
				}
				if c.Number == dawnGospel {
					if move, affordable := d.consumeForGospel(t); affordable {
						moves.add(move, nil, priority, "福音：用光辉伙伴消耗完成减费")
					}
				}
				if fee, ready := d.refreshFee(); c.Number == dawnSpell && ready && value.important() &&
					d.payable(plus(plus(t.Cost, t.Cost), fee)) {
					moves.add(dawnCast(c, t, nil, nil), t.Cost, 540, "破晓试探公开防御，保留重置与第二击")
				} else if d.canPressure() && t.Power > 0 && d.payable(t.Cost) {
					probe := 255 + min(160, value.points*2) - 3*sum(t.Cost)
					if d.Adventure.Node != "" {
						probe = max(probe, min(priority, 610))
					}
					if c.Number != dawnSpell && priority >= 445 && d.dawn != nil && d.options[d.dawn.ID].CanCast &&
						d.payable(plus(t.Cost, d.options[d.dawn.ID].UseCost)) {
						probe = max(probe, 420+min(30, value.points))
					}
					moves.add(dawnCast(c, t, nil, nil), t.Cost, probe,
						"发育空间有限，用富余负载施压并观察实际防御")
				}
				continue
			}
			priority -= 4 * sum(cost)
			moves.add(dawnCast(c, t, nil, boosts), cost, priority, "进攻："+c.Name+"，按预计击杀和剩余防守选择")
		}
	}
	for _, c := range d.You.units() {
		if c.Attack <= 0 {
			continue
		}
		opt := d.options[c.ID]
		if _, paid := payment(d.state, d.You.Elements, opt.DirectAttackCost); !paid {
			continue
		}
		for _, pos := range opt.AttackTargets {
			u := d.Opponent.Units[pos.Col][pos.Row]
			if u == nil || u.Statuses["防止致命"] > 0 {
				continue
			}
			value := d.damageValue([]game.DecisionImpact{{InstanceID: u.ID, Damage: c.Attack}})
			if value.important() || d.Adventure.Node == "" && u.Life <= c.Attack {
				moves.add(action("attack", map[string]any{"attacker_id": c.ID, "target_col": pos.Col, "target_row": pos.Row}), opt.DirectAttackCost,
					value.attackPriority()-30, "直接攻击处理可击杀的威胁")
			} else if d.Adventure.Node == "" && u.Type == "人物" && !d.Suppressed {
				moves.add(action("attack", map[string]any{"attacker_id": c.ID, "target_col": pos.Col, "target_row": pos.Row}), opt.DirectAttackCost,
					500+min(60, value.points/2), "直接攻击对方人物，为破晓收尾创造机会")
			}
		}
	}
}

func (d dawnPosition) consumeForGospel(t game.DecisionTarget) (game.ActionMessage, bool) {
	if t.Power <= d.enemyDefense || t.Cost["光"] == 0 {
		return game.ActionMessage{}, false
	}
	cost := plus(t.Cost, nil)
	for _, source := range incomes(d.state, d.options, t.Cost) {
		if source.source.Type == "伙伴" && source.source.Category == "光" {
			cost["光"] = max(0, cost["光"]-1)
		}
	}
	if !d.payable(cost) {
		return game.ActionMessage{}, false
	}
	for _, source := range incomes(d.state, d.options, t.Cost) {
		if source.source.Type == "伙伴" && source.source.Category == "光" {
			return source.move, true
		}
	}
	return game.ActionMessage{}, false
}

func (d dawnPosition) incomingThreat() int {
	score, _ := incomingSpellThreat(d.state, d.options)
	return score
}

func (p *Policy) dawnDefend(s state, opts map[string]game.DecisionCard) Decision {
	decline := Decision{action("no_defend", nil), "破晓光保留防守资源，当前没有值得抵消的伤害或状态"}
	d := newDawnPosition(s, opts)
	risk := d.incomingThreat()
	risk = p.coachDefend(s, opts, risk, 35)
	// Even a small leech hit can repeatedly move the opposing hero out
	// of lethal range. Stop the life gain while a return shot is ready.
	if p.encounter == "" && s.Adventure.Node == "" && s.Spell != nil && s.Spell.Skill != nil &&
		s.Spell.Skill.Number == moonSuck && dawnReady(d.dawn) && d.dawn.AttackPower > 8 &&
		d.Opponent.Hero != nil && d.Opponent.Hero.Life <= d.dawn.Attack {
		risk = max(risk, 65)
	}
	if risk < 35 || s.Spell == nil {
		return decline
	}
	// Keep an active Dawn for the counterattack when the opponent can
	// otherwise trade a minor hit for our entire turn, every round.
	if p.encounter == "" && s.Adventure.Node == "" && d.dawn != nil && d.dawn.AttackPower > 8 &&
		d.nextLight >= 5 && d.You.Hero != nil && d.You.Hero.Life > 2 &&
		(d.You.DeckCount == 0 || d.dawn.Attack >= 3) {
		hit := opts[d.You.Hero.ID].Incoming
		safe := hit == nil || !hit.Destroyed && d.You.Hero.Life-hit.Damage-hit.EffectDamage-hit.Burn-d.You.Hero.Statuses[game.StatusBurn] > 1
		if safe && risk < 100 {
			// Only sources still upright after this defense can pay for Dawn.
			// Elements left in the current pool may expire before our turn.
			next := s
			next.You.Elements, next.You.Strict = nil, 0
			if _, ids, ok := defensivePayment(next, opts, d.dawn.AttackCost, true); ok {
				choices := maps.Clone(opts)
				delete(choices, d.dawn.ID)
				for _, id := range ids {
					opt := choices[id]
					opt.CanOverexert = false
					choices[id] = opt
				}
				return p.singleMainDefense(s, choices, risk, decline)
			}
		}
	}
	return p.singleMainDefense(s, opts, risk, decline)
}

func (p *Policy) singleMainDefense(s state, opts map[string]game.DecisionCard, risk int, decline Decision) Decision {
	best, chosen := 10000, decline
	eachDefense(availableDefenseSources(s, opts), func(main *card, boosts []string, cost map[string]int, power int) {
		if power < s.defensePower() {
			return
		}
		pay, sources, ok := defensivePayment(s, opts, cost, true)
		if !ok {
			return
		}
		penalty := 4*sum(cost) + 6*len(sources) + 8*len(boosts)
		if main.Number == dawnSpell {
			penalty += 12
		}
		if p.profile == DreamWaterProfileID && main.Number == dreamMind {
			penalty += 22
		}
		for _, id := range sources {
			if s.You.Hero != nil && id == s.You.Hero.ID {
				penalty += 13
			}
		}
		move := defenseAction(main, boosts, sources, pay)
		if penalty < best && (risk >= 70 || penalty < risk) && !p.blocked[Fingerprint(move)] {
			best, chosen = penalty, Decision{move, "防守：用同一席的主防和强化覆盖来袭威力"}
		}
	})
	return chosen
}
