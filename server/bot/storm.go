package bot

import (
	"eraofarcane/game"
	"sort"
)

// The discard and cheap-spell 气 deck: many single
// attacks a turn that drain the defender one spell at a time, 速攻 spells that
// take the slot of a spent one and strike at once, and cards that pay when
// they are thrown away. A plan switches it on with "storm".
const (
	stormWind    = "3321007" // 源力之风
	stormBolt    = "3321013" // 霹雳惊雷, 速攻
	stormVortex  = "3321101" // 急速涡旋, 速攻
	stormBreath  = "2321103" // 雷鸣之息
	stormSparrow = "1321102" // 花斑麻雀
	stormHero    = "4311001"
	stormRider   = "1321005" // 驭风师
	stormFalcon  = "3321108" // 唤灵术 苍鹰
	stormFinger  = "1011103" // 断指
	stormBeast   = "1321006" // 雷霆兽
	stormYarrow  = "1311101" // 斯帕罗 银叶
	stormFlower  = "2021101" // 失落的银叶花
)

func (p *Policy) storm() bool { return p.plan != nil && p.plan.Storm }

// stormThrow ranks a hand card for a discard, the best to lose first.
func (p *Policy) stormThrow(c *card, s state) int {
	switch c.Number {
	case stormBreath:
		return 200
	case stormSparrow:
		return 150
	}
	return 6*max(0, sum(c.Cost)-s.load()) - p.genericKeepValue(c, s)
}

func stormHit(u *card) int {
	if u.Type == "人物" {
		if u.Life <= 1 {
			return 1000
		}
		return 14 + 20/u.Life
	}
	left := u.Life
	if u.Statuses["点燃"] > 0 {
		left-- // it burns at the end of the turn
	}
	if left <= 1 {
		return 25 + 17*sum(u.Gain) + 6*u.Attack
	}
	return 4 * sum(u.Gain)
}

func (p *Policy) stormMoves(d dawnPosition, moves *dawnMoves, known int) {
	s := d.state
	var spent, spare []*card
	for _, c := range s.You.Skills {
		switch {
		case c == nil || p.cycled[c.ID]:
		case c.Number == stormWind:
			if c.Horizontal || len(s.You.Hand) >= 4 || s.You.DeckCount <= 5 {
				spare = append(spare, c)
			}
		case c.Horizontal:
			spent = append(spent, c)
		}
	}
	sort.SliceStable(spent, func(i, j int) bool { return sum(spent[i].LearnCost) < sum(spent[j].LearnCost) })
	old := append(spare, spent...)
	if known >= s.You.SkillSlots {
		for _, c := range s.You.Pool {
			if c == nil || !d.options[c.ID].CanLearn || p.cycled[c.ID] {
				continue
			}
			fast := c.Number == stormBolt || c.Number == stormVortex
			if fast && !d.payable(plus(c.LearnCost, d.options[c.ID].UseCost)) {
				continue
			}
			if !fast && (c.Sorcery || c.DefenseOnly || len(spare) == 0 || s.load() < 9) {
				continue
			}
			for _, o := range old {
				if !fast && o.Number != stormWind {
					continue
				}
				for _, id := range d.options[c.ID].LearnReplacementIDs {
					if id == o.ID {
						score := p.gw(27) + 8*c.Power + 20*max(0, c.PrintedAttack) - 7*sum(c.LearnCost) + p.liking(c.Number, s)
						if !fast {
							score -= 60
						}
						moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": id}), c.LearnCost, score, "换上"+c.Name)
					}
				}
			}
		}
	}
	if w := dawnFind(s.You.field(), stormRider); w != nil && d.options[w.ID].CanUltimate {
		if n := p.stormJunk(s); n > 0 {
			moves.add(action("use_ability", map[string]any{"instance_id": w.ID, "ability_type": "ultimate"}), nil, 400+20*n, "弃牌换能量")
		}
	}
	h := s.You.Hero
	if h == nil || h.Number != stormHero || !d.options[h.ID].CanUltimate {
		return
	}
	throw, hit := 0, 0
	for _, c := range s.You.Hand {
		if c != nil && (c.Number == stormBreath || c.Number == stormSparrow) {
			throw++
		}
	}
	for _, u := range s.Opponent.units() {
		hit = max(hit, stormHit(u))
	}
	if score := p.gw(28) + hit + 45*min(2, throw) - 12*max(0, 4-len(s.You.Hand)); hit >= 1000 {
		moves.add(action("use_ability", map[string]any{"instance_id": h.ID, "ability_type": "ultimate"}), nil, 1700, "弃牌打最后一点")
	} else if hit >= 40 || throw > 0 {
		moves.add(action("use_ability", map[string]any{"instance_id": h.ID, "ability_type": "ultimate"}), nil, score, "弃牌换1点伤害")
	}
}

