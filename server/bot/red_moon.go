package bot

import (
	"eraofarcane/game"
	"slices"
	"sort"
)

const (
	moonJunior   = "1021014"
	moonObserver = "1611001"
	moonWitch    = "1611101"
	moonBody     = "1601101"
	moonThorn    = "1611102"
	moonRobert   = "1611103"
	moonPigeon   = "1621001"
	moonHusk     = "1621002"
	moonFear     = "1621003"
	moonSlave    = "1621008"
	moonSummoner = "1621009"
	moonKnight   = "1621011"
	moonPriest   = "1621012"
	moonPain     = "1621101"
	moonChild    = "1621108"
	moonWing     = "1621109"
	moonBeast    = "1621110"
	moonProphet  = "1621111"
	moonElf      = "1621113"
	moonContract = "2611002"
	moonCloak    = "2621012"
	moonWand     = "2621101"
	moonPendant  = "2621105"
	moonEngrave  = "3021004"
	moonRite     = "3611101"
	moonSuck     = "3621002"
	moonReap     = "3621003"
	moonPunish   = "3621007"
	moonWall     = "3621013"
	moonPledge   = "3621101"
	moonSeal     = "3621104"
	moonDevour   = "3621106"
	moonWill     = "3621107"
	moonFeast    = "3601101"
)

func redMoonKeepsHand(s state) bool {
	cheap, support := 0, 0
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		switch c.Number {
		case moonPain, moonKnight:
			return true
		case moonHusk, moonElf, moonThorn, moonPigeon, moonProphet, moonJunior, moonCloak, moonPendant:
			cheap++
		case moonRobert, moonPriest, moonWing, moonWand, moonChild:
			support++
		case moonSlave:
			if dawnFind(s.You.Hand, moonFear) != nil || dawnFind(s.You.Hand, moonChild) != nil {
				return true
			}
		}
	}
	seat := s.You.ID
	if s.Mode == game.ModeTeams {
		seat /= 2
	}
	return cheap > 0 && cheap+support >= 2 || seat != s.First && support >= 2
}

type moonPosition struct {
	dawnPosition
	economy                          development
	growing, preparing, canSearch    bool
	load, attackSpells, ready, slots int
	active, haste, exposed           bool
}

func newMoonPosition(s state, opts map[string]game.DecisionCard) moonPosition {
	d := moonPosition{dawnPosition: newDawnPosition(s, opts), slots: s.You.SkillSlots}
	if s.You.Hero != nil && s.You.front() != 0 {
		power, spell, direct := dreamPublicPressure(s)
		// A wounded count needs a blocker sooner. Public spell pressure
		// excludes extra damage from hidden scrolls and future triggers.
		margin := s.You.Hero.Life - s.You.Hero.Statuses[game.StatusBurn]
		d.exposed = spell+direct >= max(1, min(3, margin-2)) ||
			power >= 5 && spell+direct >= 2
	}
	for _, c := range s.You.field() {
		if c != nil && !(c.Horizontal && c.Statuses[game.StatusFreeze] > 0) && (c.Position == nil || c.Life > c.Statuses[game.StatusBurn]) {
			d.load += c.Gain["暗"] + c.Gain["无"]
		}
	}
	for _, c := range s.You.Skills {
		if c != nil {
			d.slots--
		}
	}
	for _, c := range s.You.spells() {
		if c == nil {
			continue
		}
		if c.Number == moonRite {
			d.active = c.Statuses[game.StatusAbilityDuration] > 0 && c.Statuses[game.StatusPetrify] == 0
		}
		if c.Sorcery || c.DefenseOnly || c.Number == moonFeast || c.Number == moonRite {
			continue
		}
		d.attackSpells++
		if o := opts[c.ID]; o.CanCast && len(o.Targets) > 0 && d.payable(o.UseCost) {
			d.ready++
		}
	}
	for _, mod := range s.You.Modifiers {
		if mod.Type == game.TempModNextLearnedSkillHaste && mod.RemainingUses != 0 {
			d.haste = true
		}
	}
	return d
}

