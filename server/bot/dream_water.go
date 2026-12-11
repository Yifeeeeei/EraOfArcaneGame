package bot

import (
	"eraofarcane/game"
	"sort"
)

const (
	dreamMind       = "3211101"
	dreamRivers     = "3201001"
	dreamMirrorWall = "3221103"
	dreamDivination = "3221007"
	dreamDispel     = "3221008"
	dreamWave       = "3221101"
	dreamSnow       = "3221108"
	dreamIcicle     = "3221002"
	dreamCold       = "3221003"
	dreamDragon     = "3221102"
	dreamSlash      = "3221109"
	dreamSprite     = "1021007"
	dreamMermaid    = "1211001"
	dreamWhale      = "1211102"
	dreamWendy      = "1211103"
	dreamDolphin    = "1221001"
	dreamWolf       = "1221007"
	dreamGuard      = "1221010"
	dreamWarlock    = "1221011"
	dreamPrince     = "1221012"
	dreamFish       = "1221014"
	dreamMammoth    = "1221104"
	dreamMage       = "1221112"
	dreamAntimage   = "1221115"
	dreamWand       = "2021003"
	dreamLeaf       = "2021101"
	dreamTear       = "2211001"
	dreamHeart      = "2221001"
	dreamBracelet   = "2221007"
	dreamAria       = "2221014"
	dreamSpring     = "2221101"
	dreamMirror     = "2221107"
	dreamBloom      = "2201101"
	dreamMana       = "2201102"
	dreamRipple     = "2201103"
)

type dreamPosition struct {
	state
	opts                                       map[string]game.DecisionCard
	mind                                       *card
	nextWater, pressure, defense, enemyDefense int
	spellDamage, directDamage                  int
	guardActive                                bool
	afterDispel                                int
	available                                  map[string]int
}

func newDreamPosition(s state, opts map[string]game.DecisionCard) dreamPosition {
	d := dreamPosition{state: s, opts: opts, mind: dawnFind(s.You.Skills, dreamMind), available: plus(s.You.Elements, nil)}
	for _, source := range dreamIncomes(s, opts) {
		d.available = plus(d.available, source.gain)
	}
	d.nextWater = nextWaterSupply(s.You)
	d.pressure, d.spellDamage, d.directDamage = dreamPublicPressure(s)
	d.defense = dreamDefenseAfterReset(s.You)
	ordinal := max(0, s.Number-1)*2 + 1
	if s.Turn != s.First {
		ordinal++
	}
	for _, modifier := range s.You.Modifiers {
		if modifier.Type == game.TempModAllSpellDamageZeroUntilEnd && modifier.ExpiresAtOrdinal > ordinal {
			d.guardActive = true
		}
	}
	budget := s.EnemyDefenseLoad
	if budget == nil {
		budget = dawnPublicBudget(s.Opponent)
	}
	enemy := s.Opponent
	enemy.Strict = max(enemy.Strict, s.EnemyDefenseStrict)
	if s.EnemyDefensePower != nil {
		d.enemyDefense = *s.EnemyDefensePower
	} else {
		d.enemyDefense = dreamPublicDefense(enemy, budget, s.Mode == game.ModeTeams, false)
	}
	if d.mind != nil && d.enemyDefense > 0 && dawnReady(dawnFind(d.You.Skills, dreamDispel)) {
		d.afterDispel = dreamPublicDefense(enemy, budget, s.Mode == game.ModeTeams, true)
	}
	return d
}

func dreamKeepsHand(s state) bool {
	budget := 4
	if s.You.ID == s.First || s.Mode == game.ModeTeams && s.You.ID/2 == s.First {
		budget = 2
	}
	low, follow := 0, 0
	for _, c := range s.You.Hand {
		if c != nil && c.Number != dreamLeaf && c.Cost["水"]+c.Cost["无"] <= budget && c.Gain["水"] > 0 {
			low++
			if c.Number == dreamPrince || c.Gain["水"] >= 2 {
				follow++
			}
		}
		if c != nil && (c.Number == dreamLeaf || c.Number == dreamWolf || c.Number == dreamAria) {
			follow++
		}
	}
	return low >= 2 || low == 1 && follow > 0
}

func nextWaterSupply(p player) int {
	load := 0
	for _, c := range p.field() {
		if c == nil || c.Statuses[game.StatusFreeze] > 0 && c.Horizontal || c.Position != nil && c.Life <= c.Statuses[game.StatusBurn] {
			continue
		}
		load += c.Gain["水"]
		if c.Number == dreamAria && c.Statuses["水之咏叹标记物"] > 0 {
			load += 3
		}
	}
	return load
}

func dreamIncomes(s state, opts map[string]game.DecisionCard) []income {
	result := incomes(s, opts, nil)
	for _, c := range s.You.Equipment {
		if c != nil && c.Number == dreamAria && opts[c.ID].CanPerTurn && opts[c.ID].CanConsume && c.Statuses["水之咏叹标记物"] > 0 {
			result = append(result, income{c, map[string]int{"水": 3}, dawnAbility(c, "per_turn"), 2})
		}
	}
	return result
}