func (p *Policy) stormChoice(s state) (Decision, bool) {
	pa := s.Pending
	if !p.storm() || pa == nil {
		return Decision{}, false
	}
	type option struct {
		id    string
		score int
	}
	var list []option
	for _, c := range pa.Candidates {
		id := text(c["instance_id"])
		if u := s.You.find(id); u != nil && pa.Type != "su_damage_enemy" {
			list = append(list, option{id, p.stormThrow(u, s)})
		} else if u := s.Opponent.find(id); u != nil {
			score := stormHit(u)
			if u.Type == "人物" && p.killTurn == s.Number {
				score = 1000
			}
			list = append(list, option{id, score})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	n := 0
	switch pa.Type {
	case "su_discard_air":
		n = 2
	case "su_damage_enemy", "discard", "discard_hand":
		n = max(1, pa.Min)
	case "discard_any":
		for _, o := range list {
			if o.score >= 150 || o.score > p.gw(29) {
				n++
			}
		}
	default:
		// 斯帕罗 and the like: in a kill turn the damage goes to the hero.
		if p.killTurn != s.Number || pa.Max < 1 || len(list) == 0 || list[0].score < 1000 {
			return Decision{}, false
		}
		n = 1
	}
	if n < pa.Min || n > pa.Max || n > len(list) {
		return Decision{}, false
	}
	ids := []string{}
	for _, o := range list[:n] {
		ids = append(ids, o.id)
	}
	move := action("resolve_action", map[string]any{"selected": ids, "decision_id": pa.ID, "payment": map[string]int{}})
	return Decision{move, "弃牌连招"}, !p.blocked[Fingerprint(move)]
}

// stormPoke scores a lone attack the defender can still stop: the cheap ones
// go first and take a defence with them.
func (p *Policy) stormPoke(t game.DecisionTarget, points int) int {
	return p.gw(25) + min(120, points) - 9*sum(t.Cost) - 5*t.Power
}

// stormJunk counts the hand cards 驭风师 turns into energy.
func (p *Policy) stormJunk(s state) (n int) {
	for _, c := range s.You.Hand {
		if c != nil && (p.stormThrow(c, s) >= 150 || p.stormThrow(c, s) > p.gw(29)) {
			n++
		}
	}
	return
}

// stormOrder puts the cards that make this turn's attacks better before them,
// when the board and the energy of this turn give a reason to.
func (p *Policy) stormOrder(d dawnPosition, moves dawnMoves) {
	s := d.state
	ready, all, top, finish := 0, map[string]int{}, 0, false
	var cheapest map[string]int
	for _, c := range s.You.Skills {
		if c == nil || c.Sorcery || c.Horizontal || !d.options[c.ID].CanCast || len(d.options[c.ID].Targets) == 0 {
			continue
		}
		ready++
		cost := d.options[c.ID].Targets[0].Cost
		all = plus(all, cost)
		if cheapest == nil || sum(cost) < sum(cheapest) {
			cheapest = cost
		}
		for _, t := range d.options[c.ID].Targets {
			for _, hit := range t.Impacts {
				u := s.Opponent.find(hit.InstanceID)
				// One more damage kills a companion worth it, or the hero.
				if u != nil && hit.Damage > 0 && u.Life == hit.Damage+1 && t.Power+1 > d.enemyDefense && (u.Type == "人物" || sum(u.Gain) >= 2) {
					finish = true
				}
			}
		}
	}
	for _, m := range moves {
		if (m.move.Action == "cast_spell" || m.move.Action == "attack") && m.score < 1000 {
			top = max(top, m.score)
		}
	}
	for i := range moves {
		m := &moves[i]
		c := s.You.find(text(m.move.Data["instance_id"]))
		if c == nil || m.score >= 1000 {
			continue
		}
		switch {
		case m.move.Action == "learn_skill" && c.Number == stormFalcon:
			if finish && d.payable(plus(m.cost, cheapest)) || ready >= 2 && d.payable(plus(m.cost, all)) {
				m.score = max(m.score, top+25)
			}
		case m.move.Action == "summon" && (c.Number == stormFinger || c.Number == stormBeast):
			if ready >= 2 && d.payable(plus(m.cost, cheapest)) {
				m.score = max(m.score, top+25)
			}
		case c.Number == stormFlower:
			if y := dawnFind(s.You.Hand, stormYarrow); y != nil && d.payable(plus(m.cost, y.Cost)) {
				m.score = max(m.score, 420)
			}
		case m.move.Action == "summon" && c.Number == stormYarrow:
			if f := dawnFind(s.You.Hand, stormFlower); f != nil && d.payable(plus(m.cost, f.Cost)) {
				m.score = min(m.score, 415) // after the discard
			}
		case m.move.Action == "cast_spell" && c.Number == stormWind && len(s.You.Hand) <= 3:
			w := dawnFind(s.You.field(), stormRider)
			if w != nil && d.options[w.ID].CanUltimate && d.payable(plus(plus(m.cost, all), map[string]int{"气": 2})) {
				m.score = max(m.score, top+20)
			}
		}
	}
}