// Build a board that can pay for several attacks after an enemy turn.
// Once the engine has come online, a single removal must not restart setup.
func (p *Policy) assessMoonBoard(d *moonPosition) {
	e := p.development(d.state, d.options)
	d.economy = e
	anchors := 0
	for _, u := range d.You.units() {
		if u.Type != "伙伴" {
			continue
		}
		if sum(u.Gain) >= 2 || u.Number == moonRobert && u.Statuses["robert_black_pine_markers"] >= 2 {
			anchors++
		}
		if u.Number == moonSummoner && u.Used == 0 {
			d.canSearch = true
		}
	}
	ready := e.Companions >= 3 && anchors >= 2 && e.Load >= 14 ||
		e.Companions >= 4 && anchors >= 2 && e.Load >= 11 ||
		e.Companions >= 5 && e.Load >= 10 || e.Companions >= 6
	if ready && !e.Committed {
		p.commitOffense()
		d.economy.Committed = true
	}
	// Falling behind or exhausting the deck warrants a counterattack, but
	// doesn't permanently commit the deck just because a round elapsed.
	recover := d.Number >= 5 && e.IdleRounds >= 2 || d.Number >= 7 && e.IdleRounds > 0 || d.Number >= 4 && d.You.DeckCount == 0
	d.growing = !d.economy.Committed && !recover && !d.active
	d.preparing = !d.growing || e.Companions >= 3 && e.Load >= 8 || e.Companions >= 2 && e.Peak >= 9
}

func (p *Policy) redMoonMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newMoonPosition(s, opts)
	p.assessMoonBoard(&d)
	var moves dawnMoves
	d.moonCombat(&moves)
	d.moonDevelop(&moves, p.cycled)
	// The upstream Moon list uses another hero. When this one is
	// exposed, preserve the screening and survival priorities.
	if !d.exposed {
		for i := range moves {
			p.applyCoachPriority(s, &moves[i].intent)
		}
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 90 {
		for _, m := range moves {
			if next, ok := p.fund(s, opts, m.move, m.cost); ok {
				return Decision{next, m.reason}
			}
		}
	}
	return Decision{action("end_turn", nil), "红月暗结束回合，保留防御和下轮爆发所需的负载"}
}

func (d moonPosition) hasUnit(n string) bool { return dawnFind(d.You.units(), n) != nil }

