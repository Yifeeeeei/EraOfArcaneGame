package bot

import (
	"eraofarcane/game"
	"sort"
	"strings"
)

const (
	dawnSpell       = "3511010"
	dawnArchmage    = "1511002"
	dawnPegasus     = "1511003"
	dawnPrince      = "1511101"
	dawnProphet     = "1511103"
	dawnTitan       = "1521002"
	dawnTwins       = "1521005"
	dawnFlower      = "1521006"
	dawnSunwheel    = "1521011"
	dawnPony        = "1521012"
	dawnWitch       = "1521015"
	dawnChild       = "1521102"
	dawnGuardian    = "1521103"
	dawnGuard       = "1521107"
	dawnDog         = "1521113"
	dawnSupplicant  = "1521114"
	dawnTwin        = "1501001"
	dawnPanacea     = "2511001"
	dawnRune        = "2521002"
	dawnRebirth     = "2521005"
	dawnCrystal     = "2521010"
	dawnStar        = "2521101"
	dawnBone        = "2521104"
	dawnAngelPrayer = "2521110"
	dawnUnity       = "2521112"
	dawnHealing     = "3521001"
	dawnBarrier     = "3521003"
	dawnCleave      = "3521006"
	dawnCall        = "3521007"
	dawnShelter     = "3521011"
	dawnMoon        = "3521013"
	dawnBlessing    = "3521014"
	dawnGospel      = "3521101"
	dawnMissile     = "3521103"
	dawnReturn      = "3521106"
	dawnHope        = "3501001"
	dawnAttackPower = 9
)

type dawnPosition struct {
	state
	options      map[string]game.DecisionCard
	dawn         *card
	available    map[string]int
	enemyBudget  map[string]int
	enemyDefense int
	space        int
	nextLight    int
	companions   int
	wounded      int
}

func newDawnPosition(s state, opts map[string]game.DecisionCard) dawnPosition {
	d := dawnPosition{state: s, options: opts, space: 9 - len(s.You.units())}
	d.dawn = dawnFind(s.You.Skills, dawnSpell)
	d.available = plus(s.You.Elements, nil)
	for _, source := range incomes(s, opts, nil) {
		d.available = plus(d.available, source.gain)
	}
	for _, c := range s.You.field() {
		if c == nil {
			continue
		}
		if c.Position != nil && c.Life < c.MaxLife {
			d.wounded++
		}
		if c.Statuses[game.StatusFreeze] > 0 || c.Statuses[game.StatusCooldown] > 0 ||
			c.Life == 1 && c.Statuses[game.StatusBurn] > 0 {
			continue
		}
		d.nextLight += c.Gain["光"] + c.Gain["无"]
	}
	for _, c := range s.You.Hand {
		if c != nil && c.Type == "伙伴" {
			d.companions++
		}
	}
	d.enemyBudget = dawnPublicBudget(s.Opponent)
	d.enemyDefense = dawnPublicDefense(s.Opponent, d.enemyBudget)
	if s.Adventure.Node == "" && s.EnemyDefensePower != nil {
		d.enemyDefense = *s.EnemyDefensePower
	}
	return d
}

func dawnFind(cards []*card, cardNumber string) *card {
	for _, c := range cards {
		if c != nil && c.Number == cardNumber {
			return c
		}
	}
	return nil
}

func dawnLight(amount int) map[string]int { return map[string]int{"光": amount} }

func (d dawnPosition) payable(cost map[string]int) bool {
	_, ok := payment(d.state, d.available, cost)
	return ok
}

func (d dawnPosition) deckHas(lightSpirit bool) bool {
	for _, c := range d.You.Deck {
		if c != nil && c.Type == "伙伴" && c.Category == "光" && (!lightSpirit || strings.Contains(c.Tag, "精灵")) {
			return true
		}
	}
	return false
}