func dreamPublicPressure(s state) (power, spellDamage, directDamage int) {
	enemy := s.Opponent
	available, strict := plus(s.EnemyDefenseLoad, nil), s.EnemyDefenseStrict
	if s.EnemyDefenseLoad == nil {
		available, strict = dawnPublicBudget(enemy), enemy.Strict
	}
	var attacks []*card
	for _, c := range s.Opponent.spells() {
		if !dawnReady(c) || !c.CanAttack || c.Sorcery {
			continue
		}
		if _, ok := game.DecisionPayment(available, c.AttackCost, strict, enemy.Light, enemy.LightCost); ok {
			power = max(power, c.AttackPower)
			if c.Attack > 0 {
				attacks = append(attacks, c)
			}
		}
	}
	sort.SliceStable(attacks, func(i, j int) bool { return attacks[i].Attack > attacks[j].Attack })
	for _, c := range attacks {
		pay, ok := game.DecisionPayment(available, c.AttackCost, strict, enemy.Light, enemy.LightCost)
		if !ok {
			continue
		}
		for elem, n := range pay {
			if elem == "无" {
				spent := min(n, strict)
				strict -= spent
				n -= spent
			}
			available[elem] -= n
		}
		spellDamage += c.Attack
	}
	for _, unit := range enemy.units() {
		if !unit.Horizontal && unit.Statuses[game.StatusStun] == 0 && unit.Position.Row == enemy.front() {
			directDamage += max(0, unit.Attack)
		}
	}
	return power, max(0, spellDamage-s.You.Shield), directDamage
}

func dreamDefenseAfterReset(p player) int {
	q := p
	q.Skills = nil
	for _, c := range p.spells() {
		if c != nil && c.Number != dreamMind && (!c.Horizontal || c.Statuses[game.StatusFreeze] == 0) {
			copy := *c
			copy.Horizontal = false
			q.Skills = append(q.Skills, &copy)
		}
	}
	q.Equipment = nil
	q.Units = [3][3]*card{}
	return dawnPublicDefense(q, plus(map[string]int{"水": nextWaterSupply(p)}, p.Elements))
}

func dreamPublicDefense(enemy player, available map[string]int, singleMain, nullifyStrongest bool) int {
	if singleMain && !nullifyStrongest {
		return dawnPublicDefense(enemy, available)
	}
	var ready []*card
	for _, c := range enemy.spells() {
		if dawnReady(c) && (c.CanDefend || c.CanDefenseBoost) {
			ready = append(ready, c)
		}
	}
	ready = ready[:min(10, len(ready))]
	best := 0
	var visit func(int, bool, int, int, map[string]int)
	visit = func(i int, hasMain bool, power, strongest int, cost map[string]int) {
		if _, ok := game.DecisionPayment(available, cost, enemy.Strict, enemy.Light, enemy.LightCost); !ok {
			return
		}
		if hasMain {
			remaining := power
			if nullifyStrongest {
				remaining -= strongest
			}
			best = max(best, remaining)
		}
		if i == len(ready) {
			return
		}
		c := ready[i]
		visit(i+1, hasMain, power, strongest, cost)
		if c.CanDefend && (!singleMain || !hasMain) {
			visit(i+1, true, power+c.DefensePower, max(strongest, c.DefensePower), plus(cost, c.DefenseCost))
		}
		if c.CanDefenseBoost && (singleMain || !c.CanDefend || c.DefenseBoostPower > c.DefensePower || sum(c.DefenseBoostCost) < sum(c.DefenseCost)) {
			visit(i+1, hasMain, power+c.DefenseBoostPower, max(strongest, c.DefenseBoostPower), plus(cost, c.DefenseBoostCost))
		}
	}
	visit(0, false, 0, 0, nil)
	return best
}

func (p *Policy) dreamMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newDreamPosition(s, opts)
	var moves dawnMoves
	add := func(move game.ActionMessage, cost map[string]int, score int, reason string, reserve ...map[string]int) {
		plan := dawnIntent{intent: intent{move, cost, score, reason}}
		if len(reserve) > 0 {
			plan.preload = reserve[0]
		}
		moves = append(moves, plan)
	}
	d.develop(p.cycled, add)
	d.attackMoves(add)
	d.refreshMoves(add)
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 100 {
		for _, m := range moves {
			if m.score > 0 {
				if _, ready := payment(s, s.You.Elements, m.preload); !ready {
					if move, ok := p.dreamFund(d, intent{m.move, m.preload, m.score, m.reason}); ok && move.Action != m.move.Action {
						return Decision{move, m.reason + "，先备好后续费用"}
					}
					continue
				}
				if move, ok := p.dreamFund(d, m.intent); ok {
					return Decision{move, m.reason}
				}
			}
		}
	}
	return Decision{action("end_turn", nil), "结束回合，保留能就绪的防守与水源"}
}

func (p *Policy) dreamFund(d dreamPosition, m intent) (game.ActionMessage, bool) {
	if pay, ok := payment(d.state, d.You.Elements, m.cost); ok {
		m.move.Data["payment"] = pay
		move := action(m.move.Action, m.move.Data)
		return move, !p.blocked[Fingerprint(move)]
	}
	choices := dreamIncomes(d.state, d.opts)
	available := d.You.Elements
	var candidate income
	best := -1000
	for _, source := range choices {
		if p.blocked[Fingerprint(source.move)] || source.source.ID == text(m.move.Data["attacker_id"]) {
			continue
		}
		if source.source.Number == dreamWand && d.mind != nil && d.mind.Horizontal && sum(d.opts[d.mind.ID].UseCost) < 3 {
			continue
		}
		available = plus(available, source.gain)
		score := -source.penalty
		if _, ok := payment(d.state, plus(d.You.Elements, source.gain), m.cost); ok {
			score += 100
		}
		if m.cost["水"] > d.You.Elements["水"] {
			score += min(m.cost["水"]-d.You.Elements["水"], source.gain["水"]) * 8
			if source.source.Number == dreamPrince && source.source.Statuses[game.StatusMastery] < 2 && d.shouldAdvancePrince() {
				score += 25
			}
		}
		if score > best {
			best, candidate = score, source
		}
	}
	_, payable := payment(d.state, available, m.cost)
	return candidate.move, payable && candidate.source != nil
}
