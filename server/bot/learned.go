package bot

import (
	"encoding/binary"
	"eraofarcane/game"
	"fmt"
	"math"
	"strconv"
)

// Learned scores on top of a deck's rules, trained by self-play. A
// decision is a softmax over the rules' moves: each keeps its rule score and
// gains the sum of its features' weights. Features are hashed indicators: the
// card with the turn, the opposing hero, the energy left, and every card it is
// played beside or against, so pairs of cards can be learned as combos.
const (
	learnSize = 1 << 18
	learnTemp = 25.0 // rule points per unit of log-odds
)

type Learned struct{ W []float32 }

func mix(xs ...uint64) uint64 {
	h := uint64(0x9E3779B97F4A7C15)
	for _, x := range xs {
		h ^= x + 0x9E3779B97F4A7C15 + h<<6 + h>>2
		h *= 0xBF58476D1CE4E5B9
		h ^= h >> 29
	}
	return h
}

func cardID(c *card) uint64 {
	if c == nil {
		return 0
	}
	n, _ := strconv.ParseUint(c.Number, 10, 64)
	return n
}

// strange tells whether the public cards fit none of the known decks of the
// hero. What was learned about that hero then misleads: believing a quick deck
// to be 蕾曦娅's cost 16 points, not knowing the hero cost almost nothing.
func (p player) strange() bool {
	if p.Hero == nil || len(heroDecks[p.Hero.Number]) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, list := range [][]*card{p.field(), p.Skills, p.Graveyard} {
		for _, c := range list {
			if c != nil && c.Number != "" && c.Type != "人物" && !c.SetCounter {
				seen[c.Number] = true
			}
		}
	}
	if len(seen) < 3 {
		return false
	}
	for _, deck := range heroDecks[p.Hero.Number] {
		odd := 0
		for n := range seen {
			if !deck[n] {
				odd++
			}
		}
		if odd < 3 || 2*odd < len(seen) {
			return false
		}
	}
	return true
}

func bucket(n, lo, hi int) uint64 { return uint64(min(hi, max(lo, n)) - lo) }

type learnContext struct {
	d              dawnPosition
	opp            uint64
	avail          int
	shields, guard int
	mine, theirs   []uint64         // cards beside and against the move, tagged by zone
	base           []uint64         // small state facts, tagged
	kills          func(*card) bool // whether next turn can kill, with this spell learned too
	kill           bool
}

func (p *Policy) learnContext(d dawnPosition) *learnContext {
	x := &learnContext{d: d, opp: cardID(d.Opponent.Hero)}
	if d.Opponent.strange() {
		x.opp = 1
	}
	for _, n := range d.available {
		x.avail += max(0, n)
	}
	seen := map[uint64]bool{}
	add := func(list *[]uint64, zone uint64, c *card) {
		if c == nil {
			return
		}
		if h := mix(zone, cardID(c)); !seen[h] {
			seen[h] = true
			*list = append(*list, h)
		}
	}
	known := 0
	for _, c := range d.You.Hand {
		add(&x.mine, 1, c)
	}
	for _, c := range d.You.field() {
		add(&x.mine, 2, c)
	}
	for _, c := range d.You.Skills {
		if c == nil {
			continue
		}
		known++
		if c.Horizontal {
			add(&x.mine, 3, c)
		} else {
			add(&x.mine, 4, c)
			if c.CanDefend {
				x.shields++
			}
		}
	}
	for _, c := range d.Opponent.field() {
		if c != nil && !c.SetCounter {
			add(&x.theirs, 5, c)
		}
	}
	for _, c := range d.Opponent.Skills {
		add(&x.theirs, 6, c)
		if c != nil && !c.Horizontal && c.CanDefend {
			x.guard++
		}
	}
	life := func(c *card) uint64 {
		if c == nil {
			return 0
		}
		return bucket(c.Life, 0, 8)
	}
	turn := ownTurn(d.state)
	x.base = []uint64{
		mix(11, bucket(turn, 1, 9)), mix(12, x.opp), mix(13, x.opp, bucket((turn+1)/2, 1, 5)),
		mix(14, bucket(d.You.loadOf(), 0, 20)/2), mix(15, bucket(d.Opponent.loadOf(), 0, 20)/2),
		mix(16, bucket(known, 0, 5)), mix(17, bucket(x.shields, 0, 5), x.opp), mix(18, bucket(x.guard, 0, 5)),
		mix(19, life(d.You.Hero)), mix(20, life(d.Opponent.Hero)), mix(21, bucket(len(d.You.Hand), 0, 7)),
		mix(22, bucket(len(d.You.units()), 0, 9)), mix(23, bucket(len(d.Opponent.units()), 0, 9)),
		mix(24, bucket(d.You.loadOf()-d.Opponent.loadOf(), -8, 8)/2),
	}
	if d.You.Hero != nil && d.You.Hero.Category == "火" {
		x.kills = func(c *card) bool { return p.killsNext(d, c) }
		if x.kill = x.kills(nil); x.kill {
			x.base = append(x.base, 61)
		}
	}
	if d.dawn != nil {
		x.base = append(x.base, mix(25, bucket(d.dawn.AttackPower, 1, 20)/2))
	}
	return x
}

