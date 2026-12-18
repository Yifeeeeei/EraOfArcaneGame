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
	for _, c := range s.You.units() {
		if hit := opts[c.ID].Incoming; hit != nil {
			if c.Type == "人物" && hit.Damage > 0 {
				risk += 15 * hit.Damage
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
	underFire                                bool
	earth, dark, partners, beasts, strongest int
}

func newCorrosionPosition(s state, opts map[string]game.DecisionCard) corrosionPosition {
	d := corrosionPosition{dawnPosition: newDawnPosition(s, opts), sources: incomes(s, opts, nil)}
	hero := s.You.Hero
	if hero != nil && hero.Position != nil {
		_, spell, direct := dreamPublicPressure(s)
		fast := s.Opponent.Hero != nil && s.Opponent.Hero.Category == "火" && s.You.Shield == 0
		d.underFire = hero.Position.Row == s.You.front() && (fast || spell+direct >= 2)
	}
	if s.EnemyDefensePower != nil {
		d.enemyDefense = *s.EnemyDefensePower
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
	var moves dawnMoves
	d.combat(&moves)
	d.developEarth(&moves, p.cycled)
	d.supportEarth(&moves)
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
		if d.You.Shield == 0 && (d.underFire || d.Opponent.Hero != nil && d.Opponent.Hero.Category == "火") {
			switch c.Number {
			case corEvergreen, corGuard, corBear:
				score = 985
			case corShield:
				if score > 0 {
					score = 975
				}
			case corRoot:
				if d.underFire {
					score = 915
				}
			case corMerchant, corLizard, corGardener:
				if d.underFire {
					score += 315
				}
			}
		}
		switch {
		case o.CanSummon && d.space > 0:
			pos := d.earthPosition(c)
			moves.add(dawnSummon(c, pos), c.Cost, score, "部署"+c.Name)
		case c.Equipment:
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
		moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.LearnCost, score, "学习"+c.Name)
	}
}

func (d corrosionPosition) earthPosition(c *card) game.Position {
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
			return 660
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
		if d.earth < 7 {
			return 615
		}
		return 350
	case corLizard:
		if dawnFind(d.You.spells(), corEcho) != nil || d.partners < 2 {
			return 565
		}
		return 310
	case corGardener:
		if d.partners < 3 {
			return 550
		}
		return 290
	case corWalker:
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
		if d.beasts >= 2 && len(d.You.Hand) <= 4 {
			return 665
		}
		if d.beasts > 0 {
			return 380
		}
		return 124
	case corDeer:
		if dawnFind(d.You.spells(), corEcho) != nil || dawnFind(d.You.Hand, corCommunion) != nil {
			return 682
		}
		return 530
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
		if d.strongest >= 3 && corrosionSpells(d.You) > 0 {
			return 441
		}
	case corCommunion:
		host, donor := corrosionPair(d.You.units())
		if host != nil && (sum(host.Gain)+sum(donor.Gain) >= 3 || donor.Number == corRoot || host.Number == corDeer) {
			return 1015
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
		if d.You.DeckCount > 0 && len(d.You.Hand) <= 3 {
			return 340
		}
	case corHeart:
		return 565
	case corGem:
		if d.strongest >= 3 {
			return 576
		}
		if d.strongest >= 2 {
			return 368
		}
	}
	return 0
}

func (d corrosionPosition) earthLearn(c *card) int {
	switch c.Number {
	case corAge:
		if d.Opponent.Hero != nil && sum(d.Opponent.Hero.Gain) >= 2 && d.Opponent.Hero.Position != nil && d.Opponent.front() == d.Opponent.Hero.Position.Row {
			return 873
		}
		return 531
	case corEcho:
		if d.partners > 0 && (d.earth >= 5 || d.dark == 0) {
			return 705
		}
		return 452
	case corSand:
		if d.partners > 0 {
			return 720
		}
		return 342
	case corDecay:
		if d.earth >= 6 && d.dark >= 2 {
			return 860
		}
		return 679
	case corStrike:
		if d.Number >= 2 && corrosionSpells(d.You) == 0 && d.Opponent.Hero != nil && d.Opponent.Hero.Category == "火" {
			return 836
		}
		if d.underFire && corrosionSpells(d.You) == 0 {
			return 756
		}
		if corrosionSpells(d.You) == 0 {
			return 506
		}
		return 310
	case corGrowth:
		if d.partners > 0 && d.strongest < 4 {
			return 530
		}
		if d.partners > 0 {
			return 242
		}
	case corReset:
		if d.strongest >= 3 {
			return 610
		}
		if d.strongest >= 2 && d.dark > 0 {
			return 337
		}
	case corInsight:
		if dawnFind(d.You.units(), corDeer) != nil || dawnFind(d.You.units(), corLizard) != nil {
			return 468
		}
		if d.partners >= 2 && len(d.You.Hand) > 0 {
			return 255
		}
	case corShaker:
		if d.earth >= 9 {
			return 485
		}
	case corRock:
		if d.underFire && corrosionSpells(d.You) == 0 {
			return 812
		}
		if d.partners > 0 {
			return 386
		}
	}
	return 0
}
