package bot

import (
	"eraofarcane/game"
	"sort"
)

// McGee can turn a six-cost companion into a four-cost opening. Use the
// effective price, not a second copy of his discount or a scripted turn.
func (p *Policy) bigEarthMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newCorrosionPosition(s, opts)
	d.bigEarth = true
	d.economy = p.development(s, opts)
	// Treat the four storage charges as a funding option. Spending one at
	// the start of every turn would waste it whenever no play needs it.
	for _, c := range d.You.Equipment {
		if c != nil && c.Number == "2421014" && d.options[c.ID].CanPerTurn && !c.Horizontal && c.Statuses["森之贮藏标记物"] > 0 {
			gain := map[string]int{"地": 4}
			d.sources = append(d.sources, income{source: c, gain: gain, move: dawnAbility(c, "per_turn")})
			d.available = plus(d.available, gain)
		}
	}
	d.planWave(p)
	var moves dawnMoves
	d.combat(&moves)
	d.developEarth(&moves, p.cycled)
	d.supportEarth(&moves)
	d.bigEarthGrowth(&moves)
	d.applyBigEarthPlan(moves)
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 90 {
		for _, m := range moves {
			if decision, ok := d.playEarth(p, m.intent); ok {
				return decision
			}
		}
		// bigearth.spare=165 only after the corrosion base would end turn.
		// This stage uses the generic weights and the same legal payment path.
		if spare, ok := d.bigEarthSpare(p); ok {
			return spare
		}
	}
	return Decision{action("end_turn", nil), "准备下一轮负载与防御"}
}

func (d corrosionPosition) bigEarthGrowth(moves *dawnMoves) {
	var tapped *card
	for _, c := range d.You.units() {
		if c.Type != "伙伴" {
			continue
		}
		if c.Horizontal && corrosionResettable(c) && (tapped == nil || sum(c.Gain) > sum(tapped.Gain)) {
			tapped = c
		}
	}
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		score := 0
		switch c.Number {
		case "1421005", "1421013", "1421015":
			if d.space == 0 || !d.options[c.ID].CanSummon {
				continue
			}
			pos := d.earthPosition(c)
			score = 540 + 90*sum(c.Gain) - 22*sum(c.Cost) + 40*max(0, c.Attack) + 6*c.Life + 12*planRating(d.state, c)
			if d.economy.Committed {
				score -= 150
			}
			moves.add(dawnSummon(c, pos), c.Cost, score, "召唤"+c.Name+"，积蓄地脉负载")
			continue
		case "1011003":
			if !d.options[c.ID].CanSummon {
				continue
			}
			pos, load := d.farolankPosition()
			if load >= 3 {
				moves.add(dawnSummon(c, pos), c.Cost, 700+min(270, 40*load), "法罗兰克复制相邻伙伴的负载")
			}
			continue
		case "2421002":
			if tapped != nil && sum(tapped.Gain) >= 3 && (d.needRefresh(tapped, c.Cost) || d.space > 0 && d.companions > 0 && sum(d.available) < 5) {
				score = 838
			}
		case "2421003":
			if d.underFire && d.You.Hero != nil && d.You.Hero.Statuses["sturdy_scroll_shield"] == 0 {
				score = 1090
			}
		case "2421010":
			if d.emergency && !d.economy.Committed && !d.Suppressed {
				score = 980
			}
		case "2421006":
			score = 520 + 90*sum(c.Gain) - 22*sum(c.Cost) + 12*planRating(d.state, c)
		case "2421014":
			score = 895
		}
		d.deployContender(moves, c, score)
	}
}

// ArcaneCoach zz_earth.extraLearn is called by the base policy for both
// learned and unlearned skills. A pool-only bonus would leave a spent
// Earth Resonance worth zero when deciding what to replace.
func (d corrosionPosition) bigEarthLearn(c *card) int {
	if c.Sorcery {
		return 0
	}
	if c.DefenseOnly {
		if d.underFire && corrosionSpells(d.You) < 2 {
			return 600 + 15*c.Power
		}
		return 0
	}
	return max(0, 420+20*c.Power+90*max(0, c.PrintedAttack)-12*sum(c.LearnCost)+12*planRating(d.state, c))
}

// bigearth's extra flag adds cards absent from the corrosion base. Its
// score adjustment is the plan offset alone, without another rating term.
func (d corrosionPosition) applyBigEarthPlan(moves dawnMoves) {
	for i := range moves {
		m := &moves[i]
		c := d.You.find(text(m.move.Data["instance_id"]))
		if c == nil || m.move.Action == "consume" {
			continue
		}
		if c.Position == nil {
			m.score += bigearthPlan.offsets[c.Number][planStage(d.state)]
		}
		if m.move.Action == "summon" && c.Life >= 3 && c.Number != "1011003" {
			for _, col := range []int{1, 0, 2} {
				if d.You.Units[col][0] == nil {
					m.move = dawnSummon(c, game.Position{Col: col, Row: 0})
					break
				}
			}
		}
	}
}

func (d corrosionPosition) bigEarthSpare(p *Policy) (Decision, bool) {
	var moves dawnMoves
	d.contenderAttacks(&moves, &bigearthPlan)
	scores := bigearthPlan.learnScores(d.dawnPosition)
	for _, c := range d.You.Pool {
		if c != nil && c.Sorcery && d.earthLearn(c) <= 0 {
			delete(scores, c.Number)
		}
	}
	count := 0
	for _, c := range d.You.Skills {
		if c != nil {
			count++
		}
	}
	if count < d.You.SkillSlots {
		d.contenderLearn(&moves, p.cycled, scores)
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	for _, m := range moves {
		if m.score < bigearthPlan.spare {
			break
		}
		if decision, ok := d.playEarth(p, m.intent); ok {
			return decision, true
		}
	}
	return Decision{}, false
}

func (d corrosionPosition) farolankPosition() (game.Position, int) {
	var pos game.Position
	best := 0
	for row := 2; row >= 0; row-- {
		for col := 0; col < 3; col++ {
			if d.You.Units[col][row] != nil {
				continue
			}
			load := 0
			for _, u := range d.You.units() {
				if u.Type == "伙伴" && u.Position != nil && abs(u.Position.Col-col)+abs(u.Position.Row-row) == 1 {
					load += sum(u.Gain)
				}
			}
			if load > best {
				best, pos = load, game.Position{Col: col, Row: row}
			}
		}
	}
	return pos, best
}
