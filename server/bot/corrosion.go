package bot

import (
	"sort"
	"strings"

	"eraofarcane/game"
)

const (
	corGardener  = "1421010"
	corMerchant  = "1421014"
	corGuard     = "1421102"
	corParasite  = "1421103"
	corBear      = "1421104"
	corRoot      = "1421105"
	corLizard    = "1421106"
	corTreant    = "1421107"
	corDeer      = "1421108"
	corEvergreen = "2411101"
	corTouch     = "2421007"
	corWhip      = "2421102"
	corPact      = "2421104"
	corCommunion = "2421105"
	corShield    = "2421107"
	corFruit     = "2421108"
	corPickaxe   = "2421109"
	corHeart     = "2411102"
	corGem       = "2421112"
	corWalker    = "1421115"
	corSapling   = "1421003"
	corReset     = "3421004"
	corGrowth    = "3421011"
	corShaker    = "3421012"
	corInsight   = "3421101"
	corRock      = "3421103"
	corEcho      = "3421104"
	corAge       = "3421105"
	corDecay     = "3421106"
	corSand      = "3411102"
	corStrike    = "3421003"
)

func corrosionKeepsHand(s state) bool {
	early, anchor := 0, false
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		switch c.Number {
		case corRoot, corLizard, corGardener, corSapling, corTouch:
			early++
		case corTreant, corParasite:
			early++
			anchor = true
		case corCommunion, corFruit:
			anchor = true
		}
	}
	return early >= 2 || early >= 1 && anchor
}

func (p *Policy) corrosionDefend(s state, opts map[string]game.DecisionCard) Decision {
	decline := Decision{action("no_defend", nil), "保留护盾和重置后的伙伴负载"}
	risk, _ := incomingSpellThreat(s, opts)
	// Prevent an on-hit refund that could pay for the rest of the volley.
	if s.Spell != nil && s.Spell.Skill != nil && s.Spell.Skill.Number == "3121109" {
		risk = max(risk, 65)
	}
	for _, c := range s.You.units() {
		if hit := opts[c.ID].Incoming; hit != nil {
			if c.Type == "人物" {
				risk += 15*hit.Damage + 22*min(2, hit.Burn)
			}
			if sum(c.Gain) >= 3 && (hit.LoadLoss > 0 || hit.Destroyed || hit.Damage >= c.Life) {
				risk += 45
			}
		}
	}
	if s.Spell == nil || risk < 30 {
		return decline
	}
	return p.singleMainDefense(s, opts, risk, decline)
}

type corrosionPosition struct {
	dawnPosition
	sources                                  []income
	economy                                  development
	underFire, emergency, preparing, stalled bool
	nextPower                                int
	own                                      *Plan
	earth, dark, partners, beasts, strongest int
}

func newCorrosionPosition(s state, opts map[string]game.DecisionCard) corrosionPosition {
	d := corrosionPosition{dawnPosition: newDawnPosition(s, opts), sources: incomes(s, opts, nil)}
	hero := s.You.Hero
	if hero != nil && hero.Position != nil {
		_, spell, direct := dreamPublicPressure(s)
		if hero.Position.Row != s.You.front() || hero.Stealth {
			direct = 0
		}
		// A skill learned sideways can threaten our board after the next
		// reset. Counter it with a defense now, without going on offense.
		for _, enemy := range s.Opponent.spells() {
			if enemy != nil && !enemy.Sorcery && enemy.Attack > 0 && enemy.Statuses[game.StatusPetrify] == 0 && enemy.Statuses[game.StatusFreeze] == 0 {
				d.nextPower = max(d.nextPower, enemy.AttackPower)
			}
		}
		d.underFire = spell >= 2 || direct > 0 || (corrosionSpells(s.Opponent) >= 3 || d.nextPower >= 5) && s.You.Shield < 3
		d.emergency = d.underFire && (spell+direct >= hero.Life || hero.Life <= 2)
	}
	for _, c := range s.You.field() {
		if c == nil {
			continue
		}
		d.earth += c.Gain["地"]
		d.dark += c.Gain["暗"]
		if c.Type != "伙伴" {
			continue
		}
		d.partners++
		d.strongest = max(d.strongest, sum(c.Gain))
		if strings.Contains(c.Tag, "野兽") || strings.Contains(c.Tag, "植物") || strings.Contains(c.Tag, "精灵") {
			d.beasts++
		}
	}
	return d
}

