package bot

import (
	"eraofarcane/game"
	"maps"
	"sort"
	"strings"
)

// GenericProfileID plays any deck from printed numbers and engine previews.
const GenericProfileID = "generic-v1"

// NewGeneric returns the policy for decks without a dedicated one.
func NewGeneric() *Policy {
	p := New()
	p.profile, p.refined = GenericProfileID, true
	return p
}

// genericWeights tune the generic policy; a plan may replace them.
var genericWeights = []float64{
	335, // 0 companion base
	10,  // 1 per point of card rating above 5
	22,  // 2 per load
	7,   // 3 per load while the economy is small
	14,  // 4 per companion attack
	9,   // 5 per cost
	8,   // 6 wanted load
	262, // 7 sorcery base
	390, // 8 attack base
	3,   // 9 per damage point
	250, // 10 attack the enemy can still block
	12,  // 11 per booster
	318, // 12 attack skill base
	9,   // 13 per skill power
	26,  // 14 per skill attack
	14,  // 15 per attack skill already known
	300, // 16 defence skill base
	30,  // 17 per defence skill already known
	300, // 18 item base
	32,  // 19 defence risk threshold
	12,  // 20 risk per hero damage
	4,   // 21 defence cost
	31,  // 22 hero damage value
	0,   // 23 bonus for holding defence mana
	31,  // 24 hero damage when it brings them low
	400, // 25 storm: a lone attack that can still be stopped
	45,  // 26 storm: more per booster
	360, // 27 storm: a quick spell in the slot of a spent one
	300, // 28 storm: the hero's discard
	0,   // 29 storm: throw a card away for energy above this
}

// planBonus is what the plan adds to an official policy's score for a play.
func (p *Policy) planBonus(move game.ActionMessage, s state) int {
	id := text(move.Data["instance_id"])
	if id == "" || move.Action == "consume" {
		return 0
	}
	table := p.plan.Late
	if ownTurn(s) <= 3 {
		table = p.plan.Early
	}
	for _, list := range [][]*card{s.You.Hand, s.You.Pool, s.You.Skills, s.You.Equipment} {
		for _, c := range list {
			if c != nil && c.ID == id {
				return table[c.Number]
			}
		}
	}
	return 0
}

// spare lets the generic rules spend what an official policy left unused.
func (p *Policy) spare(d Decision, s state, opts map[string]game.DecisionCard) Decision {
	if p.plan == nil || p.plan.Spare <= 0 || p.generic() || d.Action.Action != "end_turn" {
		return d
	}
	return p.genericMain(s, opts)
}

// patience ranks attacks that do not kill the hero behind building the board,
// against the heroes the plan names.
func (p *Policy) patience(s state) int {
	if p.plan == nil || s.Opponent.Hero == nil {
		return 0
	}
	return p.plan.Patient[s.Opponent.Hero.Number]
}

func (p *Policy) weight(i int) float64 {
	if p.plan != nil && i < len(p.plan.Weights) {
		return p.plan.Weights[i]
	}
	return genericWeights[i]
}

func (p *Policy) gw(i int) int { return int(p.weight(i)) }

func (s state) load() (n int) {
	for _, c := range s.You.field() {
		if c != nil {
			n += sum(c.Gain)
		}
	}
	return
}

// when checks the timing condition written down for a card.
func (d dawnPosition) when(cond string) bool {
	mine, theirs, hurt := 0, 0, false
	for _, u := range d.You.units() {
		if u.Type != "人物" {
			mine++
		}
		hurt = hurt || u.Life < u.MaxLife
	}
	for _, u := range d.Opponent.units() {
		if u.Type != "人物" {
			theirs++
		}
	}
	life, foe, lost := 0, 0, 0
	if h := d.You.Hero; h != nil {
		life, lost = h.Life, h.MaxLife-h.Life
	}
	if h := d.Opponent.Hero; h != nil {
		foe = h.Life
	}
	ready, spent := false, false
	for _, c := range d.You.Skills {
		if c != nil && !c.Sorcery && !c.DefenseOnly && c.Attack > 0 {
			ready = ready || d.options[c.ID].CanCast
			spent = spent || c.Horizontal
		}
	}
	switch cond {
	case "never":
		return false
	case "hp_ahead":
		return life > foe
	case "hp_safe":
		return life >= 4
	case "hero_hurt":
		return lost >= 2
	case "ally_hurt":
		return hurt
	case "ally1":
		return mine >= 1
	case "ally2":
		return mine >= 2
	case "enemy1":
		return theirs >= 1
	case "enemy2":
		return theirs >= 2
	case "enemy_equip":
		for _, c := range d.Opponent.Equipment {
			if c != nil {
				return true
			}
		}
		return false
	case "enemy_ahead":
		return theirs > mine
	case "hand_low":
		return len(d.You.Hand) <= 3
	case "hand_ok":
		return len(d.You.Hand) >= 2
	case "attack_ready":
		return ready
	case "attack_spent":
		return spent && !ready
	case "grave":
		for _, c := range d.You.Graveyard {
			if c != nil && c.Type == "伙伴" {
				return true
			}
		}
		return false
	case "mid":
		return ownTurn(d.state) >= 3
	case "late":
		return ownTurn(d.state) >= 5
	}
	return true
}

