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
	available                                  map[string]int
}

func newDreamPosition(s state, opts map[string]game.DecisionCard) dreamPosition {
	d := dreamPosition{state: s, opts: opts, mind: dawnFind(s.You.Skills, dreamMind), available: plus(s.You.Elements, nil)}
	for _, source := range dreamIncomes(s, opts) {
		d.available = plus(d.available, source.gain)
	}
	d.nextWater = nextWaterSupply(s.You)
	d.pressure = dreamPublicPressure(s)
	d.defense = dawnPublicDefenseAfterReset(s.You)
	budget := s.EnemyDefenseLoad
	if budget == nil {
		budget = dawnPublicBudget(s.Opponent)
	}
	enemy := s.Opponent
	enemy.Strict = max(enemy.Strict, s.EnemyDefenseStrict)
	d.enemyDefense = dreamPublicDefense(enemy, budget, s.Mode == game.ModeTeams)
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

func dreamPublicPressure(s state) int {
	available := dawnPublicBudget(s.Opponent)
	for _, unit := range s.Opponent.field() {
		if unit != nil && unit.Horizontal && unit.Statuses[game.StatusFreeze] == 0 && unit.Statuses[game.StatusCooldown] == 0 {
			available = plus(available, unit.Gain)
		}
	}
	pressure := 0
	for _, c := range s.Opponent.spells() {
		if c == nil || !c.CanAttack || c.Sorcery || c.Horizontal && c.Statuses[game.StatusFreeze] > 0 || c.Statuses[game.StatusCooldown] > 0 {
			continue
		}
		if _, ok := game.DecisionPayment(available, c.AttackCost, s.Opponent.Strict, s.Opponent.Light, s.Opponent.LightCost); ok {
			if s.You.Shield < c.Attack || c.Attack == 0 {
				pressure = max(pressure, c.AttackPower)
			}
		}
	}
	return pressure
}

func dawnPublicDefenseAfterReset(p player) int {
	q := p
	q.Skills = nil
	for _, c := range p.spells() {
		if c != nil && (!c.Horizontal || c.Statuses[game.StatusFreeze] == 0) {
			copy := *c
			copy.Horizontal = false
			q.Skills = append(q.Skills, &copy)
		}
	}
	q.Equipment = nil
	q.Units = [3][3]*card{}
	return dawnPublicDefense(q, plus(map[string]int{"水": nextWaterSupply(p)}, p.Elements))
}

func dreamPublicDefense(enemy player, available map[string]int, singleMain bool) int {
	if singleMain {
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
	var visit func(int, bool, int, map[string]int)
	visit = func(i int, hasMain bool, power int, cost map[string]int) {
		if _, ok := game.DecisionPayment(available, cost, enemy.Strict, enemy.Light, enemy.LightCost); !ok {
			return
		}
		if hasMain {
			best = max(best, power)
		}
		if i == len(ready) {
			return
		}
		c := ready[i]
		visit(i+1, hasMain, power, cost)
		if c.CanDefend {
			visit(i+1, true, power+c.DefensePower, plus(cost, c.DefenseCost))
		}
		if c.CanDefenseBoost && (!c.CanDefend || c.DefenseBoostPower > c.DefensePower) {
			visit(i+1, hasMain, power+c.DefenseBoostPower, plus(cost, c.DefenseBoostCost))
		}
	}
	visit(0, false, 0, nil)
	return best
}

func (p *Policy) dreamMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newDreamPosition(s, opts)
	var moves []intent
	add := func(move game.ActionMessage, cost map[string]int, score int, reason string) {
		moves = append(moves, intent{move, cost, score, reason})
	}
	d.develop(p.cycled, add)
	d.attackMoves(add)
	d.refreshMoves(add)
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 100 {
		for _, m := range moves {
			if m.score > 0 {
				if move, ok := p.dreamFund(d, m); ok {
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
		}
		if score > best {
			best, candidate = score, source
		}
	}
	_, payable := payment(d.state, available, m.cost)
	return candidate.move, payable && candidate.source != nil
}