func (d moonPosition) moonDevelop(moves *dawnMoves, cycled map[string]bool) {
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		opt := d.options[c.ID]
		switch {
		case opt.CanSummon:
			material, ok := d.meal(c)
			if !ok {
				continue
			}
			pos, ok := d.place(c, material)
			if !ok {
				continue
			}
			score := d.partnerScore(c)
			if d.exposed && pos.Row == 0 {
				score = max(score, 915+min(c.Life, 3)*8-sum(c.Cost))
			}
			if len(material) > 0 {
				d.tapBeforeLoss(moves, material, score)
				d.bankRevival(moves, material, c.Cost, score)
			}
			moves.add(action("summon", map[string]any{"instance_id": c.ID, "col": pos.Col, "row": pos.Row, "devour_ids": material}), c.Cost, score, "红月暗部署"+c.Name)
		case c.Equipment && c.CanPlace && opt.CanUseItem:
			score := 375
			switch c.Number {
			case moonCloak:
				if d.exposed {
					score = 952
				} else if d.You.Hero.Life <= 3 || len(d.Opponent.spells()) >= 2 {
					score = 775
				} else {
					score = 635
				}
			case moonWand:
				if dawnFind(d.You.spells(), moonFeast) != nil || dawnFind(d.You.spells(), moonPledge) != nil {
					score = 725
					if d.Number <= 3 && !d.active && dawnFind(d.You.Equipment, moonWand) == nil {
						for _, spell := range d.You.spells() {
							if spell != nil && (spell.Number == moonFeast || spell.Number == moonPledge) && d.options[spell.ID].CanCast && len(d.options[spell.ID].FriendlyTargets) > 0 {
								score = 959
							}
						}
					}
				}
			case moonPendant:
				score = 545
			}
			moves.add(action("equip", map[string]any{"instance_id": c.ID}), c.Cost, score, "装备"+c.Name+"支撑暗影法术")
		case c.Number == moonContract && opt.CanUseItem:
			for _, u := range d.You.units() {
				if d.exchange(u, d.You.Elements, c.Cost) > 0 {
					d.tapBeforeLoss(moves, []string{u.ID}, 720)
					d.bankRevival(moves, []string{u.ID}, c.Cost, 720)
					moves.add(action("use_item", map[string]any{"instance_id": c.ID}), c.Cost, 720, "以低代价遗言伙伴交换对方关键伙伴")
					break
				}
			}
		}
	}
	for _, c := range d.You.Pool {
		if c == nil || !d.options[c.ID].CanLearn || cycled[c.ID] {
			continue
		}
		score := d.skillScore(c)
		if score <= 0 {
			continue
		}
		replace := ""
		if d.slots <= 0 {
			// A new skill replaces a temporary defensive bridge only once
			// the engine is established. Don't cycle learned cards for nothing.
			for _, id := range d.options[c.ID].LearnReplacementIDs {
				old := d.You.find(id)
				if old == nil || cycled[id] {
					continue
				}
				upgrade := c.Number == moonWill || c.Number == moonPunish || c.Number == moonRite
				if old.Number == moonEngrave || upgrade && (old.Number == moonWall || old.Number == moonSeal || old.Number == moonDevour || old.Number == moonReap && d.frontCount() < 2) {
					replace = id
					break
				}
			}
			if replace == "" {
				continue
			}
		}
		moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.LearnCost, score, "红月暗学习"+c.Name)
	}
	for _, c := range d.You.units() {
		switch c.Number {
		case moonRobert:
			if d.options[c.ID].CanPerTurn {
				moves.add(dawnAbility(c, "per_turn"), nil, 1100, "罗伯特把自伤和死亡标记转化为持续负载")
			}
		case moonPriest:
			if !d.options[c.ID].CanUltimate || d.You.DeckCount == 0 || len(d.You.Hand) > 3 {
				continue
			}
			if u := d.offering(); u != nil {
				score := 1010
				if d.exposed && u.Number != moonKnight || d.You.front() == 0 && d.economy.Companions == 1 {
					score = 619
				}
				d.tapBeforeLoss(moves, []string{u.ID}, score)
				d.bankRevival(moves, []string{u.ID}, nil, score)
				moves.add(dawnAbility(c, "ultimate"), nil, score, "灵魂祭司献祭伙伴，借遗言与抽牌补充场面")
			}
		}
	}
	if feast := dawnFind(d.You.Skills, moonFeast); feast != nil && d.slots <= 1 && d.options[feast.ID].CanPerTurn {
		moves.add(dawnAbility(feast, "per_turn"), map[string]int{"暗": 1}, 640, "将鲜血盛宴绑定人物，腾出红月爆发的技能位")
	}
}

