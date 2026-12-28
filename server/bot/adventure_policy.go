package bot

import (
	"maps"
	"sort"
	"strings"

	"eraofarcane/game"
	"eraofarcane/model"
)

// The first three pairs define an encounter's opening. The bot gets one
// standard mulligan, never a fixed hand or knowledge of future draws.
func (p *Policy) riverSignature(c *card) bool {
	for _, id := range p.opening {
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
	attack := combatPosition{state: s, options: opts, available: plus(s.You.Elements, nil), enemyDefense: publicDefensePower(s)}
	for _, source := range incomes(s, opts, nil) {
		attack.available = plus(attack.available, source.gain)
	}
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
			case "3021012":
				for _, base := range s.You.Skills {
					if base != nil && !base.Sorcery && !base.DefenseOnly {
						add(castAction(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 515, "心炼")
						break
					}
				}
			case "3121008":
				if adventureFollowUp(attack, o.UseCost, "") {
					add(castAction(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 605, "火焰结界")
				}
			case "3621009":
				// Spend the two shadow on Terror itself if this is our last
				// attack. Only two distinct cursed spells can increase it.
				if canCurseForTerror(attack, o.UseCost) {
					add(castAction(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 510, "虚弱诅咒")
				}
			case "3621010":
				if hasOffering(s) {
					add(castAction(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 520, "血魔爆")
				}
			}
			continue
		}
		// A scripted blade replaces combat spell attacks for the whole turn.
		if s.Adventure.BladeTurn {
			continue
		}
		// Blood Soul Slash costs life before the hit and heal are resolved.
		if c.Number == "3621103" && s.You.Hero != nil && s.You.Hero.Life <= 1 {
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
				if p.encounter == "frost" || p.encounter == "c_canal" || p.encounter == "m_pool" {
					control *= 2
				}
				score += control
				if c.Number == "3421110" && unit.Statuses[game.StatusPetrify] > 0 ||
					c.Number == "3121002" && unit.Statuses[game.StatusBurn] > 0 {
					score += 30
				}
			}
			if c.Number == "3621008" && target.Power >= 4 || c.Number == "3621105" || c.Number == "3221005" {
				score += 20
			}
			switch p.encounter {
			case "m_mirror":
				if c.Number == "3521008" && len(target.Impacts) > 1 {
					score += 90
				}
			case "m_feast":
				if c.Number == "3621002" && s.You.Hero != nil && s.You.Hero.Life <= 3 {
					score += 85
				}
			case "c_stairs":
				if c.Number == "3121109" && target.Power > attack.enemyDefense {
					score += 75 // refund enough fire to follow up
				}
			case "m_grave":
				if c.Number == "3621109" && len(target.Impacts) >= 2 {
					score += 50
				}
			}
			// Boost only against visible, payable defense. Always retain the
			// cheaper unboosted line as a fallback when load is tight.
			if target.Power <= attack.enemyDefense {
				if cost, ids, ok := riverBoost(attack, c, target); ok {
					add(castAction(c, target, nil, ids), cost, score+44-sum(cost), c.Name+"强化攻击")
				}
				score -= 32
			}
			add(castAction(c, target, nil, nil), target.Cost, score, c.Name+"攻击")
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
		for rank, id := range p.learnOrder {
			c := findCard(s.You.Pool, id)
			if c == nil || !opts[c.ID].CanLearn {
				continue
			}
			score, ok := p.riverLearnScore(attack, c, rank, learned)
			if !ok {
				continue
			}
			add(action("learn_skill", map[string]any{"instance_id": c.ID}), c.LearnCost, score, "学习"+c.Name)
		}
	}
	boardSize := len(s.You.units())
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		score, ok := p.riverDeployScore(attack, c, boardSize, learned)
		if !ok {
			continue
		}
		if c.Equipment && c.CanPlace {
			add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, score, "装备"+c.Name)
		} else if opts[c.ID].CanSummon {
			pos, ok := p.riverPlacement(s, c)
			data := map[string]any{"instance_id": c.ID, "col": pos.Col, "row": pos.Row}
			if c.Number == "1621003" {
				// The victim's spot can be used on a full front row.
				victim := fearDemonOffering(s, opts[c.ID].DevourCandidates)
				if victim == nil {
					continue
				}
				data["devour_ids"] = []string{victim.ID}
				if victim.Position != nil && victim.Position.Row == 0 {
					data["col"], data["row"], ok = victim.Position.Col, 0, true
				}
			}
			if ok {
				add(action("summon", data), c.Cost, score, "部署"+c.Name)
			}
		}
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 80 {
		for _, m := range moves {
			if m.move.Action == "cast_spell" {
				if spell := s.You.find(text(m.move.Data["instance_id"])); spell != nil && spell.Number == "3621010" {
					// A companion tapped for mana cannot pay the sacrifice.
					for _, offering := range s.You.units() {
						if !canOffer(s, offering) {
							continue
						}
						available := maps.Clone(opts)
						delete(available, offering.ID)
						if a, ok := p.fund(s, available, m.move, m.cost); ok {
							return Decision{a, m.reason}
						}
					}
					continue
				}
			}
			if a, ok := p.fund(s, opts, m.move, m.cost); ok {
				return Decision{a, m.reason}
			}
		}
	}
	return Decision{action("end_turn", nil), "结束回合"}
}

func (p *Policy) riverLearnScore(attack combatPosition, c *card, rank, learned int) (int, bool) {
	s, id := attack.state, c.Number
	// A half-load opening sometimes cannot buy the signature spell.
	// Keep a slot free for it and develop an affordable attack first.
	score := 278 - 20*rank
	if learned == 0 {
		if c.DefenseOnly || c.Number == "3021012" || c.Number == "3621009" || c.Number == "3121008" {
			return 0, false
		}
		score += 110
	}
	if s.Adventure.BladeTurn {
		// No second main spell on a blade turn. Prepare a finisher
		// while we still have enough resources to learn one.
		if p.encounter == "altar" && (id == "3621011" || id == "3621005") {
			score += 110
		}
	} else if learned >= 3 {
		score -= 55
	}
	// Secure a signature spell after a cheaper first turn. When the
	// opponent is close to defeat, actual lethal attacks still win.
	switch p.encounter {
	case "c_armory", "m_pines", "m_crypt", "m_feast", "c_throne", "m_grave", "m_cup":
		if rank == 0 && learned > 0 {
			score += 220
		}
		if rank == 1 && learned > 0 {
			switch p.encounter {
			case "c_throne":
				score += 135
			case "m_grave":
				score += 245
			}
		}
	}
	switch p.encounter {
	case "c_bell":
		if id == "3321013" && learned > 0 && s.Opponent.front() == 0 {
			score += 105
		}
	case "m_mirror":
		if id == "3521103" && learned > 0 && s.Opponent.front() == 0 {
			score += 65
		}
	case "altar":
		if id == "3621011" {
			score += 165
		}
		if id == "3021012" && learned > 0 {
			score += 240
		}
	case "c_throne":
		if id == "3121008" && learned > 0 {
			score += 100
		}
	case "m_cup":
		if id == "3621102" && learned > 0 && s.You.Hero != nil && s.You.Hero.Life < s.You.Hero.MaxLife {
			score += 100
		}
	}
	if id == "3621010" && !hasOffering(s) && !cheapOfferingInHand(s) {
		return 0, false
	}
	if id == "3221011" && learned >= 2 {
		score += 165
	}
	if id == "3621003" && p.encounter == "pillars" && s.Opponent.front() == 0 {
		score += 125
	}
	if id == "3621009" && !canCurseForTerror(attack, plus(c.LearnCost, attack.options[c.ID].UseCost)) {
		return 0, false
	}
	return score, true
}

func (p *Policy) riverDeployScore(attack combatPosition, c *card, boardSize, learned int) (int, bool) {
	s := attack.state
	if !c.Equipment {
		switch p.encounter {
		case "shoal":
			if boardSize >= 4 {
				return 0, false
			}
		case "m_rose":
			if boardSize >= 4 && !s.Adventure.Hard {
				return 0, false
			}
		case "bones", "bridge":
			if boardSize >= 5 && !s.Adventure.Hard {
				return 0, false
			}
		}
	}
	score := 150 + 16*sum(c.Gain) - 5*sum(c.Cost)
	if p.riverSignature(c) {
		score += 70
	}
	if c.Number == "1621005" && len(s.Opponent.spells()) != 0 {
		score += 80
	}
	if c.Number == "1021006" && len(s.You.Hand) <= 2 {
		score += 35
	}
	if c.Number == "1021014" && ownTurn(s) > 1 && learned < 2 && !s.Adventure.BladeTurn && sum(attack.available) >= 6 {
		score += 155
	}
	if c.Number == "2221108" {
		if learned == 0 {
			return 0, false
		}
		score += 105
	}
	switch p.encounter {
	case "altar":
		switch c.Number {
		case "1621107", "1621106":
			score += 245
		case "1621007", "1021005":
			if attack.available[model.ElementLight] == 0 {
				score += 165
			}
		case "2021013":
			score += 135
		}
	case "gate", "c_cellar":
		blast := findCard(s.You.Skills, "3621010")
		// Before the first offering arrives, the engine correctly marks the
		// spell uncastable. We can still prepare an otherwise ready spell.
		if !readyCard(blast) || !attack.payable(plus(c.Cost, attack.options[blast.ID].UseCost)) {
			break
		}
		// Set up the necklace before the sacrifice. If an expendable
		// three-life unit is affordable, lead with it over a one-life wall.
		if c.Number == "2621006" && hasOffering(s) {
			score += 400
		}
		if c.Type == "伙伴" && c.Category == model.ElementShadow && c.Gain[model.ElementShadow] < 2 && (!hasOffering(s) || c.Number == "1621008") {
			score += 190 + 60*min(c.MaxLife, 3)
		}
	case "c_stairs", "c_throne":
		if p.encounter == "c_throne" {
			switch c.Number {
			case "1121001", "2121001", "2121014", "1121104":
				// Build independent fire and a front line before spending
				// the whole turn learning a single expensive attack.
				score += 310
			case "1121013", "1121015":
				score += 150
			}
		} else if c.Number == "1121005" && attack.available[model.ElementEarth] == 0 {
			score += 145
		}
		// Deploy the rider before a cast, not after spending the attack
		// budget. Its bonus expires at the end of the opposing turn.
		if c.Number == "1121109" {
			return 560, adventureFollowUp(attack, c.Cost, "")
		}
	case "c_armory":
		if c.Number == "1421102" && s.You.Shield == 0 {
			score += 65
		}
		if c.Number == "1421001" && adventureFollowUp(attack, c.Cost, "3421110") {
			return 525, true
		}
	case "c_bell":
		if (c.Number == "1321107" || c.Number == "1321114") && adventureFollowUp(attack, c.Cost, "3321109") {
			return 535, true
		}
	case "m_cup":
		if c.Number == "1621005" && canCurseForTerror(attack, c.Cost) && adventureFollowUp(attack, c.Cost, "3621105") {
			return 530, true
		}
	case "m_pines":
		if c.Attack > 0 {
			score += 130
			if boardSize == 1 && !c.Equipment {
				score += 160
			}
		}
	case "m_rose", "m_crypt":
		if boardSize <= 2 && p.riverSignature(c) {
			score += 95
		}
	case "m_mirror":
		if c.Number == "2521105" || c.Number == "1521101" {
			score += 95
		}
	case "m_pool":
		if c.Number == "1221008" && len(s.Opponent.units()) >= 3 {
			score += 130
		}
	case "frost":
		if c.Number == "1221003" {
			score += 180 // the pirate funds both colors of Ghost Blade
		}
	}
	if c.Number == "2021013" && !s.Adventure.BladeTurn {
		score += 140
	}
	if c.Number == "1221004" && len(s.Opponent.units()) > 1 {
		score += 75
	}
	return score, true
}

// A setup action is worthwhile only when there is a legal attack and
// enough unspent load for both cards. No future draw is assumed.
func adventureFollowUp(d combatPosition, cost map[string]int, required string) bool {
	for _, spell := range d.You.spells() {
		if spell == nil || spell.Sorcery || required != "" && spell.Number != required || !d.options[spell.ID].CanCast {
			continue
		}
		for _, target := range d.options[spell.ID].Targets {
			if len(target.Impacts) > 0 && d.payable(plus(cost, target.Cost)) {
				return true
			}
		}
	}
	return false
}

func canCurseForTerror(d combatPosition, cost map[string]int) bool {
	free, weakened := false, 0
	for _, c := range d.Opponent.spells() {
		if c == nil || c.Sorcery {
			continue
		}
		if c.Statuses[game.StatusWeaken] > 0 {
			weakened++
		} else {
			free = true
		}
	}
	if !free || weakened >= 2 {
		return false
	}
	if terror := findCard(d.You.Skills, "3621105"); terror != nil && d.options[terror.ID].CanCast {
		cost = plus(cost, d.options[terror.ID].UseCost)
	}
	return d.payable(cost)
}

func fearDemonOffering(s state, candidates []string) *card {
	for _, id := range candidates {
		c := s.You.find(id)
		if c != nil && c.Type == "伙伴" && c.Life >= 3 && c.Attack <= 0 && sum(c.Gain) == 0 {
			return c
		}
	}
	return nil
}

func canOffer(s state, unit *card) bool {
	return !unit.Horizontal && unit.Type == "伙伴" && unit.Category == model.ElementShadow && unit.Position != nil && unit.Position.Row == s.You.front()
}

func hasOffering(s state) bool {
	for _, unit := range s.You.units() {
		if canOffer(s, unit) {
			return true
		}
	}
	return false
}

func cheapOfferingInHand(s state) bool {
	for _, unit := range s.You.Hand {
		if unit != nil && unit.Type == "伙伴" && unit.Category == model.ElementShadow && sum(unit.Cost) <= 2 {
			return true
		}
	}
	return false
}

// If an outright breakthrough is too expensive, make one worthwhile
// attack that requires several cards to defend, instead of many small ones.
func riverBoost(attack combatPosition, c *card, target game.DecisionTarget) (map[string]int, []string, bool) {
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
	if turn == 1 {
		return 1
	}
	if s.Adventure.Hard {
		turn += 2
	}
	switch p.encounter {
	case "altar", "c_throne", "m_cup":
		return min(5, turn+1)
	case "m_rose":
		if turn < 4 {
			return 1
		}
		if turn < 7 {
			return 2
		}
		return 3
	case "shoal", "c_gate":
		if turn < 6 {
			return 2
		}
		if turn < 10 {
			return 3
		}
		return 4
	case "bones", "echo", "bridge", "c_armory", "c_canal", "m_pool", "m_crypt":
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
	// Rear archers can fire over a blocker. A mist ghost produces two
	// water while hidden even though its printed load is zero.
	if c.Number == "1221103" || c.Number == "1221109" {
		for _, col := range []int{0, 2, 1} {
			if s.You.Units[col][2] == nil {
				return game.Position{Col: col, Row: 2}, true
			}
		}
		for _, col := range []int{0, 2} {
			if s.You.Units[col][1] == nil {
				return game.Position{Col: col, Row: 1}, true
			}
		}
		return game.Position{}, false
	}
	// Save cheap walls and melee attacks for a real front-line vacancy.
	wall := c.Attack > 0 || sum(c.Gain) == 0
	fodder := c.Number == "1621011" || c.Number == "1621112"
	switch p.encounter {
	case "c_gate", "c_throne", "c_kiln", "m_pines":
		fodder = c.Number == "1121014" || c.Number == "1121103"
	case "c_armory":
		fodder = c.Number == "1421102" || c.Number == "1421110"
	case "bridge", "m_mirror":
		fodder = c.Number == "1521113" || c.Number == "1521107"
	case "gate", "bones", "m_crypt", "c_cellar":
		fodder = fodder || c.Number == "1621001" || c.Number == "1621002" || c.Number == "1621113"
	}
	if (p.encounter == "gate" || p.encounter == "c_cellar") && c.Category == model.ElementShadow && !hasOffering(s) && c.Gain[model.ElementShadow] < 2 {
		fodder = true
	}
	if wall || fodder {
		for _, col := range []int{1, 0, 2} {
			if s.You.Units[col][0] == nil {
				return game.Position{Col: col}, true
			}
		}
		if wall {
			return game.Position{}, false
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
		switch p.encounter {
		case "shoal", "bones", "echo", "bridge", "c_gate", "m_rose":
			if !s.Adventure.Hard {
				return v
			}
		}
		v += 50 + 25*(damage-1)
		return v
	}
	if c.Number == "1511003" && c.Statuses[game.StatusPetrify] == 0 {
		return 105
	}
	if c.Number == "1521001" && damage >= c.Life && c.Statuses[game.StatusPetrify] == 0 && (p.encounter == "gate" || p.encounter == "altar" || s.Adventure.Hard) {
		return 100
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
		hit := opts[s.You.Hero.ID].Incoming
		if hit == nil && risk <= 35 {
			return decline
		}
		if hit != nil && hit.Damage <= 1 && s.You.Hero.Life > 3 && risk < 35 {
			risk /= 2
		}
		switch p.encounter {
		case "shoal", "c_gate", "m_pines", "c_bell":
			risk /= 2
		case "c_stairs":
			// The ward already buys time. Save ready spells for the
			// next volley instead of protecting every fire source.
			if hit == nil || s.You.Hero.Life > 3 && risk < 65 {
				return decline
			}
		case "m_rose", "m_crypt", "c_cellar":
			if hit == nil && !s.Adventure.Hard {
				return decline
			}
			if p.encounter != "c_cellar" {
				risk /= 2
			}
		case "m_mirror":
			if hit != nil {
				risk += 30
			}
		case "bones", "bridge":
			// The knight and other expendable allies feed Fury. Spending a
			// defensive spell on them also delays a counterattack.
			if !s.Adventure.Hard && (opts[s.You.Hero.ID].Incoming == nil || p.encounter == "bridge" && s.Adventure.EnemyTurn < 6) {
				return decline
			}
			risk /= 2
		case "echo", "frost", "pillars":
			risk = risk * 2 / 3
		case "c_throne":
			// Avoid exhausting the finisher or the hero to save a pawn.
			if hit == nil || s.You.Hero.Life > 3 && risk < 45 {
				return decline
			}
		case "gate", "altar", "m_cup":
			// Near the end of an encounter, saving the next attack
			// is usually worth more than blocking every glancing blow.
			if s.Adventure.EnemyTurn >= 5 && risk < 70 {
				risk /= 2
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
	case "permanent_skill_buff_target":
		// Keep improving the same piercing spell, even when a front
		// line would protect the hero from a larger non-piercing hit.
		switch c.Number {
		case "3621011":
			return 2000
		case "3621004":
			return 1600
		}
		return c.AttackPower
	case "permanent_skill_buff_mode":
		if c.ID == "attack" && publicDefensePower(s) < 8 {
			return 500
		}
		if c.ID == "power" {
			return 250
		}
	case "growing_treant_mastery_choice":
		if strings.Contains(c.ID, ":load:") {
			return 1000
		}
	case "sand_mage_petrify":
		if unit := s.Opponent.find(c.ID); unit != nil {
			if unit.Statuses[game.StatusPetrify] > 0 {
				return -1
			}
			if unit.Type == "人物" {
				return 300
			}
			if unit.Aura || unit.HasPrayer {
				return 200
			}
			return sum(unit.Gain)
		}
	case "divine_fire_rider_spell_bonus":
		if c.ID == "attack" && publicDefensePower(s) < 4 {
			return 1000
		}
	case "bloodsuck_buff":
		if c.Type == "人物" && s.You.Hero != nil && s.You.Hero.Life <= 3 {
			return 1000
		}
		if known := s.You.find(c.ID); known != nil && known.Type == "伙伴" {
			return 300 + 20*max(0, known.Attack) + 5*sum(known.Gain)
		}
	case "arsonist_burn", "firethorn_death_burn":
		if known := s.Opponent.find(c.ID); known != nil {
			return p.riverTarget(s, known, 1)
		}
		return -1000
	case "ice_spike_fortress":
		if known := s.Opponent.find(c.ID); known != nil {
			if known.Statuses[game.StatusFreeze] > 0 {
				return p.riverTarget(s, known, 1)
			}
			return 15*sum(known.Gain) + 10*max(known.Attack, 0)
		}
	case "western_chart_pierce_target":
		if c.Number == "3221005" {
			return 1000
		}
		if c.Pierce {
			return -1
		}
		return 5 * max(c.Attack, c.PrintedAttack)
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

// Keep the first volume's existing choices. New encounters also opt into
// free triggers, with mixed-side burn candidates checked before selecting.
func (p *Policy) adventureChoiceCount(s state, candidates []map[string]any) int {
	pa := s.Pending
	switch pa.Type {
	case "word_spirit_weaken":
		return 1
	case "arsonist_burn":
		if len(candidates) > 0 && s.Opponent.find(text(candidates[0]["instance_id"])) != nil {
			return 1
		}
	case "moonshadow_reset", "dead_soul_bite_weaken":
		switch p.encounter {
		case "m_grave", "m_mirror", "m_cup", "c_bell":
			if pa.Type == "dead_soul_bite_weaken" {
				return 2 // split three layers across the two best targets
			}
			return 1
		}
	}
	return pa.Min
}