// liking is a card's score offset from its note and the deck's plan.
func (p *Policy) liking(number string, s state) int {
	n := p.gw(1) * rating(number, s)
	if p.plan != nil {
		if ownTurn(s) <= 3 {
			n += p.plan.Early[number]
		} else {
			n += p.plan.Late[number]
		}
	}
	return n
}

func rating(number string, s state) int {
	n, ok := cardNotes[number]
	if !ok {
		return 0
	}
	if ownTurn(s) <= 3 {
		return n.early - 5
	}
	return n.late - 5
}

func (p *Policy) generic() bool { return p.profile == GenericProfileID }

func (p *Policy) genericKeepsHand(s state) bool {
	if p.plan != nil && p.plan.KeepAt > 0 {
		points := 0
		for _, c := range s.You.Hand {
			if c != nil {
				points += p.plan.Keep[c.Number]
			}
		}
		return points >= p.plan.KeepAt
	}
	early, sources := 0, 0
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		if cost := sum(c.Cost); cost <= 3 {
			early++
			if sum(c.Gain) > 0 && cost <= 2 {
				sources++
			}
		}
	}
	return sources >= 2 || sources >= 1 && early >= 3
}

func (p *Policy) genericKeepValue(c *card, s state) int {
	if c == nil {
		return -100
	}
	load := 0
	for _, u := range s.You.field() {
		if u != nil {
			load += sum(u.Gain)
		}
	}
	v := 30 + 4*max(0, c.Attack) + 2*max(0, c.Power)
	if g := sum(c.Gain); g > 0 {
		if load < 7 {
			v += 28 + 10*g - 5*sum(c.Cost)
		} else {
			v += 4 * g
		}
	}
	if strings.Contains(c.Tag, "传奇") {
		v += 12
	}
	if sum(c.Cost) > load+3 {
		v -= 14
	}
	return v + p.liking(c.Number, s)/2
}

func (p *Policy) genericImpact(d dawnPosition, t game.DecisionTarget) dawnDamageValue {
	v := d.damageValue(t.Impacts)
	if h := d.Opponent.Hero; h != nil {
		for _, hit := range t.Impacts {
			if hit.InstanceID == h.ID && hit.Damage > 0 {
				n, per := min(h.Life, hit.Damage), p.gw(22)
				if h.Life-n <= 2 {
					per = p.gw(24)
				}
				v.points += n * (per - 31)
			}
		}
	}
	for _, hit := range t.Impacts {
		u := d.Opponent.find(hit.InstanceID)
		if u == nil {
			continue
		}
		v.points += spellStatusLoss(u, hit, true)
		if hit.Burn > 0 {
			if u.Type == "人物" {
				v.points += 16 * min(3, hit.Burn)
			} else {
				v.points += 9 * min(u.Life, hit.Burn)
			}
		}
		if hit.EffectDamage > 0 {
			v.points += 14 * hit.EffectDamage
		}
		if hit.Destroyed {
			v.points += 30 + 12*sum(u.Gain)
		}
	}
	if v.points == 0 {
		v.points = shieldPressure(d.state, t)
	}
	return v
}