func (d moonPosition) skillScore(c *card) int {
	e := d.economy
	switch c.Number {
	case moonFeast:
		if d.haste || d.hasUnit(moonPain) || d.hasUnit(moonKnight) || d.hasUnit(moonHusk) || d.hasUnit(moonThorn) {
			return 940
		}
		if e.Companions > 0 {
			return 861
		}
		return 451
	case moonSuck:
		if d.You.Hero.Life <= 4 || d.exposed {
			return 957
		}
		if d.hasUnit(moonPain) || d.hasUnit(moonRobert) || e.Companions >= 2 {
			return 893
		}
		return 594
	case moonPledge:
		if d.haste || d.hasUnit(moonPain) && dawnFind(d.You.spells(), moonFeast) == nil {
			return 881
		}
		if e.Companions >= 2 && e.Load >= 6 {
			return 828
		}
		return 443
	case moonRite:
		if d.haste && d.ready == 0 {
			return 0
		}
		if dawnFind(d.You.Hand, moonWitch) != nil && e.Liquid >= 7 {
			return 1090
		}
		if d.preparing && (d.attackSpells > 0 || ownCount(d.state, moonWing) > 0) && (!d.growing || d.Number >= 3) {
			return 942
		}
		return 0
	case moonWall:
		if d.exposed && d.attackSpells < 2 {
			return 866
		}
		if d.You.Hero.Life <= 3 {
			return 738
		}
		return 0
	}
	// A slot reserved for an expensive finisher cannot feed a spirit,
	// replace a spent companion or pay for a deathrattle this round.
	if d.growing && !d.exposed && (!d.preparing || d.Number < 3) {
		if d.Number <= 2 || e.Companions == 0 {
			return 0
		}
		if c.Number == moonWill && d.attackSpells < 2 {
			return 365
		}
		return 0
	}
	switch c.Number {
	case moonWill:
		if !d.growing {
			return 963
		}
		return 860
	case moonPunish:
		if !d.growing {
			return 819
		}
		return 623
	case moonReap:
		if d.frontCount() >= 2 {
			return 834
		}
		return 337
	case moonDevour:
		for _, u := range d.Opponent.units() {
			if u.Type == "伙伴" && (sum(u.Gain) >= 3 || u.Life >= 4) {
				return 852
			}
		}
		return 391
	case moonSeal:
		if d.frontCount() > 0 && d.attackSpells >= 1 {
			return 449
		}
	}
	return 0
}

func (d moonPosition) frontCount() int {
	n := 0
	for _, c := range d.Opponent.units() {
		if c.Type == "伙伴" && c.Position != nil && c.Position.Row == d.Opponent.front() {
			n++
		}
	}
	return n
}

func (d moonPosition) partnerScore(c *card) int {
	grow := d.growing || d.economy.Companions < 3
	switch c.Number {
	case moonPain:
		if grow {
			return 914
		}
		return 614
	case moonKnight, moonHusk:
		if grow || d.You.front() != 0 {
			return 923
		}
		return 577
	case moonSlave:
		if dawnFind(d.You.Hand, moonFear) != nil || dawnFind(d.You.Hand, moonChild) != nil {
			return 954
		}
		if d.You.front() != 0 {
			return 888
		}
		if grow && dawnFind(d.You.Hand, moonPriest) != nil {
			return 816
		}
		return 210
	case moonChild, moonFear:
		return 1038
	case moonRobert:
		if grow && d.economy.Companions > 0 {
			return 1008
		}
		return 846
	case moonSummoner:
		if d.You.DeckCount > 0 && d.economy.Companions >= 1 && !d.canSearch {
			return 1018
		}
		if grow {
			return 865
		}
		return 507
	case moonPriest:
		if len(d.You.Hand) <= 4 && d.You.DeckCount > 0 && d.offering() != nil {
			return 976
		}
		if grow {
			return 885
		}
		return 514
	case moonObserver:
		if grow && d.You.DeckCount > 0 && len(d.You.Hand) < 4 {
			return 904
		}
		return 562
	case moonWing:
		if grow {
			return 869
		}
		return 690
	case moonWitch:
		if dawnFind(d.You.Skills, moonRite) != nil && d.load >= 8 {
			return 930
		}
		return 410
	case moonBeast:
		if d.active || grow && d.economy.Companions >= 2 {
			return 885
		}
		return 693
	case moonElf, moonPigeon, moonThorn, moonProphet:
		if grow || d.You.front() != 0 {
			return 898
		}
		return 531
	case moonJunior:
		if d.haste {
			return 0
		}
		if d.attackSpells == 0 && d.economy.Liquid >= 3 {
			return 902
		}
		if grow {
			return 748
		}
		return 483
	}
	return 300
}

func (d moonPosition) offering() *card {
	var best *card
	for _, u := range d.You.units() {
		if d.fodder(u) >= 35 && (best == nil || d.fodder(u) > d.fodder(best)) {
			best = u
		}
	}
	return best
}

