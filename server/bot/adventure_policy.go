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
				// Leave space for a response between curses on the early route.
				if !s.Adventure.Hard && s.Adventure.EnemyTurn%2 == 0 {
					continue
				}
				for _, target := range s.Opponent.spells() {
					if target != nil && !target.Sorcery && target.Statuses[game.StatusWeaken] == 0 {
						add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 510, "分散虚弱，为恐吓增加威力和伤害")
						break
					}
				}
			case "3621010":
				for _, u := range s.You.units() {
					if u.Type == "伙伴" && u.Position != nil && u.Position.Row == s.You.front() && u.Category == model.ElementShadow {
						add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 520, "血魔爆献祭前排，触发遗言和亡灵护壁")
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
			if c.Number == "3621008" && target.Power >= 4 || c.Number == "3621105" {
				score += 15
			}
			// Boost only against visible, payable defense. Always retain the
			// cheaper unboosted line as a fallback when load is tight.
			if target.Power <= attack.enemyDefense && (p.encounter != "shoal" || s.Adventure.EnemyTurn > 2) {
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
	if ownTurn(s) > 1 && learned < min(s.You.SkillSlots, p.riverSkillLimit(s)) {
		for rank, id := range strings.Fields(riverEncounters[p.encounter].skills) {
			c := dawnFind(s.You.Pool, id)
			if c == nil || !opts[c.ID].CanLearn {
				continue
			}
			score := 285 - 18*rank
			if learned == 0 {
				score += 100
			}
			if learned >= 3 {
				score -= 65
			}
			if p.encounter == "gate" && id == "3621010" && s.You.front() != 0 {
				score -= 90
			}
			add(action("learn_skill", map[string]any{"instance_id": c.ID}), c.LearnCost, score, "学习"+c.Name)
		}
	}
	boardSize := len(s.You.units())
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		if !c.Equipment {
			switch p.encounter {
			case "shoal":
				if boardSize >= 4 {
					continue
				}
			case "bones", "bridge":
				if p.encounter == "bridge" && c.Number == "1621112" && !s.Adventure.Hard && s.Adventure.EnemyTurn <= 4 {
					continue
				}
				if boardSize >= 5 && !s.Adventure.Hard {
					continue
				}
			}
		}
		score := 150 + 16*sum(c.Gain) - 5*sum(c.Cost)
		if p.riverSignature(c) {
			score += 70
		}
		if c.Number == "1621005" && len(s.Opponent.spells()) != 0 {
			score += 32
		}
		if c.Number == "1021006" && len(s.You.Hand) <= 2 {
			score += 35
		}
		if c.Number == "1021014" && ownTurn(s) > 1 && learned < 2 && !s.Adventure.BladeTurn {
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
	case "shoal":
		if turn < 6 {
			return 2
		}
		if turn < 10 {
			return 3
		}
		return 4
	case "bones", "echo", "bridge":
		if p.encounter == "bridge" && turn < 7 {
			return 2
		}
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
	// Send sacrificial bodies and the knight that can resurrect to the
	// front. Keep resource units behind them; the archer can fire from there.
	front := c.Number == "1621011" || c.Number == "1021004" && p.encounter != "shoal" || c.Number == "1621112"
	if p.encounter == "gate" && c.Category == model.ElementShadow && (c.Number != "1621006" || s.You.front() != 0) {
		front = true
	}
	if front {
		for _, col := range []int{1, 0, 2} {
			if s.You.Units[col][0] == nil {
				return game.Position{Col: col, Row: 0}, true
			}
		}
	}
	if c.Number == "1221103" {
		for _, col := range []int{0, 2, 1} {
			if s.You.Units[col][2] == nil {
				return game.Position{Col: col, Row: 2}, true
			}
		}
	}
	return placement(s, c, nil)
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
		case "frost", "gate", "altar":
			risk += 7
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