func dawnKeepsHand(s state) bool {
	firstBudget := 4
	if s.Mode.Team(s.First) == s.Mode.Team(s.You.ID) {
		firstBudget = 2
	}
	for _, first := range s.You.Hand {
		if first == nil || first.Type != "伙伴" || first.Gain["光"] == 0 || sum(first.Cost) > firstBudget {
			continue
		}
		if first.Number == dawnTwins {
			return true
		}
		for _, next := range s.You.Hand {
			if next != nil && next != first && next.Type == "伙伴" && sum(next.Cost) <= 2+first.Gain["光"] {
				return true
			}
		}
	}
	return false
}

func (d dawnPosition) delayedOpening() *card {
	if ownTurn(d.state) != 1 || d.dawn != nil || d.space == 0 {
		return nil
	}
	if d.heroAtRisk() || !d.options[dawnID(d.You.Pool, dawnSpell)].CanLearn {
		return nil
	}
	var best *card
	for _, c := range d.You.Hand {
		if c == nil || !d.options[c.ID].CanSummon || c.Gain["光"] == 0 || !d.payable(c.Cost) {
			continue
		}
		// If learning and useful development fit the same budget, the first
		// summon should count for Dawn.
		if d.payable(plus(c.Cost, dawnLight(2))) {
			return nil
		}
		pos, ok := d.placement(c, "")
		if !ok {
			continue
		}
		projected := d.You
		projected.Units[pos.Col][pos.Row] = c
		if c.Life <= d.publicDamage(projected, c, pos) {
			continue
		}
		next := d.nextLight + c.Gain["光"] - 2
		followUp := c.Number == dawnTwins && next >= 1
		for _, other := range d.You.Hand {
			if other != nil && other != c && other.Type == "伙伴" && other.Gain["光"] > 0 && sum(other.Cost) <= next {
				followUp = true
			}
		}
		if followUp && (best == nil || d.summonValue(c) > d.summonValue(best)) {
			best = c
		}
	}
	return best
}

func dawnID(cards []*card, cardNumber string) string {
	if c := dawnFind(cards, cardNumber); c != nil {
		return c.ID
	}
	return ""
}

type dawnIntent struct {
	intent
	preload  map[string]int
	followUp string
}

type dawnMoves []dawnIntent

func (m *dawnMoves) add(move game.ActionMessage, cost map[string]int, score int, reason string) {
	if score > 0 {
		*m = append(*m, dawnIntent{intent: intent{move, cost, score, reason}})
	}
}

func (p *Policy) dawnMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newDawnPosition(s, opts)
	var moves dawnMoves
	early := d.delayedOpening()
	d.addAttacks(&moves)
	d.addSkillMoves(&moves, early, p.cycled)
	d.addItemMoves(&moves)
	if s.Adventure.Node != "" {
		d.addExpeditionMoves(&moves)
	}
	for _, c := range d.You.Hand {
		if c == nil || !opts[c.ID].CanSummon {
			continue
		}
		score := d.summonValue(c)
		if d.Adventure.Node != "" && d.nextLight < 7 && c.Gain["光"] > 0 {
			score = 730 + 32*c.Gain["光"] - 9*sum(c.Cost)
			if c.HasPrayer {
				score += 40
			}
		}
		if d.blocksBlade(c) {
			score = max(score, 850+min(c.Life, 3)*5-sum(c.Cost))
		}
		if c == early {
			score = 900
		}
		planned := c.ID == p.dawnFollowUp
		if planned {
			// The previous spell cleared a friendly slot and prepaid this
			// summon. Preserve that commitment across learned re-ranking.
			score = 1000
		}
		if pos, ok := d.placement(c, ""); ok && (planned || d.lastSpaceUseful(c)) {
			moves.add(dawnSummon(c, pos), c.Cost, score, "破晓光召唤："+c.Name)
		}
	}
	d.addSelfClear(&moves)
	if s.Adventure.Node == "" && p.encounter == "" {
		moves = p.coachRank(d, moves, 100)
		d.childBeforeHealer(moves)
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 100 {
		for _, m := range moves {
			if m.preload != nil {
				if _, ready := payment(s, s.You.Elements, m.preload); !ready {
					if next, ok := p.fund(s, opts, m.move, m.preload); ok && next.Action != m.move.Action {
						return Decision{next, m.reason + "，先备齐两段费用"}
					}
					continue
				}
			}
			if next, ok := p.fund(s, opts, m.move, m.cost); ok {
				if next.Action == "cast_spell" && m.followUp != "" {
					p.dawnFollowUp = m.followUp
				}
				if next.Action == "summon" && text(next.Data["instance_id"]) == p.dawnFollowUp {
					p.dawnFollowUp = ""
				}
				return Decision{next, m.reason}
			}
		}
	}
	return Decision{action("end_turn", nil), "破晓光结束回合，保留后续负载与防守"}
}