func (p *Policy) corrosionMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newCorrosionPosition(s, opts)
	d.economy = p.development(s, opts)
	d.own = p.plan
	d.planWave(p)
	var moves dawnMoves
	d.combat(&moves)
	d.developEarth(&moves, p.cycled)
	d.supportEarth(&moves)
	if p.plan != nil {
		for i := range moves {
			moves[i].score += p.planBonus(moves[i].move, s)
		}
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 90 {
		for _, m := range moves {
			if decision, ok := d.playEarth(p, m.intent); ok {
				return decision
			}
		}
	}
	return Decision{action("end_turn", nil), "结束回合，重置负载与防御法术"}
}

func (d corrosionPosition) playEarth(p *Policy, m intent) (Decision, bool) {
	source := d.You.find(text(m.move.Data["instance_id"]))
	// Tap deer before a medium spell, even if the spell is already affordable.
	// Communion must leave both chosen units upright through payment.
	var host, donor *card
	if source != nil && source.Number == corCommunion {
		host, donor = corrosionPair(d.You.units())
		if host == nil {
			return Decision{}, false
		}
	}
	if source != nil && m.move.Action == "cast_spell" && (source.Number == corEcho || source.Number == corInsight) && d.payable(m.cost) {
		for _, in := range d.sources {
			if in.source.Number == corDeer && in.source.Used == 0 && in.source.Statuses[game.StatusFreeze] == 0 && !p.blocked[Fingerprint(in.move)] {
				return Decision{in.move, "灵媒施法前先消耗凯尔特灵鹿，利用诱发重置再次收取负载"}, true
			}
		}
	}
	if pay, ok := payment(d.state, d.You.Elements, m.cost); ok {
		m.move.Data["payment"] = pay
		move := action(m.move.Action, m.move.Data)
		return Decision{move, m.reason}, !p.blocked[Fingerprint(move)]
	}
	available := d.You.Elements
	var best income
	value := -1000
	for _, in := range d.sources {
		c := in.source
		if c == host || c == donor || p.blocked[Fingerprint(in.move)] {
			continue
		}
		available = plus(available, in.gain)
		score := sum(in.gain)
		if m.cost["暗"] > d.You.Elements["暗"] {
			score += 25 * in.gain["暗"]
		}
		if m.cost["地"] > d.You.Elements["地"] {
			score += 3 * in.gain["地"]
		}
		switch c.Number {
		case corSapling, corTouch, corRoot:
			score += 12
		case corLizard:
			score -= 8
		case corDeer:
			score += 15
		}
		if sum(c.Gain) >= 3 && c.Type == "伙伴" {
			score += 12
		}
		if score > value {
			best, value = in, score
		}
	}
	if _, ok := payment(d.state, available, m.cost); ok && best.source != nil {
		return Decision{best.move, m.reason + "，先收取负载"}, true
	}
	return Decision{}, false
}

func (d corrosionPosition) developEarth(moves *dawnMoves, cycled map[string]bool) {
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		o := d.options[c.ID]
		score := d.handScore(c)
		if d.You.Shield == 0 && d.underFire {
			switch c.Number {
			case corEvergreen, corGuard, corBear:
				score = 1055
			case corShield:
				if score > 0 {
					score = 1040
				}
			case corRoot:
				score = max(score, 880)
			case corMerchant, corLizard:
				score += 120
			}
		}
		switch {
		case o.CanSummon && d.space > 0:
			pos := d.earthPosition(c)
			moves.add(dawnSummon(c, pos), c.Cost, score, "部署"+c.Name)
		case c.Equipment && o.CanUseItem:
			replace := ""
			if !c.CanPlace {
				for _, id := range c.ReplacementIDs {
					old := d.You.find(id)
					if old != nil && (old.Number == corGem && old.Statuses["秋枫宝钻标记物"] == 0 || old.Number == corPickaxe && d.earth < 8) {
						replace = id
						break
					}
				}
				if replace == "" {
					continue
				}
			}
			moves.add(action("equip", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.Cost, score, "装备"+c.Name)
		case o.CanUseItem:
			moves.add(action("use_item", map[string]any{"instance_id": c.ID}), c.Cost, score, "使用"+c.Name)
		}
	}
	used := 0
	for _, c := range d.You.Skills {
		if c != nil {
			used++
		}
	}
	for _, c := range d.You.Pool {
		if c == nil || !d.options[c.ID].CanLearn || cycled[c.ID] {
			continue
		}
		score := d.earthLearn(c)
		replace := ""
		if used >= d.You.SkillSlots {
			weakest := score - 65
			for _, id := range d.options[c.ID].LearnReplacementIDs {
				old := d.You.find(id)
				if old == nil || cycled[id] || old.Number == corEcho || old.Number == corSand || old.Number == corDecay || old.Number == corAge {
					continue
				}
				if rank := d.earthLearn(old); rank < weakest {
					weakest, replace = rank, id
				}
			}
			if replace == "" {
				continue
			}
		}
		reason := "学习" + c.Name
		if !d.economy.Committed && !c.Sorcery && d.underFire && corrosionSpells(d.You) == 0 {
			reason += "，保留主防应对场上威胁"
		}
		moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.LearnCost, score, reason)
	}
}