func (x *learnContext) move(m game.ActionMessage, cost map[string]int) []uint32 {
	kind := uint64(0)
	switch m.Action {
	case "summon":
		kind = 1
	case "learn_skill":
		kind = 2
	case "cast_spell":
		kind = 3
	case "use_item":
		kind = 4
	case "equip":
		kind = 5
	case "use_ability":
		kind = 6
	case "attack":
		kind = 7
	case "end_turn":
		kind = 8
	case "defend":
		kind = 9
	case "no_defend":
		kind = 10
	}
	id := text(m.Data["instance_id"])
	if id == "" {
		id = text(m.Data["attacker_id"])
	}
	c := x.d.You.find(id)
	k0 := mix(kind, cardID(c))
	out := []uint32{uint32(k0 % learnSize)}
	add := func(xs ...uint64) { out = append(out, uint32(mix(append([]uint64{k0}, xs...)...)%learnSize)) }
	for _, h := range x.base {
		add(h)
	}
	for _, h := range x.mine {
		add(h)
	}
	for _, h := range x.theirs {
		add(h)
	}
	left := bucket(x.avail-sum(cost), 0, 8)
	add(31, left)
	add(32, left, x.opp)
	add(33, left, bucket(x.shields, 0, 5))
	if r := x.d.You.find(text(m.Data["replace_id"])); r != nil {
		add(34, cardID(r))
	}
	if kind == 2 && c != nil && x.kills != nil && !x.kill && x.kills(c) {
		add(62)
		out = append(out, uint32(mix(kind, 62)%learnSize))
	}
	if n, ok := m.Data["boost_ids"].([]any); ok {
		add(35, bucket(len(n), 0, 4))
	}
	if n, ok := m.Data["devour_ids"].([]any); ok {
		add(36, bucket(len(n), 0, 4))
		for _, f := range n {
			add(37, cardID(x.d.You.find(text(f))))
		}
	}
	if m.Data["target_col"] != nil {
		col, row := number(m.Data["target_col"]), number(m.Data["target_row"])
		if u := x.d.Opponent.Units[min(2, max(0, col))][min(2, max(0, row))]; u != nil {
			class := uint64(0)
			if u.Type == "人物" {
				class = 1
			} else if c != nil && c.Attack >= u.Life {
				class = 2
			}
			add(41, class)
			add(42, class, x.opp)
			add(43, class, bucket(u.Life, 0, 8))
			add(44, cardID(u))
			add(45, class, bucket(x.guard, 0, 5))
			if c != nil {
				for _, t := range x.d.options[c.ID].Targets {
					if t.InstanceID == u.ID {
						add(46, bucket(t.Power-x.d.enemyDefense, -6, 4))
						break
					}
				}
			}
		}
	}
	return out
}

func (n *Learned) sum(f []uint32) (z float64) {
	for _, i := range f {
		z += float64(n.W[i])
	}
	return
}

// weigh turns rule scores into learned ones.
func (p *Policy) weigh(x *learnContext, moves []game.ActionMessage, costs []map[string]int, scores []int) []int {
	out := make([]int, len(moves))
	for i, m := range moves {
		out[i] = int(math.Round((float64(scores[i])/learnTemp + p.net.sum(x.move(m, costs[i]))) * learnTemp))
	}
	return out
}

// learnRank re-scores a main-phase list, with ending the turn as one of the
// choices at the rule score end.
func (p *Policy) learnRank(d dawnPosition, moves dawnMoves, end int) dawnMoves {
	if p.net == nil {
		return moves
	}
	var kept dawnMoves
	for _, m := range moves {
		if m.score >= 1000 {
			return moves // a kill or a rescue: nothing to weigh
		}
		if d.payable(m.cost) {
			kept = append(kept, m)
		}
	}
	kept = append(kept, dawnIntent{intent: intent{action("end_turn", nil), nil, end, "留着费用"}})
	var list []game.ActionMessage
	var costs []map[string]int
	var scores []int
	for _, m := range kept {
		list, costs, scores = append(list, m.move), append(costs, m.cost), append(scores, m.score)
	}
	for i, v := range p.weigh(p.learnContext(d), list, costs, scores) {
		kept[i].score = v
	}
	return kept
}

// learnDefend moves the risk of an attack across the defence threshold.
func (p *Policy) learnDefend(s state, opts map[string]game.DecisionCard, risk, threshold int) int {
	if p.net == nil || s.Spell == nil || risk >= 95 {
		return risk
	}
	x := p.learnContext(newDawnPosition(s, opts))
	n := uint64(0)
	if s.Spell.Skill != nil {
		n = cardID(s.Spell.Skill)
	}
	hit := uint64(0)
	if h := s.You.Hero; h != nil && opts[h.ID].Incoming != nil {
		hit = uint64(1 + min(4, max(0, opts[h.ID].Incoming.Damage)))
	}
	x.base = append(x.base, mix(51, n), mix(52, bucket(s.defensePower(), 0, 20)), mix(53, hit), mix(54, hit, x.opp), mix(55, bucket(risk, 0, 100)/10))
	v := p.weigh(x, []game.ActionMessage{action("no_defend", nil), action("defend", nil)}, make([]map[string]int, 2), []int{threshold, risk})
	return threshold + v[1] - v[0]
}

// readLearned reads little-endian float32 weights.
func readLearned(raw []byte) (*Learned, error) {
	if len(raw) != 4*learnSize {
		return nil, fmt.Errorf("learned weights: %d bytes, want %d", len(raw), 4*learnSize)
	}
	n := &Learned{W: make([]float32, learnSize)}
	for i := range n.W {
		n.W[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	return n, nil
}
