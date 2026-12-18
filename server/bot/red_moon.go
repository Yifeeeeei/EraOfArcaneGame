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

// The first two turns build repeatable shadow income. Blood Feast and
// Pledge pay for that development, then Pledge can deliver its stored attack.
type moonPosition struct {
	dawnPosition
	load, attackSpells, ready, slots int
	active, haste, exposed           bool
}

func newMoonPosition(s state, opts map[string]game.DecisionCard) moonPosition {
	d := moonPosition{dawnPosition: newDawnPosition(s, opts), slots: s.You.SkillSlots}
	if s.EnemyDefensePower != nil {
		d.enemyDefense = *s.EnemyDefensePower
	}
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

func (p *Policy) redMoonMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newMoonPosition(s, opts)
	var moves dawnMoves
	d.moonCombat(&moves)
	d.moonDevelop(&moves, p.cycled)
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
			if d.attackSpells == 0 && d.Number == 1 && c.Number == moonPain && !d.hasUnit(moonPain) && sum(d.available) == 2 && dawnFind(d.You.Hand, moonKnight) != nil {
				// Knight + Feast uses the same two shadow and starts generating
				// shadow in time to deploy Pain Soul on the following turn.
				score = 790
			}
			if len(material) > 0 {
				d.tapBeforeLoss(moves, material, score)
			}
			moves.add(action("summon", map[string]any{"instance_id": c.ID, "col": pos.Col, "row": pos.Row, "devour_ids": material}), c.Cost, score, "红月暗部署"+c.Name)
		case c.Equipment && c.CanPlace:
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
								score = 910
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
				if old.Number == moonEngrave || (old.Number == moonWall || old.Number == moonSeal) && (c.Number == moonWill || c.Number == moonPunish || c.Number == moonRite) {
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
			for _, u := range d.You.units() {
				if d.fodder(u) >= 35 {
					moves.add(dawnAbility(c, "ultimate"), nil, 610, "灵魂祭司献祭遗言伙伴续牌")
					break
				}
			}
		}
	}
	if feast := dawnFind(d.You.Skills, moonFeast); feast != nil && d.slots <= 1 && d.options[feast.ID].CanPerTurn {
		moves.add(dawnAbility(feast, "per_turn"), map[string]int{"暗": 1}, 640, "将鲜血盛宴绑定人物，腾出红月爆发的技能位")
	}
}

func (d moonPosition) skillScore(c *card) int {
	early := d.Number < 3 && d.load < 7
	switch c.Number {
	case moonFeast:
		if d.haste || d.hasUnit(moonPain) || d.hasUnit(moonKnight) || d.hasUnit(moonHusk) {
			return 900
		}
		if d.Number == 1 && sum(d.available) >= 3 {
			return 805
		}
		return 628
	case moonPledge:
		if d.haste || d.attackSpells == 0 {
			return 805
		}
		return 640
	case moonWill:
		if d.Number >= 2 && (d.attackSpells > 0 || d.load >= 5) {
			return 760
		}
		return 520
	case moonPunish:
		if d.Number >= 2 && d.attackSpells < 2 {
			return 730
		}
		return 585
	case moonSuck:
		if d.You.Hero.Life <= 4 || d.exposed {
			return 775
		}
		if d.load >= 6 {
			return 684
		}
		return 425
	case moonRite:
		// Learning can be free for this profile. Avoid using the junior's
		// haste on the rite before any meaningful attack is possible.
		if d.haste && d.ready == 0 {
			return 0
		}
		if d.attackSpells == 0 && !d.hasUnit(moonWing) {
			return 0
		}
		if early && d.attackSpells < 2 && !d.hasUnit(moonWing) && (d.Number == 1 || sum(c.LearnCost) > 0) {
			return 0
		}
		return 720
	case moonReap:
		if d.frontCount() >= 2 {
			return 695
		}
		return 340
	case moonDevour:
		for _, u := range d.Opponent.units() {
			if u.Type == "伙伴" && (sum(u.Gain) >= 3 || u.Life >= 4) {
				return 685
			}
		}
		return 315
	case moonWall:
		if d.exposed && d.attackSpells < 2 {
			return 807
		}
		if d.You.Hero.Life <= 3 && d.attackSpells > 0 {
			return 637
		}
		if d.attackSpells > 1 {
			return 270
		}
	case moonSeal:
		if d.frontCount() > 0 && d.attackSpells >= 1 {
			return 390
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
	opening := d.load < 7
	switch c.Number {
	case moonPain:
		if opening {
			return 850
		}
		return 514
	case moonKnight:
		if opening || d.You.front() != 0 {
			return 835
		}
		return 452
	case moonHusk:
		if opening {
			return 815
		}
		return 440
	case moonSlave:
		if dawnFind(d.You.Hand, moonFear) != nil || dawnFind(d.You.Hand, moonChild) != nil {
			return 875
		}
		if d.You.front() != 0 {
			return 680
		}
		return 210
	case moonChild, moonFear:
		return 920
	case moonRobert:
		if opening {
			return 770
		}
		return 460
	case moonWing:
		if opening {
			return 778
		}
		return 555
	case moonWitch:
		if dawnFind(d.You.Skills, moonRite) != nil && d.load >= 8 {
			return 435
		}
		return 270
	case moonBeast:
		if d.active {
			return 875
		}
		if d.Number > 1 {
			return 620
		}
		return 415
	case moonElf, moonPigeon, moonThorn:
		if opening || d.You.front() != 0 {
			return 687
		}
		return 365
	case moonProphet:
		if opening || d.You.front() != 0 {
			return 693
		}
		return 384
	case moonPriest, moonSummoner, moonObserver:
		if opening || len(d.You.Hand) <= 2 {
			return 704
		}
		return 398
	case moonJunior:
		if d.haste {
			return 0
		}
		if d.attackSpells == 0 && sum(d.available) >= 3 {
			return 824
		}
		if sum(d.available) >= 6 {
			return 625
		}
		return 380
	}
	return 300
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
			return 90
		}
		return 22
	case moonSlave:
		return 83
	case moonHusk:
		return 74
	case moonElf:
		if len(d.You.units()) >= 3 {
			return 71
		}
		return 40
	case moonPigeon:
		return 72
	case moonThorn:
		return 59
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
	candidates := d.options[c.ID].DevourCandidates
	best := 0
	var ids []string
	for _, id := range candidates {
		u := d.You.find(id)
		score := d.fodder(u)
		if score <= 0 {
			continue
		}
		if c.Number == moonChild || u.Life >= 3 {
			if score > best {
				ids, best = []string{id}, score
			}
			continue
		}
		for _, other := range candidates {
			v := d.You.find(other)
			if id == other || d.fodder(v) < 35 || u.Life+v.Life < 3 {
				continue
			}
			if pair := score + d.fodder(v) - 95; pair > best {
				ids, best = []string{id, other}, pair
			}
		}
	}
	return ids, best > 0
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