func (d corrosionPosition) earthPosition(c *card) game.Position {
	if pos, ok := d.bigFront(c); ok {
		return pos
	}
	// Keep the concentrated load off the front line. A spent root or a summoned
	// shield bearer takes the exposed square between the opponent and Jade.
	screen := c.Number == corRoot || c.Number == corGuard || c.Number == corBear || c.Number == "1401101" || c.Number == corMerchant || d.underFire && (c.Number == corLizard || c.Number == corGardener)
	best := -1000
	var pos game.Position
	for row := 0; row < 3; row++ {
		for col := 0; col < 3; col++ {
			if d.You.Units[col][row] != nil {
				continue
			}
			score := row * 16
			if screen {
				score = 36 - row*18
			}
			if d.You.Hero != nil && d.You.Hero.Position != nil && col == d.You.Hero.Position.Col {
				score -= 5
				if screen && row < d.You.Hero.Position.Row {
					score += 15
				}
			}
			if score > best {
				best = score
				pos = game.Position{Col: col, Row: row}
			}
		}
	}
	return pos
}

func corrosionSpells(p player) int {
	count := 0
	for _, c := range p.spells() {
		if c != nil && !c.Sorcery {
			count++
		}
	}
	return count
}

func (d corrosionPosition) handScore(c *card) int {
	switch c.Number {
	case corRoot:
		if d.partners < 2 || dawnFind(d.You.spells(), corSand) != nil {
			return 752
		}
		return 380
	case corParasite:
		if d.dark == 0 {
			return 795
		}
		return 510
	case corTreant:
		if dawnFind(d.You.units(), corRoot) != nil || d.dark == 0 {
			return 742
		}
		return 515
	case corSapling, corTouch:
		if !d.preparing {
			return 768
		}
		return 350
	case corLizard:
		if dawnFind(d.You.spells(), corInsight) != nil || d.partners < 2 {
			return 745
		}
		return 310
	case corGardener:
		if d.You.DeckCount > 0 && !d.economy.Committed {
			return 858
		}
		return 320
	case corWalker:
		if !d.economy.Committed {
			return 745
		}
		return 490
	case corGuard:
		if d.You.Shield == 0 {
			return 622
		}
		return 265
	case corBear:
		if d.You.Shield < 2 {
			return 595
		}
		return 412
	case corMerchant:
		if d.beasts >= 2 && d.You.DeckCount > 0 {
			return 897
		}
		if d.beasts > 0 {
			return 616
		}
		if d.partners == 0 && len(d.You.Hand) <= 1 {
			return 120
		}
		return 0
	case corDeer:
		if dawnFind(d.You.spells(), corInsight) != nil || dawnFind(d.You.Hand, corCommunion) != nil {
			return 849
		}
		return 655
	case corEvergreen:
		if d.You.Shield == 0 {
			return 673
		}
		return 495
	case corWhip:
		if d.dark == 0 {
			return 573
		}
		return 358
	case corPact:
		if d.economy.Committed && d.strongest >= 3 && corrosionSpells(d.You) > 0 {
			return 780
		}
	case corCommunion:
		host, donor := corrosionPair(d.You.units())
		if host != nil && (sum(host.Gain)+sum(donor.Gain) >= 3 || donor.Number == corRoot || host.Number == corDeer) {
			return 1800
		}
	case corShield:
		if diff := corrosionSpells(d.Opponent) - corrosionSpells(d.You); diff > 0 && d.You.Shield < 2 {
			return 400 + 105*diff
		}
	case corFruit:
		if d.partners > 0 {
			if d.dark == 0 {
				return 704
			}
			return 485
		}
	case corPickaxe:
		if d.You.DeckCount > 0 && len(d.You.Hand) <= 5 {
			if !d.economy.Committed && d.partners > 0 {
				return 813
			}
			return 410
		}
	case corHeart:
		return 697
	case corGem:
		if d.strongest >= 3 {
			return 794
		}
		if d.strongest >= 2 {
			return 368
		}
	}
	return d.extraHand(c)
}