// Front-line bodies buy time, while repeatable income stays out of range.
func (d moonPosition) place(c *card, material []string) (game.Position, bool) {
	front := d.fodder(c) >= 35 || c.Number == moonFear || c.Number == moonBeast || c.Number == moonChild
	if d.exposed && c.Life >= 2 || d.You.Hero.Life <= 2 && d.You.front() != 0 {
		front = true
	}
	if front {
		for _, col := range []int{1, 0, 2} {
			if old := d.You.Units[col][0]; old == nil || slices.Contains(material, old.ID) {
				return game.Position{Col: col, Row: 0}, true
			}
		}
	}
	return placement(d.state, c, material)
}

// A positive value means the body is expendable. Do not turn an engine or
// a developed load carrier into a devour payment.
func (d moonPosition) fodder(c *card) int {
	if c == nil || c.Type != "伙伴" {
		return -1000
	}
	if sum(c.Gain) > 1 {
		return -80
	}
	switch c.Number {
	case moonKnight:
		if c.Statuses["失去遗言"] == 0 {
			return 96
		}
		return 22
	case moonSlave:
		return 85
	case moonHusk:
		return 78
	case moonElf:
		if len(d.You.units()) >= 3 {
			return 79
		}
		return 40
	case moonPigeon:
		return 81
	case moonThorn:
		return 82
	case moonProphet:
		return 58
	case moonJunior:
		return 29
	}
	return -60
}

func (d moonPosition) meal(c *card) ([]string, bool) {
	if c.Number != moonFear && c.Number != moonChild {
		return nil, true
	}
	// A single deathrattle may both pay the cost and replace itself. For
	// Fear Demon, compare every sufficient subset of up to three bodies.
	var food []*card
	for _, id := range d.options[c.ID].DevourCandidates {
		if u := d.You.find(id); d.fodder(u) > 0 && u.Life > 0 {
			food = append(food, u)
		}
	}
	var best []string
	bestCost := 100
	for mask := 1; mask < 1<<len(food); mask++ {
		price, life := 0, 0
		var ids []string
		for i, u := range food {
			if mask&(1<<i) == 0 {
				continue
			}
			life += u.Life
			price += 100 - d.fodder(u)
			ids = append(ids, u.ID)
		}
		if c.Number == moonChild && len(ids) != 1 || c.Number == moonFear && (life < 3 || len(ids) > 3) {
			continue
		}
		if price < bestCost {
			bestCost, best = price, ids
		}
	}
	return best, len(best) > 0
}

// A thorn can be revived for one shadow after a friendly sacrifice. Its
// death trigger cannot tap a payer, so bank this before the body leaves.
func (d moonPosition) bankRevival(moves *dawnMoves, ids []string, cost map[string]int, score int) {
	for _, id := range ids {
		if c := d.You.find(id); c != nil && c.Number == moonThorn {
			total := plus(cost, map[string]int{"暗": 1})
			if _, ok := payment(d.state, d.You.Elements, total); ok || !d.payable(total) {
				return
			}
			for _, src := range incomes(d.state, d.options, total) {
				moves.add(src.move, nil, score+1, "预留血荆棘遗言所需的暗元素")
				return
			}
		}
	}
}

func (d moonPosition) tapBeforeLoss(moves *dawnMoves, ids []string, score int) {
	for _, id := range ids {
		if d.options[id].CanConsume && sum(d.You.find(id).Gain) > 0 {
			moves.add(action("consume", map[string]any{"instance_id": id}), nil, score+1, "献祭或吞噬前先取走负载")
		}
	}
}

func (d moonPosition) exchange(u *card, budget, cost map[string]int) int {
	fodder := d.fodder(u)
	if fodder < 30 {
		return 0
	}
	best := 0
	for _, t := range d.Opponent.units() {
		if t.Type != "伙伴" || t.Stealth || t.Position == nil || t.Position.Row != d.Opponent.front() && !t.Taunt {
			continue
		}
		extra := 2 * absDiff(u.Life, t.Life)
		if _, ok := payment(d.state, budget, plus(cost, map[string]int{"暗": extra})); ok {
			best = max(best, fodder+sum(t.Gain)*15+t.Life*4-35-extra*14)
		}
	}
	return best
}
