package bot

import (
	"sort"
	"strings"

	"eraofarcane/game"
	"eraofarcane/model"
)

// The first three pairs define an encounter's opening. The bot gets one
// standard mulligan, never a fixed hand or knowledge of future draws.
func (p *Policy) riverSignature(c *card) bool {
	for _, id := range strings.Fields(riverEncounters[p.encounter].pairs)[:3] {
		if c.Number == id {
			return true
		}
	}
	return false
}

func (p *Policy) riverKeep(s state) bool {
	early, signature := 0, false
	for _, c := range s.You.Hand {
		if c != nil && sum(c.Cost) <= 3 {
			signature = signature || p.riverSignature(c)
			if sum(c.Gain) > 0 {
				early++
			}
		}
	}
	return early >= 2 || early > 0 && signature
}

func (p *Policy) riverMain(s state, opts map[string]game.DecisionCard) Decision {
	var moves []intent
	add := func(a game.ActionMessage, cost map[string]int, score int, reason string) {
		moves = append(moves, intent{a, cost, score, reason})
	}
	spells := s.You.spells()
	attack := dawnPosition{state: s, options: opts, available: dawnPublicBudget(s.You), enemyDefense: publicDefensePower(s)}
	turn := s.Adventure.EnemyTurn
	learned := 0
	for _, c := range spells {
		if c == nil {
			continue
		}
		learned++
		o := opts[c.ID]
		if !o.CanCast {
			continue
		}
		if c.Sorcery {
			switch c.Number {
			case "3621009":
				// Terror only counts two different weakened spells. Don't pay
				// for a third curse or let setup crowd out the attack itself.
				if riverCurseReady(attack, o.UseCost) {
					add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 510, "分散虚弱，为恐吓增加威力和伤害")
				}
			case "3621010":
				if turn == 1 {
					continue // keep the blast ready for the first summoned sacrifice
				}
				for _, u := range s.You.units() {
					if u.Type == "伙伴" && u.Position != nil && u.Position.Row == s.You.front() && u.Category == model.ElementShadow {
						add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 520, "血魔爆献祭前排，让亡者之怒成长")
						break
					}
				}
			}
			continue
		}
		// A scripted blade replaces combat spell attacks for the whole turn.
		if s.Adventure.BladeTurn {
			continue
		}
		for _, target := range o.Targets {
			if len(target.Impacts) == 0 {
				continue
			}
			score := 320 + min(10, target.Power) - 3*sum(target.Cost)
			for _, hit := range target.Impacts {
				unit := s.Opponent.find(hit.InstanceID)
				if unit == nil {
					continue
				}
				score += p.riverTarget(s, unit, hit.Damage+hit.EffectDamage+hit.Burn)
				control := spellStatusLoss(unit, hit, false)
				if p.encounter == "frost" {
					control *= 2
				}
				score += control
			}
			score += p.riverAttackBonus(s, c, target)
			// Boost only against visible, payable defense. Always retain the
			// cheaper unboosted line as a fallback when load is tight.
			if target.Power <= attack.enemyDefense {
				if cost, ids, ok := riverBoost(attack, c, target); ok {
					add(dawnCast(c, target, nil, ids), cost, score+24-sum(cost), c.Name+"强化攻击")
				}
			}
			add(dawnCast(c, target, nil, nil), target.Cost, score, c.Name+"攻击")
		}
	}
	for _, c := range s.You.field() {
		if c == nil {
			continue
		}
		o := opts[c.ID]
		for _, pos := range o.AttackTargets {
			target := s.Opponent.Units[pos.Col][pos.Row]
			if target == nil {
				continue
			}
			score := 500 + p.riverTarget(s, target, c.Attack)
			add(action("attack", map[string]any{"attacker_id": c.ID, "target_col": pos.Col, "target_row": pos.Row}), o.DirectAttackCost, score, c.Name+"直接攻击")
		}
	}
	if learned < min(s.You.SkillSlots, p.riverSkillLimit(s)) {
		for rank, id := range strings.Fields(riverEncounters[p.encounter].skills) {
			c := dawnFind(s.You.Pool, id)
			if c == nil || !opts[c.ID].CanLearn {
				continue
			}
			score := 285 - 18*rank
			switch {
			case p.encounter == "frost" && learned > 0 && dawnFind(spells, "3221005") == nil:
				// Build water load ahead of the third-turn freeze. Let that
				// cover learning the splash spell against a crowded board.
				if id == "3221005" && turn >= 3 && len(s.Opponent.units()) >= 3 {
					score = 470
				} else if id != "3221005" {
					score = 100
				}
			case p.encounter == "altar" && id == "3621005":
				// Prepare the finisher during the last blade turn. The spell
				// is visible in the skill area before it can launch.
				if turn < 6 {
					continue
				}
				score = 600
			case p.encounter == "altar" && learned == s.You.SkillSlots-1 && dawnFind(spells, "3621005") == nil:
				continue
			case p.encounter == "altar" && s.Adventure.Hard && id == "3621109" && turn >= 4:
				score = 470 // punish a dense formation with Soul-Rending Scream
			case learned == 0:
				score += 100
			case learned >= 3:
				score -= 55
			}
			add(action("learn_skill", map[string]any{"instance_id": c.ID}), c.LearnCost, score, "学习"+c.Name)
		}
	}
	// Limit the number of extra bodies on the introductory route. An
	// endless supply of revived blockers makes the first fork drag on.
	full := false
	if !s.Adventure.Hard || p.encounter == "shoal" {
		count := len(s.You.units())
		switch p.encounter {
		case "bones":
			full = count >= 3
		case "shoal", "echo", "pillars":
			full = count >= 4
		case "bridge":
			full = count >= 5
		}
	}
	for _, c := range s.You.Hand {
		if c == nil || (full && !c.Equipment) {
			continue
		}
		score := 150 + 16*sum(c.Gain) - 5*sum(c.Cost)
		if p.riverSignature(c) {
			score += 70
		}
		score += p.riverDeployBonus(s, c)
		if c.Number == "1021006" && len(s.You.Hand) <= 2 {
			score += 35
		}
		if c.Number == "1021014" && turn > 1 && learned < 2 && !s.Adventure.BladeTurn {
			score += 155
		}
		if c.Equipment && c.CanPlace {
			add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, score, "装备"+c.Name)
		} else if opts[c.ID].CanSummon {
			pos, ok := p.riverPlacement(s, c)
			if ok {
				add(action("summon", map[string]any{"instance_id": c.ID, "col": pos.Col, "row": pos.Row}), c.Cost, score, "部署"+c.Name)
			}
		}
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 80 {
		for _, m := range moves {
			if a, ok := p.fund(s, opts, m.move, m.cost); ok {
				return Decision{a, m.reason}
			}
		}
	}
	return Decision{action("end_turn", nil), "结束回合"}
}