// The first wave needs several affordable casts. Count only reset effects
// that can actually be used with the current cards and available earth.
func (d corrosionPosition) waveBudget() int {
	budget := d.economy.Liquid
	best, deer := 0, 0
	for _, c := range d.You.units() {
		if !corrosionResettable(c) {
			continue
		}
		best = max(best, sum(c.Gain))
		if c.Number == corDeer && c.Used == 0 && c.Statuses[game.StatusPetrify] == 0 {
			deer += sum(c.Gain)
		}
	}
	for _, c := range d.You.spells() {
		if c == nil || !d.options[c.ID].CanCast {
			continue
		}
		cost := d.options[c.ID].UseCost
		if !d.payable(cost) {
			continue
		}
		switch c.Number {
		case corReset:
			budget += max(0, best-sum(cost))
		case corInsight:
			budget += max(0, deer-sum(cost))
		}
	}
	if gem := dawnFind(d.You.Equipment, corGem); gem != nil && d.options[gem.ID].CanPerTurn && gem.Statuses["秋枫宝钻标记物"] > 0 {
		budget += best
	}
	return max(d.economy.Peak, budget)
}

func (d *corrosionPosition) planWave(p *Policy) {
	e := d.economy
	budget := d.waveBudget()
	// Reaching the target with several reloads is equivalent to having
	// accumulated the same elements outright. Do not count a newly summoned
	// horizontal partner as if it had already produced those elements.
	if !e.Committed && (e.Peak >= 14 || e.Liquid >= 10 && budget >= 15) {
		p.commitOffense()
		d.economy.Committed = true
	}
	// Combat skills normally enter tapped. Learn them for the next wave,
	// while keeping Blood Sand out until we can pay its recurring cost.
	d.preparing = d.economy.Committed || e.Load >= 11 && e.Companions >= 2 || e.Load >= 10 && budget >= 13
	d.stalled = e.IdleRounds >= 2 && e.Load >= 8 || e.IdleRounds >= 3
}

func (d corrosionPosition) wantsAttacks() bool {
	return d.economy.Committed || d.stalled || d.emergency
}

func (d corrosionPosition) earthLearn(c *card) int {
	// These sorceries grow the board, find the next resource cards and
	// exploit a concentrated load. They belong to the opening plan.
	switch c.Number {
	case corGrowth:
		if d.partners == 0 {
			return 0
		}
		if d.strongest < 4 || !d.preparing {
			return 815
		}
		return 175
	case corReset:
		if d.strongest >= 3 {
			return 861
		}
		if d.strongest >= 2 && (d.dark > 0 || dawnFind(d.You.Hand, corCommunion) != nil) {
			return 515
		}
		return 0
	case corInsight:
		if dawnFind(d.You.units(), corDeer) != nil || dawnFind(d.You.units(), corLizard) != nil {
			return 824
		}
		if d.partners >= 2 && d.You.DeckCount > 0 && len(d.You.Hand) > 0 && !d.economy.Committed {
			return 725
		}
		return 0
	}
	if c.Number == corSand {
		if !d.economy.Committed || d.economy.Load < 12 || d.dark == 0 || corrosionSpells(d.You) == 0 {
			return 0
		}
		return 965
	}
	// One defensive slot is enough to protect the opening. Do not spend a
	// resource turn learning a whole rack of cheap attacks.
	if !d.economy.Committed && corrosionSpells(d.You) == 0 && d.partners >= 3 && d.earth >= 10 && c.Number == corShaker && d.nextPower >= 8 {
		return 1090
	}
	if !d.economy.Committed && d.underFire && corrosionSpells(d.You) == 0 {
		switch c.Number {
		case corDecay:
			if d.emergency || d.economy.Load >= 9 {
				return 978
			}
		case corRock:
			if d.emergency || d.nextPower > 4 && (d.earth >= 6 || d.partners > 0) {
				return 965
			}
		case corStrike:
			if d.emergency || corrosionSpells(d.Opponent) >= 3 {
				return 950
			}
			return 745
		}
	}
	if !d.preparing && !d.stalled {
		return 0
	}
	score := 0
	switch c.Number {
	case corAge:
		score = 660
		if h := d.Opponent.Hero; h != nil && sum(h.Gain) >= 2 && h.Position != nil && d.Opponent.front() == h.Position.Row {
			score = 903
		}
	case corEcho:
		score = 821
	case corDecay:
		score = 945
	case corStrike:
		score = 480
	case corShaker:
		score = 710
	case corRock:
		score = 572
	default:
		score = d.extraLearn(c)
	}
	if !d.economy.Committed && !d.stalled {
		score -= 285
	}
	return score
}