// ArcaneCoach zz_child.go applies this ordering after self-play scoring.
// Keep an immediate rescue but use entry healing to trigger 神圣之子 when
// possible. Its first life gain can also produce a light load.
func (d dawnPosition) childBeforeHealer(moves dawnMoves) {
	for _, u := range d.You.units() {
		if u.Number == dawnChild && !u.UltimateUsed {
			return
		}
	}
	child, healer := -1, 0
	for i, m := range moves {
		if m.move.Action != "summon" || !d.payable(m.cost) {
			continue
		}
		c := d.You.find(text(m.move.Data["instance_id"]))
		if c == nil {
			continue
		}
		switch c.Number {
		case dawnChild:
			child = i
		case dawnFlower, dawnGuardian:
			if m.score < 1000 {
				healer = max(healer, m.score)
			}
		}
	}
	if child >= 0 && healer >= moves[child].score {
		moves[child].score = healer + 1
	}
}

func dawnSummon(c *card, pos game.Position) game.ActionMessage {
	return action("summon", map[string]any{"instance_id": c.ID, "col": pos.Col, "row": pos.Row})
}

func (d dawnPosition) summonValue(c *card) int {
	switch c.Number {
	case dawnTwins:
		return 535
	case dawnTwin, dawnDog:
		return 490
	case dawnFlower:
		if d.heroAtRisk() && d.You.Hero.Statuses[game.StatusBurn] > 0 && d.You.Hero.Life == 1 {
			return 1200
		}
		if child := dawnFind(d.You.units(), dawnChild); child != nil && !child.UltimateUsed {
			return 540
		}
		return 480
	case dawnPony:
		if d.nextLight < 7 {
			return 550
		}
		return 505
	case dawnProphet:
		if d.Opponent.DeckCount > 0 && ownTurn(d.state) >= 4 && d.You.DeckCount <= 8 {
			return 525
		}
		return 465
	case dawnGuardian:
		if child := dawnFind(d.You.units(), dawnChild); child != nil && !child.UltimateUsed {
			return 540
		}
		return 470
	case dawnChild:
		if dawnFind(d.You.Hand, dawnStar) != nil || dawnFind(d.You.Hand, dawnFlower) != nil ||
			dawnFind(d.You.Hand, dawnGuardian) != nil || dawnFind(d.You.Skills, dawnBlessing) != nil {
			return 555
		}
		return 445
	case dawnGuard:
		if sum(c.Cost) == 0 {
			return 700
		}
		return 445
	case dawnSupplicant:
		return 395 + min(d.wounded, 4)*47
	case dawnPrince:
		if d.visibleSpellPressure() > 0 {
			return 560
		}
		return 445
	case dawnPegasus:
		bestSpell := d.visibleSpellPressure()
		if bestSpell == 0 {
			return 390
		}
		if d.heroAtRisk() && d.pegasusCanProtect() {
			return 1150
		}
		return 575
	case dawnTitan:
		if d.You.DeckCount > 0 && len(d.You.Hand) <= 4 {
			return 580
		}
		return 440
	case dawnWitch:
		if d.dawn != nil && d.dawn.AttackPower < dawnAttackPower {
			return 505
		}
		return 385
	case dawnArchmage:
		if d.dawn == nil {
			return 0
		}
		if d.options[d.dawn.ID].CanCast && d.dawn.AttackPower >= dawnAttackPower && d.payable(plus(c.Cost, dawnLight(3))) {
			return 785
		}
		if !d.dawn.Horizontal && d.dawn.AttackPower >= 5 && d.payable(plus(c.Cost, dawnLight(3))) && d.liveDawnTargets(4) {
			return 785
		}
		return 605
	case dawnSunwheel:
		if d.dawn == nil {
			if d.Adventure.Node != "" && dawnFind(d.You.Skills, dawnMissile) != nil {
				return 530
			}
			return 0
		}
		if d.dawn.Horizontal && d.options[d.dawn.ID].CanCastAfterReset && d.resetAttackAfter(c.Cost) > 0 {
			return 815
		}
		if d.dawn.AttackPower >= 7 || d.nextLight < 7 {
			return 520
		}
		return 390
	}
	return 435
}