func (p *Policy) genericMain(s state, opts map[string]game.DecisionCard) Decision {
	d := newDawnPosition(s, opts)
	if kill, ok := p.fireKill(s, opts, d); ok && p.steps < 90 {
		return kill
	}
	if kill, ok := p.turnKill(s, opts, d); ok && p.steps < 90 {
		return kill
	}
	var moves dawnMoves
	var drives dawnMoves            // attacks with learned spells
	var windup []game.ActionMessage // ultimates that only pay off when a spell of the hero's element hits this turn
	var stores []income             // energy kept as counters: drawn only when a play needs it
	renewable := maps.Clone(opts)   // what can pay without using those counters up
	kept := map[string]bool{}       // attacks that need one more fire afterwards
	strikes := map[string]bool{}    // plays expected to land such a spell
	load, readySpells, defenses, known := s.load(), 0, 0, 0
	for _, c := range s.You.Skills {
		if c == nil {
			continue
		}
		known++
		if c.DefenseOnly {
			defenses++
		} else if !c.Sorcery && c.Attack > 0 {
			readySpells++
		}
	}
	growing := 0
	if load < p.gw(6) {
		growing = p.gw(6) - load
	}
	priority := func(v dawnDamageValue) int {
		if v.lethal {
			return 1600
		}
		return p.gw(8) + min(350, int(p.weight(9)*float64(v.points))) - p.patience(s)
	}
	for _, c := range append(s.You.spells(), s.You.Hand...) {
		if c == nil || !opts[c.ID].CanCast || !c.Scroll && c.Type != "技能" || c.Scroll && !opts[c.ID].CanUseItem {
			continue
		}
		o, note := opts[c.ID], cardNotes[c.Number]
		if c.Sorcery && !d.when(note.use) || c.Scroll && !d.when(note.play) {
			continue
		}
		for _, t := range o.Targets {
			if c.Sorcery {
				score := p.gw(7) + p.liking(c.Number, s) + p.sealing(c, s) + p.prayer(c, s) - 6*sum(o.UseCost)
				if note.use == "attack_ready" {
					score += 500
				}
				if t.Type == "unit" {
					u := s.Opponent.find(t.InstanceID)
					if u == nil || c.Number == "3221104" { // 水遁术 would hide an enemy
						continue
					}
					score += targetScore(u, s, 1, false, false) / 12
				}
				moves.add(dawnCast(c, t, nil, nil), t.Cost, score, "使用咒术："+c.Name)
				continue
			}
			v := p.genericImpact(d, t)
			v = p.overkill(d, c, t, v)
			v, extra := p.yanBonus(d, c, t, v)
			if v.points <= 0 && !v.lethal || s.Suppressed && !v.lethal {
				continue
			}
			send := func(boosts []string, cost map[string]int, score int, reason string) {
				move := dawnCast(c, t, nil, boosts)
				if c.Scroll {
					move.Action = "use_item"
				}
				if extra {
					kept[Fingerprint(move)] = true
				}
				if h := s.You.Hero; h != nil && c.Category == h.Category {
					strikes[Fingerprint(move)] = t.Power > d.enemyDefense || len(boosts) > 0
				}
				moves.add(move, cost, score, reason)
				if !c.Scroll {
					drives.add(move, cost, score, reason)
				}
			}
			if t.Power > d.enemyDefense {
				send([]string{}, t.Cost, priority(v)-4*sum(t.Cost), "进攻："+c.Name)
			} else if cost, boosts, ok := d.attackBudget(c, t, 0, nil); ok && !c.Scroll {
				score := priority(v) - 4*sum(cost) - p.gw(11)*len(boosts)
				if p.storm() && !v.lethal {
					score -= p.gw(26) * len(boosts)
					if d.payable(t.Cost) {
						send([]string{}, t.Cost, p.stormPoke(t, v.points), "逐张消耗防御："+c.Name)
					}
				}
				send(boosts, cost, score, "强化进攻："+c.Name)
			} else if !c.Scroll && d.payable(t.Cost) {
				// The opponent must spend its own next turn to stop this.
				score := p.gw(10) + min(150, v.points) - 6*sum(t.Cost) - 8*growing
				if p.storm() {
					score = p.stormPoke(t, v.points)
				}
				send([]string{}, t.Cost, score, "逼迫对手防御："+c.Name)
			}
		}
	}
	for _, c := range s.You.field() {
		if c == nil {
			continue
		}
		o := opts[c.ID]
		for _, pos := range o.AttackTargets {
			u := s.Opponent.Units[pos.Col][pos.Row]
			if u == nil || u.Statuses["防止致命"] > 0 && u.Life <= c.Attack && u.Type != "人物" {
				continue
			}
			v := d.damageValue([]game.DecisionImpact{{InstanceID: u.ID, Damage: c.Attack}})
			if v.points == 0 && !v.lethal {
				continue
			}
			moves.add(action("attack", map[string]any{"attacker_id": c.ID, "target_col": pos.Col, "target_row": pos.Row}), o.DirectAttackCost,
				priority(v)+25-10*sum(c.Gain), "直接攻击")
		}
		note, known := cardNotes[c.Number]
		bonus := func(cond string) int {
			if cond == "attack_ready" {
				return 500
			}
			return 0
		}
		if gain := storedEnergy[c.Number]; gain != nil {
			if move := action("use_ability", map[string]any{"instance_id": c.ID, "ability_type": "per_turn"}); o.CanPerTurn && !p.blocked[Fingerprint(move)] {
				o.CanPerTurn = false
				renewable[c.ID] = o
				stores = append(stores, income{c, gain, move, 4})
			}
		} else if o.CanPerTurn && (!known || d.when(note.turn)) {
			moves.add(action("use_ability", map[string]any{"instance_id": c.ID, "ability_type": "per_turn"}), nil, 352+bonus(note.turn), "发动回合技："+c.Name)
		}
		if o.CanUltimate && (!known && ownTurn(s) >= 3 || known && d.when(note.ult) || c.Number == blackMarket) && p.marketReady(c, s) {
			move := action("use_ability", map[string]any{"instance_id": c.ID, "ability_type": "ultimate"})
			if note.ult == "attack_ready" {
				windup = append(windup, move)
			} else {
				moves.add(move, nil, 285+bonus(note.ult), "发动绝技："+c.Name)
			}
		}
	}
	for _, c := range s.You.Hand {
		if c == nil {
			continue
		}
		o, cost := opts[c.ID], sum(c.Cost)
		if gain := storedItem[c.Number]; gain != nil {
			// Only worth opening to pay for something this turn.
			if move := action("use_item", map[string]any{"instance_id": c.ID}); o.CanUseItem && !p.blocked[Fingerprint(move)] {
				stores = append(stores, income{c, gain, move, 5})
			}
			continue
		}
		body := p.gw(2)*sum(c.Gain) + p.gw(3)*growing*min(2, sum(c.Gain)) + p.gw(4)*max(0, c.Attack) + 3*min(4, c.Life) - p.gw(5)*cost + p.liking(c.Number, s)
		note, noted := cardNotes[c.Number]
		if noted && !d.when(note.play) && c.Type != "伙伴" {
			continue
		}
		if noted && !d.when(note.play) {
			body -= 60
		}
		item := p.gw(18) + p.liking(c.Number, s) - 7*cost
		if note.play == "attack_ready" {
			item += 500
		}
		switch {
		case c.Type == "伙伴" && o.CanSummon:
			score := p.gw(0) + body
			if c.HasPerTurn || c.HasPrayer || c.Aura || len(c.Bound) > 0 {
				score += 14
			}
			// A card that devours may not enter without doing so.
			if pos, ok := d.spot(c, ""); ok && len(o.DevourCandidates) == 0 {
				moves.add(dawnSummon(c, pos), c.Cost, score, "召唤："+c.Name)
			}
			if len(o.DevourCandidates) > 0 {
				var food []*card
				for _, id := range o.DevourCandidates {
					if u := s.You.find(id); u != nil && u.Type != "人物" {
						food = append(food, u)
					}
				}
				sort.SliceStable(food, func(i, j int) bool {
					return p.genericKeepValue(food[i], s)+8*sum(food[i].Gain) < p.genericKeepValue(food[j], s)+8*sum(food[j].Gain)
				})
				ids, lost := []string{}, 0
				for i, u := range food {
					if i == 4 {
						break
					}
					ids, lost = append(ids, u.ID), lost+sum(u.Gain)
					if pos, ok := d.spot(c, u.ID); ok {
						move := dawnSummon(c, pos)
						move.Data["devour_ids"] = append([]string{}, ids...)
						moves.add(action("summon", move.Data), c.Cost, score-24*lost-6*i+30, "吞噬召唤："+c.Name)
					}
				}
			}
		case c.Equipment && o.CanUseItem && c.CanPlace:
			moves.add(action("equip", map[string]any{"instance_id": c.ID, "replace_id": ""}), c.Cost, p.gw(0)+body, "装备："+c.Name)
		case c.Counter && o.CanUseItem && c.CanPlace:
			moves.add(action("use_item", map[string]any{"instance_id": c.ID}), nil, 150+p.liking(c.Number, s), "盖放："+c.Name)
		case len(o.TerrainPositions) > 0:
			for i, pos := range o.TerrainPositions {
				if i < 3 {
					moves.add(action("place_terrain", map[string]any{"instance_id": c.ID, "col": pos.Col, "row": pos.Row}), c.Cost, 290-6*cost-i, "放置地形："+c.Name)
				}
			}
		case o.CanUseItem && !c.Scroll && !c.Equipment && !c.Counter:
			moves.add(action("use_item", map[string]any{"instance_id": c.ID}), c.Cost, item+p.sealing(c, s), "使用道具："+c.Name)
		}
	}
	replace := p.prayerSlot(s, known)
	if (known < s.You.SkillSlots || replace != "") && (load >= 3 || ownTurn(s) >= 2) {
		for _, c := range s.You.Pool {
			if c == nil || !opts[c.ID].CanLearn {
				continue
			}
			use, score := sum(opts[c.ID].UseCost), 0
			if use > load+1 {
				continue
			}
			switch {
			case c.DefenseOnly:
				score = p.gw(16) + 6*c.Power - p.gw(17)*defenses
			case c.Sorcery:
				score = p.gw(7) + 6
				if !d.when(cardNotes[c.Number].play) {
					continue
				}
			default:
				score = p.gw(12) + p.gw(13)*c.Power + p.gw(14)*max(0, c.PrintedAttack) - 7*use - p.gw(15)*readySpells
				if c.Area != "" && c.Area != "single" {
					score += 15
				}
			}
			moves.add(action("learn_skill", map[string]any{"instance_id": c.ID, "replace_id": replace}), c.LearnCost, score+p.liking(c.Number, s)-7*sum(c.LearnCost)-6*growing+p.purpose(d, c)+p.sealing(c, s), "学习："+c.Name)
		}
	}
	if p.storm() {
		p.stormMoves(d, &moves, known)
		p.stormOrder(d, moves)
	}
	if end := 100; p.net != nil {
		if p.plan != nil && !p.generic() {
			end = p.plan.Spare
		}
		moves = p.learnRank(d, moves, end)
	}
	p.prayerOrder(d, moves)
	all := make([]*intent, len(moves))
	for i := range moves {
		all[i] = &moves[i].intent
	}
	p.riderTiming(s, opts, all)
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].score > moves[j].score })
	if p.steps < 90 {
		for _, m := range moves {
			if p.plan != nil && !p.generic() && p.net == nil && m.score < p.plan.Spare {
				break
			}
			strike := strikes[Fingerprint(m.move)]
			if kept[Fingerprint(m.move)] {
				// Raise the extra fire first; the attack itself still pays its own cost.
				spareFire := m.move
				spareFire.Data = maps.Clone(m.move.Data)
				if move, ok := p.fund(s, renewable, spareFire, plus(m.cost, map[string]int{"火": 1})); ok && move.Action != m.move.Action {
					return Decision{move, m.reason}
				}
			}
			if m.move.Action == "end_turn" {
				if d, ok := p.drive(s, renewable, drives); ok {
					return d
				}
			}
			if move, ok := p.fund(s, renewable, m.move, m.cost); ok {
				if strike {
					for _, u := range windup {
						if !p.blocked[Fingerprint(u)] {
							return Decision{u, "先发动绝技，再进攻"}
						}
					}
				}
				return Decision{move, m.reason}
			}
			richer := s
			for _, from := range stores {
				richer.You.Elements = plus(richer.You.Elements, from.gain)
				if _, ok := p.fund(richer, renewable, m.move, m.cost); ok {
					return Decision{from.move, "取用储存的能量：" + from.source.Name}
				}
			}
		}
	}
	if d, ok := p.drive(s, renewable, drives); ok && p.steps < 90 {
		return d
	}
	return Decision{action("end_turn", nil), "结束回合"}
}

