package game

import (
	"encoding/json"
	"eraofarcane/model"
)

// PlanningMemory keeps the few facts of a match that cards depend on but the
// server's position does not repeat. It is fed with the public events.
type PlanningMemory struct {
	players [2]planningRecall
	drawn   map[string]int
	hand    map[string]bool
	areas   map[string]SpellArea // 心海迷离's range until the turn ends
}

type planningRecall struct {
	heroNow, heroLast int
	hurtNow, hurtLast bool
	damage            int // to all own units this turn
	died              int // turns since a friendly death + 1, 0 = never
	casts, kinds      map[string]int
	attacks           int
	water             string // last cheap water spell
}

// PlanningEvent tells whether Event has a use for this kind.
func PlanningEvent(kind string) bool {
	switch kind {
	case "damage", "unit_destroyed", "spell_cast", "defense_attempt", "turn_end", "effect_trigger":
		return true
	}
	return false
}

// Event records one public event. raw is its data object.
func (m *PlanningMemory) Event(kind string, raw []byte) {
	if !PlanningEvent(kind) {
		return
	}
	var d struct {
		Player, Amount, Defender int
		Attacker                 *int
		Target, Skill, Source    json.RawMessage
		Effect                   string
		Area                     SpellArea
		Sources                  []SpellPowerSource `json:"power_sources"`
	}
	d.Player = -1
	_ = json.Unmarshal(raw, &d)
	card := func(raw json.RawMessage) (c planningCard) {
		c.Owner = -1
		_ = json.Unmarshal(raw, &c)
		return
	}
	valid := func(seat int) bool { return seat == 0 || seat == 1 }
	switch kind {
	case "damage":
		c := card(d.Target)
		if !valid(c.Owner) {
			return
		}
		p := &m.players[c.Owner]
		p.damage += d.Amount
		if definition := cardDBRef[c.Number]; definition == nil {
		} else if definition.IsHero() {
			p.heroNow += d.Amount
		} else if definition.IsCompanion() {
			p.hurtNow = true
		}
	case "unit_destroyed":
		if valid(d.Player) {
			m.players[d.Player].died = 1
		}
	case "spell_cast":
		seat := d.Player
		if d.Attacker != nil {
			seat = *d.Attacker
		}
		c := card(d.Skill)
		definition := cardDBRef[c.Number]
		if !valid(seat) || definition == nil {
			return
		}
		p := &m.players[seat]
		p.cast(definition)
		if isCombatSpellCard(definition) {
			p.attacks++
			if definition.Category == model.ElementWater && totalElementCost(definition.ElementsExpense) < 3 {
				p.water = c.Number
			}
		}
		for _, s := range d.Sources {
			if other := cardDBRef[s.CardNumber]; other != nil && s.InstanceID != c.InstanceID {
				p.cast(other)
			}
		}
	case "defense_attempt":
		if !valid(d.Defender) {
			return
		}
		for i, s := range d.Sources {
			if definition := cardDBRef[s.CardNumber]; definition != nil {
				p := &m.players[d.Defender]
				p.cast(definition)
				if i == 0 && definition.Category == model.ElementWater && totalElementCost(definition.ElementsExpense) < 3 {
					p.water = s.CardNumber
				}
			}
		}
	case "effect_trigger":
		if d.Effect == "mind_sea_maze_reform" {
			if m.areas == nil {
				m.areas = map[string]SpellArea{}
			}
			m.areas[card(d.Source).InstanceID] = d.Area
		}
	case "turn_end":
		m.areas = nil
		for i := range m.players {
			p := &m.players[i]
			p.heroLast, p.heroNow = p.heroNow, 0
			p.hurtLast, p.hurtNow = p.hurtNow, false
			p.casts, p.kinds, p.attacks, p.damage = nil, nil, 0, 0
			if p.died > 0 {
				p.died++
			}
		}
	}
}

func (p *planningRecall) cast(c *model.Card) {
	if p.casts == nil {
		p.casts, p.kinds = map[string]int{}, map[string]int{}
	}
	p.casts[c.Number]++
	p.kinds[c.Category]++
}

// See records which hand cards are new this turn.
func (m *PlanningMemory) See(s *PlanningState) {
	ids := make([]string, 0, len(s.You.Hand))
	for _, c := range s.You.Hand {
		if c != nil {
			ids = append(ids, c.InstanceID)
		}
	}
	m.see(ids, s.TurnNumber)
}

// SeeHand is See for a simulated game.
func (m *PlanningMemory) SeeHand(e *Engine, seat int) {
	ids := make([]string, 0, len(e.State.Players[seat].Hand))
	for _, c := range e.State.Players[seat].Hand {
		ids = append(ids, c.InstanceID)
	}
	m.see(ids, e.State.TurnNumber)
}

func (m *PlanningMemory) see(ids []string, turn int) {
	hand := make(map[string]bool, len(ids))
	for _, id := range ids {
		hand[id] = true
		if m.hand != nil && !m.hand[id] {
			if m.drawn == nil {
				m.drawn = map[string]int{}
			}
			m.drawn[id] = turn
		}
	}
	m.hand = hand
}

// Copy lets a position be analysed while later events arrive.
func (m *PlanningMemory) Copy() *PlanningMemory {
	out := *m
	out.drawn, out.areas = planningInts(m.drawn), planningMap(m.areas)
	for i := range out.players {
		out.players[i].casts, out.players[i].kinds = planningInts(m.players[i].casts), planningInts(m.players[i].kinds)
	}
	return &out
}

func (e *Engine) planningRecall(m *PlanningMemory, me int) {
	for _, ps := range e.State.Players {
		for _, c := range ps.Graveyard {
			if c.Statuses[enteredGraveyardTurnStatus] > 0 {
				e.State.CardEnteredGraveyardThisTurn = true
			}
		}
	}
	if m == nil {
		return
	}
	for i, ps := range e.State.Players {
		p := &m.players[i]
		ps.HeroDamageTakenThisTurn, ps.HeroDamageTakenLastTurn = p.heroNow, p.heroLast
		ps.FriendlyUnitDamagedThisTurn, ps.FriendlyUnitDamagedLastTurn = p.hurtNow, p.hurtLast
		ps.friendlyUnitDamageThisTurn = p.damage
		if p.died > 0 {
			ps.lastFriendlyDeathTurn = max(0, e.turnOrdinal()-p.died+1)
		}
		ps.SpellsCastByNumberThisTurn, ps.SpellsCastThisTurn = planningInts(p.casts), planningInts(p.kinds)
		ps.SpellAttacksThisTurn = p.attacks
		for _, skill := range ps.Skills {
			if skill != nil && m.areas[skill.InstanceID] != "" {
				skill.mindSeaRange, skill.mindSeaRangeTurn = m.areas[skill.InstanceID], e.turnOrdinal()
			}
		}
		if definition := cardDBRef[p.water]; definition != nil {
			ps.LastLowCostWaterSpell = e.newCardInstance(definition, i, e.State.TurnNumber)
		}
	}
	e.State.Players[me].DrawnTurn = planningInts(m.drawn)
}