func riverCurseReady(attack dawnPosition, cost map[string]int) bool {
	weakened, fresh := 0, false
	for _, target := range attack.Opponent.spells() {
		if target == nil || target.Sorcery {
			continue
		}
		if target.Statuses[game.StatusWeaken] == 0 {
			fresh = true
		} else {
			weakened++
		}
	}
	if !fresh || weakened >= 2 {
		return false
	}
	if terror := dawnFind(attack.You.spells(), "3621105"); terror != nil {
		if opt := attack.options[terror.ID]; opt.CanCast {
			return attack.payable(plus(cost, opt.UseCost))
		}
	}
	return false
}

func (p *Policy) riverAttackBonus(s state, c *card, t game.DecisionTarget) int {
	switch p.encounter {
	case "bones", "gate":
		if c.Number == "3621008" && t.Power >= 4 {
			return 32
		}
	case "echo":
		if c.Number == "3621105" {
			return 35
		}
	case "bridge":
		// Pick off the unit behind the one that intercepted the blade.
		if c.Pierce && t.Position.Row > s.Opponent.front() {
			return 34
		}
	case "pillars":
		if c.Number == "3621003" {
			return 25 * len(t.Impacts)
		}
	case "altar":
		if c.Number == "3621102" && t.Damage >= 2 {
			return 45 // return damage taken while the two-turn window is open
		}
		if s.Adventure.EnemyTurn >= 7 && c.Number == "3621005" {
			return 80
		}
	}
	return 0
}