func (p *Policy) genericDefend(s state, opts map[string]game.DecisionCard) Decision {
	decline := Decision{action("no_defend", nil), "保留资源，不防御"}
	if s.Spell == nil {
		return decline
	}
	if d, ok := p.counterKill(s, opts); ok {
		return d
	}
	risk, lethal := incomingSpellThreat(s, opts)
	for _, c := range s.You.units() {
		if hit := opts[c.ID].Incoming; hit != nil {
			if c.Type == "人物" {
				risk += p.gw(20)*hit.Damage + 14*min(2, hit.Burn)
			} else if sum(c.Gain) >= 3 && (hit.Destroyed || hit.Damage >= c.Life) {
				risk += 25
			}
		}
	}
	if !lethal {
		risk = p.learnDefend(s, opts, risk, p.gw(19))
	}
	if risk < p.gw(19) && !lethal {
		return decline
	}
	return p.singleMainDefense(s, opts, risk, decline)
}

// genericAnswer walks through selections the rules may accept when the usual
// default was refused, instead of giving up the game.
func (p *Policy) genericAnswer(pa *pending) (game.ActionMessage, bool) {
	if pa.Type == "spell_payment_attribution" && len(pa.Candidates) > 0 {
		if have, ok := pa.Context["payment_available"].(map[string]any); ok {
			pool := map[string]int{}
			for k, v := range have {
				pool[k] = number(v)
			}
			if pay, ok := payment(state{}, pool, pa.Cost); ok {
				move := action("resolve_action", map[string]any{"selected": []string{text(pa.Candidates[0]["instance_id"])}, "decision_id": pa.ID, "payment": pay})
				if !p.blocked[Fingerprint(move)] {
					return move, true
				}
			}
		}
	}
	var ids []string
	for _, c := range pa.Candidates {
		if id := text(c["instance_id"]); id != "" && c["can_select"] != false {
			ids = append(ids, id)
		}
	}
	ids = ids[:min(len(ids), 12)]
	var found game.ActionMessage
	tried := 0
	var walk func(from int, chosen []string) bool
	walk = func(from int, chosen []string) bool {
		if tried > 150 {
			return false
		}
		if len(chosen) >= pa.Min && len(chosen) <= pa.Max {
			tried++
			move := action("resolve_action", map[string]any{"selected": chosen, "decision_id": pa.ID, "payment": map[string]int{}})
			if !p.blocked[Fingerprint(move)] {
				found = move
				return true
			}
		}
		if len(chosen) >= pa.Max {
			return false
		}
		for i := from; i < len(ids); i++ {
			if walk(i+1, append(append([]string{}, chosen...), ids[i])) {
				return true
			}
		}
		return false
	}
	return found, walk(0, []string{})
}