func (d dawnPosition) lastSpaceUseful(c *card) bool {
	if d.space != 1 {
		return true
	}
	if d.dawn != nil && d.dawn.AttackPower == dawnAttackPower-1 &&
		c.Gain["光"] > 0 && !d.dawn.Horizontal && d.payable(plus(c.Cost, dawnLight(3))) && d.liveDawnTargets(1) {
		return true
	}
	for _, other := range d.You.Hand {
		if other != nil && other != c && d.options[other.ID].CanSummon &&
			d.summonValue(other) >= 560 && d.summonValue(other) > d.summonValue(c)+35 &&
			(sum(other.Cost) <= d.nextLight || d.payable(other.Cost)) {
			return false
		}
	}
	return true
}

func (d dawnPosition) addSkillMoves(moves *dawnMoves, delayed *card, cycled map[string]bool) {
	for _, c := range d.You.Pool {
		if c == nil || !d.options[c.ID].CanLearn || cycled[c.ID] || c.Number == dawnSpell && delayed != nil {
			continue
		}
		score := d.skillValue(c)
		if d.Adventure.Node == "" && d.space > 1 && d.companions > 0 && (c.Number == dawnMoon || c.Number == dawnBarrier || c.Number == dawnShelter) && !d.heroAtRisk() {
			// Build load and Dawn's power first. Learn a purely defensive
			// spell with spare elements before the enemy gets a real threat.
			score = min(score, 330)
		}
		if score == 0 {
			continue
		}
		replace, ok := d.skillSlot(c, cycled)
		if ok {
			moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.LearnCost, score, "破晓光学习："+c.Name)
		}
	}
	for _, c := range d.You.Skills {
		if c == nil || !d.options[c.ID].CanCast {
			continue
		}
		opt := d.options[c.ID]
		switch c.Number {
		case dawnHope, dawnCall, dawnBlessing:
			score := d.supportValue(c)
			moves.add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), opt.UseCost, score, "破晓光辅助："+c.Name)
		case dawnHealing, dawnShelter:
			for _, target := range opt.FriendlyTargets {
				u := d.You.find(target.InstanceID)
				if u == nil {
					continue
				}
				score := d.healValue(u, 2)
				if c.Number == dawnShelter {
					score = d.shelterValue(u)
				}
				moves.add(dawnCast(c, target, &d.You.ID, nil), target.Cost, score, "保护友方："+u.Name)
			}
		}
	}
}