func (p *Policy) riverDeployBonus(s state, c *card) int {
	switch p.encounter {
	case "bones":
		if c.Number == "1621006" || c.Number == "1621011" {
			return 55 // grow Nightmare and Fury off the same death
		}
	case "echo":
		if c.Number == "1621005" && len(s.Opponent.spells()) != 0 {
			return 170 // weaken before Terror is evaluated
		}
	case "frost":
		if c.Number == "1221103" || c.Number == "1221004" && len(s.Opponent.units()) > 1 {
			return 100
		}
	case "gate":
		if c.Number == "1621008" || c.Number == "1621112" {
			return 100
		}
	case "altar":
		if s.Adventure.EnemyTurn <= 2 && (sum(c.Gain) >= 2 || c.Number == "1621016" || c.Number == "1621112") {
			return 230 // build load and a guard before learning extra spells
		}
		if c.Number == "1621006" || c.Number == "1021011" {
			return 125
		}
	}
	return 0
}

// If an outright breakthrough is too expensive, make one worthwhile
// attack that requires several cards to defend, instead of many small ones.
func riverBoost(attack dawnPosition, c *card, target game.DecisionTarget) (map[string]int, []string, bool) {
	if cost, ids, ok := attack.attackBudget(c, target, 0, nil); ok {
		return cost, ids, true
	}
	strongest := 0
	for _, skill := range attack.Opponent.spells() {
		if skill != nil && !skill.Horizontal && skill.CanDefend {
			strongest = max(strongest, skill.DefensePower)
		}
	}
	if strongest < target.Power || strongest >= attack.enemyDefense {
		return nil, nil, false
	}
	attack.enemyDefense = strongest
	return attack.attackBudget(c, target, 0, nil)
}

// Open with a readable threat. Add the later spells over several rounds so
// the player can respond without four separate defense prompts on turn four.
func (p *Policy) riverSkillLimit(s state) int {
	turn := s.Adventure.EnemyTurn
	if s.Adventure.Hard {
		turn += 2
	}
	switch p.encounter {
	case "altar":
		if s.Adventure.EnemyTurn >= 6 {
			return 5
		}
		if s.Adventure.EnemyTurn < 4 {
			return 3
		}
	case "shoal":
		if turn < 6 {
			return 2
		}
		if turn < 10 {
			return 3
		}
		return 4
	case "bones":
		if turn < 8 {
			return 2
		}
		if !s.Adventure.Hard {
			return 3
		}
	case "echo", "bridge", "pillars":
		if turn < 5 {
			return 2
		}
		if turn < 8 {
			return 3
		}
		if turn < 10 {
			return 4
		}
	}
	if turn < 5 {
		return 3
	}
	if turn < 7 {
		return 4
	}
	return 5
}

func (p *Policy) riverPlacement(s state, c *card) (game.Position, bool) {
	// The archer shoots from the back. The ghost's printed load is zero
	// but it gains water on entering stealth. Neither makes a good wall.
	rows := []int{2, 1, 0}
	cols := []int{0, 2, 1}
	rear := c.Number == "1221103" || c.Number == "1221109"
	front := c.Attack > 0 || sum(c.Gain) == 0 || c.Number == "1621011" || c.Number == "1621112"
	switch p.encounter {
	case "bones", "gate":
		front = front || c.Number == "1621001" || c.Number == "1621002" || c.Number == "1621113"
	case "shoal", "frost":
		if c.Category == model.ElementWater && !rear {
			cols = []int{1, 0, 2} // leave side spaces beside the water cat
		}
	}
	if front && !rear {
		rows, cols = []int{0, 1, 2}, []int{1, 0, 2}
		if p.encounter == "bones" && s.Adventure.EnemyTurn == 1 {
			cols = []int{0, 2} // leave the centre for the returning knight
		}
		if c.Number == "1021004" || c.Number == "1221004" || c.Number == "1621008" || c.Attack > 0 {
			rows = []int{0} // hold until the blocker or melee unit can do its job
		}
	}
	for _, row := range rows {
		for _, col := range cols {
			if s.You.Units[col][row] == nil {
				return game.Position{Col: col, Row: row}, true
			}
		}
	}
	return game.Position{}, false
}

