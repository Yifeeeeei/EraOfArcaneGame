package bot

import (
	"eraofarcane/game"
	"sort"
)

// McGee can turn a six-cost companion into a four-cost opening. Use the
// effective price, not a second copy of his discount or a scripted turn.
func (p *Policy) bigEarthMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newCorrosionPosition(s, opts)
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
	if d.economy.Peak >= 11 && d.partners >= 2 || ownTurn(s) >= 6 && d.economy.Load >= 9 {
		p.commitOffense()
		d.economy.Committed = true
	}
	d.preparing = d.preparing || d.economy.Committed || d.earth >= 8 && d.strongest >= 3
	d.stalled = d.stalled || d.economy.Committed
	var moves dawnMoves
	d.combat(&moves)
	// The shared earth opening handles the garden, deer and communion.
	// Use one set of priorities for this deck's distinct skill pool.
	opening := d
	opening.You.Pool = nil
	opening.developEarth(&moves, p.cycled)
	d.supportEarth(&moves)
	d.bigEarthGrowth(&moves, p.cycled)
	d.directStrikes(&moves)
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 90 {
		for _, m := range moves {
			if decision, ok := d.playEarth(p, m.intent); ok {
				return decision
			}
		}
	}
	return Decision{action("end_turn", nil), "准备下一轮负载与防御"}
}

func (d corrosionPosition) bigEarthGrowth(moves *dawnMoves, cycled map[string]bool) {
	large := 0
	var tapped *card
	for _, c := range d.You.units() {
		if c.Type != "伙伴" {
			continue
		}
		if c.Life > 3 || sum(c.Gain) > 3 {
			large++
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
		case corDeer, corBear, "1421005", "1421013", "1421015":
			if d.space == 0 || !d.options[c.ID].CanSummon {
				continue
			}
			pos := d.earthPosition(c)
			score = 690 + sum(c.Gain)*42
			if sum(c.Cost) < sum(c.EntryCost) {
				score += 155
			}
			if d.partners < 2 && !d.emergency {
				score += 105
			}
			if c.Number == corDeer {
				score += 55
			}
			if c.Number == corBear && d.You.Shield == 0 && d.underFire {
				score += 130
			}
			if c.Number == "1421013" {
				for col := 0; col < 3; col++ {
					if d.You.Units[col][0] == nil {
						pos = game.Position{Col: col, Row: 0}
						break
					}
				}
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
			score = 720
		case "2421014":
			score = 895
		}
		d.deployContender(moves, c, score)
	}
	priorities := map[string]int{}
	for _, c := range append(d.You.spells(), d.You.Pool...) {
		if c != nil {
			priorities[c.Number] = d.earthLearn(c)
		}
	}
	if d.underFire && corrosionSpells(d.You) == 0 {
		priorities["3421005"] = 904
	}
	if d.preparing || d.stalled {
		priorities[corShaker] = max(954, priorities[corShaker])
		priorities[corEcho] = 821
		if large > 0 {
			priorities["3421013"] = 920 + min(200, 58*large)
		}
	}
	d.contenderLearn(moves, cycled, priorities)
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
