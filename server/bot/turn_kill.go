package bot

import (
	"eraofarcane/game"
	"slices"
	"sort"
)

// turnKill prices the whole turn for any deck: ready spells, scrolls in hand,
// companions that can strike the hero, 速攻 spells learned and cast at once, the
// damage a summon adds to each of them, and points that need no spell, all
// against the defences the opponent has ready. One card at a time none of these
// looks like a kill. 焚风 and 炎者 have rules of their own in fire_kill.go.
type turnHit struct {
	card     *card
	target   game.DecisionTarget
	cost     map[string]int
	damage   int
	power    int
	quick    bool
	attacker bool // a companion, not a spell
}

// blocked is the most damage the ready defences can stop, one attack each.
func blocked(hits []turnHit, guards []int) (n int) {
	left := slices.Clone(guards)
	sort.Ints(left)
	order := slices.Clone(hits)
	sort.SliceStable(order, func(i, j int) bool { return order[i].damage > order[j].damage })
	for _, h := range order {
		for i, g := range left {
			if g >= h.power {
				n += h.damage
				left = slices.Delete(left, i, i+1)
				break
			}
		}
	}
	return
}

func (p *Policy) turnKill(s state, opts map[string]game.DecisionCard, d dawnPosition) (Decision, bool) {
	hero := s.Opponent.Hero
	if p.plan == nil && !p.generic() || p.encounter != "" || s.Mode == game.ModeTeams || s.You.Hero == nil || hero == nil || hero.Position == nil || hero.Stealth || s.Suppressed || hero.Statuses["防止致命"] > 0 || s.Opponent.warded() {
		return Decision{}, false
	}
	var hits []turnHit
	known, sum0 := 0, 0
	for _, c := range s.You.Skills {
		if c != nil {
			known++
		}
	}
	for _, c := range s.You.spells() {
		if c == nil || c.Sorcery || !opts[c.ID].CanCast {
			continue
		}
		best := turnHit{}
		for _, t := range opts[c.ID].Targets {
			if t.InstanceID == hero.ID && t.Damage > best.damage {
				best = turnHit{card: c, target: t, cost: t.Cost, damage: t.Damage, power: t.Power}
			}
		}
		if best.damage > 0 {
			hits = append(hits, best)
			sum0 += best.damage
		}
	}
	for _, c := range s.You.Hand {
		if c == nil || !c.Scroll || !opts[c.ID].CanCast || !opts[c.ID].CanUseItem {
			continue
		}
		for _, t := range opts[c.ID].Targets {
			if t.InstanceID == hero.ID && t.Damage > 0 {
				hits, sum0 = append(hits, turnHit{card: c, target: t, cost: c.Cost, damage: t.Damage, power: t.Power}), sum0+t.Damage
				break
			}
		}
	}
	for _, c := range s.You.field() {
		if c == nil || c.Attack <= 0 {
			continue
		}
		for _, at := range opts[c.ID].AttackTargets {
			if at == *hero.Position { // a shield stops spells only
				h := turnHit{card: c, cost: opts[c.ID].DirectAttackCost, damage: c.Attack, power: 99, attacker: true}
				hits, sum0 = append(hits, h), sum0+h.damage
			}
		}
	}
	open := hero.Position.Row <= s.Opponent.front()
	field := s.You.field()
	attack, power := 0, 0
	if dawnFind(field, stormFinger) != nil {
		attack, power = 1, 1
	}
	if dawnFind(field, stormBeast) != nil {
		attack++
	}
	for _, c := range s.You.Pool {
		if c == nil || c.Number != stormBolt && c.Number != stormVortex || !opts[c.ID].CanLearn || !open && !c.Pierce || p.cycled[c.ID] {
			continue
		}
		use := c.AttackCost
		if o := opts[c.ID].UseCost; o != nil {
			use = o
		}
		h := turnHit{card: c, cost: plus(c.LearnCost, use), damage: max(0, c.PrintedAttack+attack), power: c.Power + power, quick: true}
		hits, sum0 = append(hits, h), sum0+h.damage
	}
	// Only a spell that is still upright may be replaced, so a quick one takes a
	// free slot or that of a spell this kill does without.
	replaceable := map[string]bool{}
	for _, h := range hits {
		if h.quick {
			for _, id := range opts[h.card.ID].LearnReplacementIDs {
				replaceable[id] = true
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].damage > hits[j].damage })
	if len(hits) > 9 {
		hits = hits[:9]
	}
	summonable := func(number string) (*card, game.Position) {
		c := dawnFind(s.You.Hand, number)
		if c == nil || !opts[c.ID].CanSummon {
			return nil, game.Position{}
		}
		at, ok := d.spot(c, "")
		if !ok {
			return nil, at
		}
		return c, at
	}
	finger, fingerAt := summonable(stormFinger)
	beast, beastAt := summonable(stormBeast)
	rider, riderAt := summonable(fireRider)
	yarrow, yarrowAt := summonable(stormYarrow)
	if !open || s.Opponent.Shield > 0 {
		yarrow = nil
	}
	air := 0
	for _, c := range s.You.Hand {
		if c != nil && c.Category == "气" {
			air++
		}
	}
	if finger != nil && len(hits) == 0 {
		finger = nil
	}
	ult := s.You.Hero.Number == stormHero && opts[s.You.Hero.ID].CanUltimate && air >= 2 && s.Opponent.Shield == 0
	if sum0+2*len(hits)+4 < hero.Life {
		return Decision{}, false
	}
	var guards []int
	for _, c := range s.Opponent.Skills {
		if c != nil && !c.Horizontal && c.CanDefend && c.DefensePower > 0 {
			guards = append(guards, c.DefensePower)
		}
	}
	var chosen []turnHit
	var how, price int
	found := false
	for with := range 32 {
		if with&1 > 0 && finger == nil || with&2 > 0 && beast == nil || with&16 > 0 && rider == nil || with&4 > 0 && !ult || with&8 > 0 && (yarrow == nil || with&4 == 0 && p.threw != s.Number) {
			continue
		}
		base, direct, hand := map[string]int{}, 0, air
		if with&1 > 0 {
			base = plus(base, finger.Cost)
		}
		if with&2 > 0 {
			base = plus(base, beast.Cost)
			hand--
		}
		if with&16 > 0 {
			base = plus(base, rider.Cost)
		}
		if with&8 > 0 {
			base, direct = plus(base, yarrow.Cost), direct+2
			hand--
		}
		if with&4 > 0 {
			if direct++; hand < 2 {
				continue
			}
		}
		for mask := range 1 << len(hits) {
			var set []turnHit
			cost, damage, spells := base, direct, 0
			room := max(0, s.You.SkillSlots-known) + len(replaceable)
			for i, h := range hits {
				if mask&(1<<i) == 0 {
					continue
				}
				if !h.attacker {
					if with&1 > 0 && !h.card.Scroll {
						h.damage, h.power = h.damage+1, h.power+1
					}
					if with&2 > 0 && h.card.Category == "气" || with&16 > 0 && h.card.Category == "火" {
						h.damage++
					}
				}
				if set = append(set, h); h.attacker {
					damage += h.damage
				} else {
					spells += h.damage
				}
				if h.quick || replaceable[h.card.ID] {
					room--
				}
			}
			if damage+max(0, spells-s.Opponent.Shield) < hero.Life || room < 0 && slices.ContainsFunc(set, func(h turnHit) bool { return h.quick }) {
				continue
			}
			if damage+max(0, spells-blocked(set, guards)-s.Opponent.Shield) < hero.Life {
				continue
			}
			for _, h := range set {
				cost = plus(cost, h.cost)
			}
			if found && sum(cost) >= price || !d.payable(cost) {
				continue
			}
			chosen, how, price, found = set, with, sum(cost), true
		}
	}
	if !found {
		return Decision{}, false
	}
	p.killTurn = s.Number
	try := func(move game.ActionMessage, cost map[string]int) (Decision, bool) {
		if next, ok := p.fund(s, opts, move, cost); ok {
			return Decision{next, "整回合连招斩杀"}, true
		}
		return Decision{}, false
	}
	switch {
	case how&1 > 0:
		return try(dawnSummon(finger, fingerAt), finger.Cost)
	case how&2 > 0:
		return try(dawnSummon(beast, beastAt), beast.Cost)
	case how&16 > 0:
		return try(dawnSummon(rider, riderAt), rider.Cost)
	case how&4 > 0:
		p.threw = s.Number
		return try(action("use_ability", map[string]any{"instance_id": s.You.Hero.ID, "ability_type": "ultimate"}), nil)
	case how&8 > 0:
		return try(dawnSummon(yarrow, yarrowAt), yarrow.Cost)
	}
	sort.SliceStable(chosen, func(i, j int) bool { return chosen[i].quick && !chosen[j].quick })
	h := chosen[0]
	if h.attacker {
		return try(action("attack", map[string]any{"attacker_id": h.card.ID, "target_col": hero.Position.Col, "target_row": hero.Position.Row}), h.cost)
	}
	if !h.quick {
		return try(dawnCast(h.card, h.target, nil, []string{}), h.cost)
	}
	data := map[string]any{"instance_id": h.card.ID, "replace_id": ""}
	if known >= s.You.SkillSlots {
		best := 0
		for _, id := range opts[h.card.ID].LearnReplacementIDs {
			c := s.You.find(id)
			if c == nil || slices.ContainsFunc(chosen, func(x turnHit) bool { return x.card.ID == id }) {
				continue
			}
			if worth := 1 + sum(c.LearnCost); data["replace_id"] == "" || worth < best {
				data["replace_id"], best = id, worth
			}
		}
		if data["replace_id"] == "" {
			return Decision{}, false
		}
	}
	return try(action("learn_skill", data), h.card.LearnCost)
}

// warded: with 翡翠永生 a shield protects every unit from everything. Any other
// shield only soaks up the attack of spells, once per spell: a hit on several
// units uses it up like a hit on one, and direct attacks and the damage of
// effects pass it by.
func (p player) warded() bool {
	return p.Shield > 0 && dawnFind(p.Equipment, "2411101") != nil
}