func (p *Policy) riverTarget(s state, c *card, damage int) int {
	if damage <= 0 {
		return 0
	}
	if c.Type == "人物" {
		if damage >= c.Life {
			return 1000
		}
		v := 33 + 20*damage
		if s.Adventure.Hard || p.encounter == "altar" || p.encounter == "pillars" {
			v += 28
		}
		return v
	}
	if c.Number == "1511003" && c.Statuses[game.StatusPetrify] == 0 {
		return 105
	}
	if c.Number == "1521001" && s.Adventure.Hard && damage >= c.Life && c.Statuses[game.StatusPetrify] == 0 {
		return 110 // remove repeat healing before committing more damage
	}
	v := 5*damage + 6*sum(c.Gain) + 10*max(0, c.Attack)
	if damage >= c.Life {
		v += 22
	}
	if c.Aura || c.HasPrayer {
		v += 16
	}
	return v
}

func (p *Policy) riverDefend(s state, opts map[string]game.DecisionCard) Decision {
	decline := Decision{action("no_defend", nil), "保留负载反击"}
	if s.Spell == nil || s.You.Hero == nil {
		return decline
	}
	risk, lethal := incomingSpellThreat(s, opts)
	if hit := opts[s.You.Hero.ID].Incoming; hit != nil && hit.Damage+hit.EffectDamage+hit.Burn > 0 {
		risk += 14
		if s.You.Hero.Life <= 2 {
			risk += 22
		}
	}
	if !lethal {
		hero := opts[s.You.Hero.ID].Incoming
		// A cheap hit on an expendable body is often bait. Keep the
		// hero's load and offensive spells for the next counterattack.
		if hero == nil && risk < 35 {
			return decline
		}
		if hero != nil && s.You.Hero.Life > 3 && hero.Damage+hero.EffectDamage+hero.Burn <= 1 && risk < 35 {
			risk = min(risk, 12)
		}
		switch p.encounter {
		case "shoal":
			risk /= 2
		case "bones", "bridge":
			// The knight and other expendable allies feed Fury. Spending a
			// defensive spell on them also delays a counterattack.
			if !s.Adventure.Hard && (opts[s.You.Hero.ID].Incoming == nil || p.encounter == "bridge" && s.Adventure.EnemyTurn < 6) {
				return decline
			}
			risk /= 2
		case "echo", "pillars":
			if !s.Adventure.Hard {
				risk /= 2
			}
		case "altar":
			if s.Adventure.EnemyTurn >= 5 {
				risk = min(risk, 15)
			}
		}
		if s.Adventure.Hard {
			risk += 6
		}
	}
	return p.singleMainDefense(s, opts, risk, decline)
}

func (p *Policy) riverChoice(s state, c *card, fallback int) int {
	switch s.Pending.Type {
	case "cursed_golem_weaken", "weakening_curse", "dead_soul_bite_weaken":
		if known := s.Opponent.find(c.ID); known != nil {
			c = known
		}
		return 4*max(c.AttackPower, c.Power) - 25*c.Statuses[game.StatusWeaken]
	case "blood_demon_blast":
		if known := s.You.find(c.ID); known != nil {
			c = known
		}
		score := 30*c.Life - 10*sum(c.Gain) - 12*max(c.Attack, 0)
		if c.Number == "1621011" || c.Number == "1621112" {
			score += 25
		}
		return score
	case "blood_demon_blast_target", "whisper_elf_hunter_damage":
		if known := s.Opponent.find(c.ID); known != nil {
			return p.riverTarget(s, known, 1)
		}
	case "frost_puppet_freeze":
		if known := s.Opponent.find(c.ID); known != nil {
			return 15*sum(known.Gain) + 10*max(known.Attack, 0) - 50*known.Statuses[game.StatusFreeze]
		}
	case "dragon_prince_search":
		if p.riverSignature(c) {
			return 1000
		}
	}
	return fallback
}
