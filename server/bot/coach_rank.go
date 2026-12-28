// Inference adapted from yutation/ArcaneCoach-open _overlay/bot/zz_learn.go.
// Copyright (c) 2026 yutation. MIT license, see coach/LICENSE.
// Models and public card sets: advisor/plans at 4c420d04f540468d26b5d1ecca915d7fb466d793.
package bot

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"eraofarcane/game"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
)

const (
	coachSize = 1 << 18
	coachTemp = 25.0 // rule points per unit of log-odds
)

//go:embed coach/dawnlight.net.gz
var coachDawnlight []byte

//go:embed coach/storm.net.gz
var coachStorm []byte

// One immutable copy per model, shared by all matches. The uncompressed
// representation is exactly 2^18 little-endian float32 weights.
func coachModel(compressed []byte) func() []float32 {
	return sync.OnceValue(func() []float32 {
		z, err := gzip.NewReader(bytes.NewReader(compressed))
		if err != nil {
			return nil
		}
		defer z.Close()
		raw, err := io.ReadAll(io.LimitReader(z, coachSize*4+1))
		if err != nil || len(raw) != coachSize*4 {
			return nil
		}
		weights := make([]float32, coachSize)
		for i := range weights {
			weights[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
			if math.IsNaN(float64(weights[i])) || math.IsInf(float64(weights[i]), 0) {
				return nil
			}
		}
		return weights
	})
}

var (
	coachDawnWeights = coachModel(coachDawnlight)
	coachAirWeights  = coachModel(coachStorm)
)

func (p *Policy) coachWeights(s state) []float32 {
	if p.encounter != "" || s.Adventure.Node != "" || s.You.Hero == nil {
		return nil
	}
	// Only these two non-fire archetypes use learned ranking. In particular,
	// the upstream "water" model was trained with a different hero.
	switch {
	case p.profile == DawnProfileID && s.You.Hero.Number == "4511003":
		return coachDawnWeights()
	case p.profile == AirAggroProfileID && s.You.Hero.Number == "4311001":
		return coachAirWeights()
	}
	return nil
}

// Each line lists a public plan's hero followed by its distinct card numbers.
// Counts, order and private cards from the current game are never needed.
//
//go:embed coach/known-cards.txt
var coachPublicCards string

var coachHeroDecks = func() map[string][]map[string]bool {
	decks := map[string][]map[string]bool{}
	add := func(code string) {
		ids := strings.Fields(code)
		if len(ids) < 2 {
			return
		}
		have := make(map[string]bool, len(ids)-1)
		for _, id := range ids[1:] {
			if id != "//" {
				have[id] = true
			}
		}
		decks[ids[0]] = append(decks[ids[0]], have)
	}
	for _, profile := range Profiles() {
		add(profile.DeckCode)
	}
	for _, line := range strings.Split(coachPublicCards, "\n") {
		add(line)
	}
	return decks
}()

func (p player) coachLoad() (n int) {
	for _, c := range p.field() {
		if c != nil {
			n += sum(c.Gain)
		}
	}
	return
}

// The feature tags, hash arithmetic and bucket boundaries below are part of
// the trained model format. They must stay in sync with the exported weights.
func coachMix(xs ...uint64) uint64 {
	h := uint64(0x9E3779B97F4A7C15)
	for _, x := range xs {
		h = coachMixStep(h, x)
	}
	return h
}

func coachMixStep(h, x uint64) uint64 {
	h ^= x + 0x9E3779B97F4A7C15 + h<<6 + h>>2
	h *= 0xBF58476D1CE4E5B9
	return h ^ (h >> 29)
}

func coachCardID(c *card) uint64 {
	if c == nil {
		return 0
	}
	n, _ := strconv.ParseUint(c.Number, 10, 64)
	return n
}

// Mask the hero's identity for an unfamiliar build. Every known deck must
// disagree with at least three cards and at least half of the public cards.
func (p player) coachStrange() bool {
	if p.Hero == nil || len(coachHeroDecks[p.Hero.Number]) == 0 {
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
	for _, deck := range coachHeroDecks[p.Hero.Number] {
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

func coachBucket(n, lo, hi int) uint64 { return uint64(min(hi, max(lo, n)) - lo) }

type coachContext struct {
	d              dawnPosition
	opp            uint64
	avail          int
	shields, guard int
	mine, theirs   []uint64 // cards beside and against the move, tagged by zone
	base           []uint64 // small state facts, tagged
}

func newCoachContext(d dawnPosition) *coachContext {
	x := &coachContext{d: d, opp: coachCardID(d.Opponent.Hero)}
	if d.Opponent.coachStrange() {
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
		if h := coachMix(zone, coachCardID(c)); !seen[h] {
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
		return coachBucket(c.Life, 0, 8)
	}
	turn := ownTurn(d.state)
	ours, theirs := d.You.coachLoad(), d.Opponent.coachLoad()
	x.base = []uint64{
		coachMix(11, coachBucket(turn, 1, 9)),
		coachMix(12, x.opp),
		coachMix(13, x.opp, coachBucket((turn+1)/2, 1, 5)),
		coachMix(14, coachBucket(ours, 0, 20)/2), coachMix(15, coachBucket(theirs, 0, 20)/2),
		coachMix(16, coachBucket(known, 0, 5)),
		coachMix(17, coachBucket(x.shields, 0, 5), x.opp),
		coachMix(18, coachBucket(x.guard, 0, 5)),
		coachMix(19, life(d.You.Hero)), coachMix(20, life(d.Opponent.Hero)),
		coachMix(21, coachBucket(len(d.You.Hand), 0, 7)),
		coachMix(22, coachBucket(len(d.You.units()), 0, 9)), coachMix(23, coachBucket(len(d.Opponent.units()), 0, 9)),
		coachMix(24, coachBucket(ours-theirs, -8, 8)/2),
	}
	if d.dawn != nil {
		x.base = append(x.base, coachMix(25, coachBucket(d.dawn.AttackPower, 1, 20)/2))
	}
	return x
}

func (x *coachContext) move(m game.ActionMessage, cost map[string]int) []uint32 {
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
	k0 := coachMix(kind, coachCardID(c))
	out := make([]uint32, 1, 12+len(x.base)+len(x.mine)+len(x.theirs))
	out[0] = uint32(k0 % coachSize)
	prefix := coachMix(k0)
	add := func(xs ...uint64) {
		h := prefix
		for _, x := range xs {
			h = coachMixStep(h, x)
		}
		out = append(out, uint32(h%coachSize))
	}
	for _, h := range x.base {
		add(h)
	}
	for _, h := range x.mine {
		add(h)
	}
	for _, h := range x.theirs {
		add(h)
	}
	left := coachBucket(x.avail-sum(cost), 0, 8)
	add(31, left)
	add(32, left, x.opp)
	add(33, left, coachBucket(x.shields, 0, 5))
	if r := x.d.You.find(text(m.Data["replace_id"])); r != nil {
		add(34, coachCardID(r))
	}
	if n, ok := m.Data["boost_ids"].([]any); ok {
		add(35, coachBucket(len(n), 0, 4))
	}
	if n, ok := m.Data["devour_ids"].([]any); ok {
		add(36, coachBucket(len(n), 0, 4))
		for _, f := range n {
			add(37, coachCardID(x.d.You.find(text(f))))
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
			add(43, class, coachBucket(u.Life, 0, 8))
			add(44, coachCardID(u))
			add(45, class, coachBucket(x.guard, 0, 5))
			if c != nil {
				for _, t := range x.d.options[c.ID].Targets {
					if t.InstanceID == u.ID {
						add(46, coachBucket(t.Power-x.d.enemyDefense, -6, 4))
						break
					}
				}
			}
		}
	}
	return out
}

// The production policy is deterministic. Only the upstream evaluation
// path applies here, without training noise or self-play recording.
func (x *coachContext) score(weights []float32, move game.ActionMessage, cost map[string]int, base int) int {
	var adjustment float64
	for _, i := range x.move(move, cost) {
		adjustment += float64(weights[i])
	}
	return int(math.Round((float64(base)/coachTemp + adjustment) * coachTemp))
}

// coachRank only reweights payable candidates, leaving the policy's
// immediate wins and rescues untouched. The caller still sorts and checks
// the chosen action against the engine.
func (p *Policy) coachRank(d dawnPosition, moves dawnMoves, end int) dawnMoves {
	weights := p.coachWeights(d.state)
	if weights == nil {
		return moves
	}
	kept := make(dawnMoves, 0, len(moves)+1)
	for _, m := range moves {
		if m.score >= 1000 {
			return moves
		}
		if d.payable(m.cost) {
			kept = append(kept, m)
		}
	}
	kept = append(kept, dawnIntent{intent: intent{action("end_turn", nil), nil, end, "留着费用"}})
	x := newCoachContext(d)
	for i, m := range kept {
		kept[i].score = x.score(weights, m.move, m.cost, m.score)
	}
	return kept
}

// coachDefend shifts the risk relative to the policy's defense threshold.
func (p *Policy) coachDefend(s state, opts map[string]game.DecisionCard, risk, threshold int) int {
	if s.Spell == nil || risk >= 95 {
		return risk
	}
	weights := p.coachWeights(s)
	if weights == nil {
		return risk
	}
	x := newCoachContext(newDawnPosition(s, opts))
	n := uint64(0)
	if s.Spell.Skill != nil {
		n = coachCardID(s.Spell.Skill)
	}
	hit := uint64(0)
	if h := s.You.Hero; h != nil && opts[h.ID].Incoming != nil {
		hit = uint64(1 + min(4, max(0, opts[h.ID].Incoming.Damage)))
	}
	x.base = append(x.base,
		coachMix(51, n),
		coachMix(52, coachBucket(s.defensePower(), 0, 20)),
		coachMix(53, hit), coachMix(54, hit, x.opp),
		coachMix(55, coachBucket(risk, 0, 100)/10),
	)
	pass := x.score(weights, action("no_defend", nil), nil, threshold)
	defend := x.score(weights, action("defend", nil), nil, risk)
	return threshold + defend - pass
}