// storedEnergy lists equipment whose counters turn into elements and nothing else.
var storedEnergy = map[string]map[string]int{
	"2021023": {"无": 2}, "2121001": {"火": 1}, "2121014": {"火": 2}, "2221014": {"水": 3}, "2421014": {"地": 4},
}

// StoredEnergy is what one use of a counter-based energy item gives, if it is one.
func StoredEnergy(number string) map[string]int { return storedEnergy[number] }

// storedItem lists free one-shot cards whose only effect is energy this turn.
var storedItem = map[string]map[string]int{
	"2021005": {"无": 1}, // 瓶装元素
	"2321103": {"气": 1}, // 雷鸣之息
	"2201102": {"无": 3}, // 幻创之梦-幻能
}

// NeedsStrike tells whether an ultimate is lost unless a spell lands the same turn.
func NeedsStrike(number string) bool {
	return cardNotes[number].ult == "attack_ready"
}

// overkill lowers the worth of a big one-shot attack card on small companions:
// every point of damage beyond their life could have hit the hero later.
func (p *Policy) overkill(d dawnPosition, c *card, t game.DecisionTarget, v dawnDamageValue) dawnDamageValue {
	if !c.Scroll || c.PrintedAttack < 3 || v.lethal {
		return v
	}
	best := 0
	for _, hit := range t.Impacts {
		if u := d.Opponent.find(hit.InstanceID); u != nil {
			if u.Type == "人物" && hit.Damage > 0 {
				return v
			}
			best = max(best, min(u.Life, hit.Damage))
		}
	}
	v.points -= overkillCost * max(0, c.PrintedAttack-best)
	return v
}

// overkillCost per point: 30 to 200 all win as often as 0 (651 pairs each), and
// from 60 on the finisher mostly goes to the hero.
const overkillCost = 60

// spot is placement, except that a companion with attack goes to the front row:
// only the front row may attack directly. Taunt is reachable anywhere anyway.
func (d dawnPosition) spot(c *card, removeID string) (game.Position, bool) {
	if c.Attack > 0 && c.Life >= 2 {
		for _, col := range []int{1, 0, 2} {
			if u := d.You.Units[col][0]; u == nil || u.ID == removeID && removeID != "" {
				return game.Position{Col: col, Row: 0}, true
			}
		}
	}
	return d.placement(c, removeID)
}

// refinedChoice answers prompts that need more than the usual default.
func (p *Policy) refinedChoice(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	if decision, ok := p.sealChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.stormChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.marketChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.yanChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.jiuChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.lifeChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.riderChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.prayerChoice(s); ok {
		return decision, true
	}
	if decision, ok := p.heartChoice(s, opts); ok {
		return decision, true
	}
	return Decision{}, false
}