func (d dawnPosition) skillValue(c *card) int {
	// Adventure playtests use the same seat controller with a starter pool.
	// Before acquiring Dawn, develop a real attack line instead of reserving
	// several slots for support cards that never have a finisher to protect.
	if d.Adventure.Node != "" && d.dawn == nil && dawnFind(d.You.Pool, dawnSpell) == nil {
		switch c.Number {
		case dawnCleave:
			return 710
		case "3521015": // 寂灭之光
			if d.nextLight >= 7 {
				return 735
			}
		case "3521008", dawnReturn:
			if len(d.Opponent.units()) > 1 {
				return 575
			}
		case dawnMissile:
			if d.Opponent.front() == 0 {
				return 745
			}
			return 590
		case dawnGospel:
			return 590
		case dawnHope, dawnCall:
			if d.nextLight < 7 && d.companions == 0 {
				return 830
			}
			return 0
		case dawnShelter, dawnBlessing:
			return 0
		}
	}
	switch c.Number {
	case dawnSpell:
		return 880
	case dawnHope, dawnCall:
		if d.deckHas(false) && (d.space > 0 || d.companions == 0) {
			return 620
		}
	case dawnMoon, dawnBarrier:
		power := d.visibleSpellPressure()
		if power == 0 {
			return 0
		}
		if c.Number == dawnMoon {
			if d.heroAtRisk() && power <= 6 {
				return 1100
			}
			if power <= 6 || d.nextLight >= 5 {
				return 600
			}
		}
		if c.Number == dawnBarrier && (dawnFind(d.You.Skills, dawnMoon) == nil && power > 6 || power == 7 || power > 7 && d.nextLight >= 6) {
			if d.heroAtRisk() && power <= 7 {
				return 1110
			}
			return 565
		}
	case dawnShelter:
		if best := d.bestAlly(d.shelterValue); best > 0 && d.payable(plus(c.LearnCost, c.AttackCost)) {
			return best + 5
		}
	case dawnHealing:
		if d.bestAlly(func(u *card) int { return d.healValue(u, 2) }) > 0 {
			return 460
		}
	case dawnBlessing:
		if d.supportValue(c) > 0 && d.nextLight < 9 {
			return 380
		}
	case dawnReturn:
		// Learn the second area spell once the board supplies both power
		// and the income to use it. A crowded front can also block Dawn.
		if d.Adventure.Node == "" && d.nextLight >= 7 && (d.space <= 4 || d.companions == 0) {
			for _, target := range d.options[c.ID].Targets {
				if len(target.Impacts) >= 2 && target.Power >= 6 {
					return 495
				}
			}
			if d.canPressure() {
				return 410
			}
		}
	case dawnCleave, dawnGospel, dawnMissile:
		if ownTurn(d.state) >= 4 && d.nextLight >= 6 && d.hasUsefulLateSpell(c) {
			if d.canPressure() {
				return 395
			}
			return 315
		}
	}
	return 0
}

func (d dawnPosition) skillSlot(c *card, cycled map[string]bool) (string, bool) {
	for _, slot := range d.You.Skills {
		if slot == nil {
			return "", true
		}
	}
	if len(d.You.Skills) < d.You.SkillSlots {
		return "", true
	}
	for _, id := range d.options[c.ID].LearnReplacementIDs {
		old := d.You.find(id)
		if old == nil || old.Number == dawnSpell || cycled[id] {
			continue
		}
		if c.Number == dawnSpell ||
			(old.Number == dawnHope || old.Number == dawnCall) && !d.deckHas(false) ||
			d.canPressure() && old.Number == dawnBlessing && d.supportValue(old) == 0 ||
			d.canPressure() && !c.Sorcery && !old.Sorcery && old.Number == dawnBarrier &&
				(dawnFind(d.You.Skills, dawnMoon) != nil || c.Number == dawnGospel) ||
			d.canPressure() && !c.Sorcery && old.Number == dawnHealing && d.bestAlly(func(u *card) int { return d.healValue(u, 2) }) < 650 ||
			old.Sorcery && d.skillValue(old) == 0 && c.Sorcery {
			return id, true
		}
	}
	return "", false
}

func (d dawnPosition) supportValue(c *card) int {
	if c.Number == dawnBlessing {
		return d.bestAlly(d.blessValue)
	}
	if !d.deckHas(false) || len(d.You.Hand) >= 5 || d.space == 0 && d.companions > 0 {
		return 0
	}
	if d.companions == 0 && d.space > 0 {
		return 580
	}
	if d.companions <= 1 && d.space > 0 {
		return 505
	}
	return 340
}

func (d dawnPosition) bestAlly(score func(*card) int) int {
	best := 0
	for _, u := range d.You.units() {
		best = max(best, score(u))
	}
	return best
}
