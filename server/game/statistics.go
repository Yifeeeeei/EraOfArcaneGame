package game

import "eraofarcane/model"

// Classification for displaying a true zero, not permission to use a card.
// Inspect a fresh field instance so ordinary load taps and passive effects
// do not get presented as missed activations.
func HasActivationMetric(c *model.Card) bool {
	if c == nil {
		return false
	}
	ci := newCardInstanceWithID(c, 0, 1, "metric")
	ci.Position = &Position{}
	if cardHasActivePerTurn(ci) || cardHasActiveUltimate(ci) || abilityRequiresTap(ci, TriggerPerTurn) {
		return true
	}
	if !c.IsSkill() && cardHasActiveSpellReaction(ci) {
		return true
	}
	if c.IsItem() {
		if h, ok := cardBehavior(ci).(OnUseItemBehavior); ok && h.HasActiveUseItem(ci) {
			return true
		}
		return isCounterTrapCard(c.Number) || isSpellScrollCard(c)
	}
	return false
}

// Detached counters only. Never serialize these in a player's view or replay digest.
type CardUsage struct {
	Hand, Play, Learn, Cast, Activate, Generated, First int
}
type SeatUsage struct {
	Bot                     bool
	External                bool
	Profile                 string
	PluginID, PluginVersion string
	Cards                   map[string]*CardUsage
	originals               map[string]string
	seen                    map[string]bool
	inHand                  map[string]bool
}
type MatchUsage struct {
	AutomaticReason string
	First, Turns    int
	Seats           []SeatUsage
}

// Called before setup. Capture actual instances before any opening effect.
func (e *Engine) EnableStatistics(seats []MatchSeat, profiles []string) {
	u := &MatchUsage{Seats: make([]SeatUsage, len(seats))}
	for i, s := range seats {
		// Only server-controlled seats have IsBot. An ordinary connection
		// may carry a statistics-only label supplied by an external agent.
		external := !s.IsBot && profiles[i] != ""
		u.Seats[i] = SeatUsage{Bot: s.IsBot || external, External: external, Profile: profiles[i], Cards: map[string]*CardUsage{}, originals: map[string]string{}, seen: map[string]bool{}, inHand: map[string]bool{}}
	}
	e.usage = u
}

func (e *Engine) registerOriginals() {
	if e.usage == nil {
		return
	}
	e.usage.First = e.State.FirstPlayer
	for i := range e.usage.Seats {
		p := e.State.Players[i]
		for _, zone := range [][]*CardInstance{{p.Hero}, p.Deck, p.SkillPool} {
			for _, c := range zone {
				if c != nil && c.Card != nil {
					e.usage.Seats[i].originals[c.InstanceID] = c.Card.Number
				}
			}
		}
	}
}

// Called under the room action serializer after a terminal event.
func (e *Engine) TakeStatistics() *MatchUsage {
	e.mu.Lock()
	defer e.mu.Unlock()
	u := e.usage
	e.usage = nil
	if u != nil {
		u.Turns = e.State.TurnNumber
	}
	return u
}

func (e *Engine) countCard(i int, c *CardInstance, kind string) {
	if e.usage == nil || c == nil || c.Card == nil || i < 0 || i >= len(e.usage.Seats) {
		return
	}
	e.countInstance(i, c.InstanceID, c.Card.Number, kind)
}

func (e *Engine) countInstance(i int, id, num, kind string) {
	if id == "" || num == "" || i < 0 || i >= len(e.usage.Seats) {
		return
	}
	s := &e.usage.Seats[i]
	c := s.Cards[num]
	if c == nil {
		c = &CardUsage{}
		s.Cards[num] = c
	}
	// Do not credit generated, copied or stolen instances to a carried card.
	if s.originals[id] != num {
		if !s.seen[id] {
			c.Generated++
			s.seen[id] = true
		}
		return
	}
	switch kind {
	case "hand":
		if !s.inHand[id] {
			c.Hand++
			s.inHand[id] = true
		}
		return
	case "learn":
		c.Learn++
		return
	case "play":
		c.Play++
	case "cast":
		c.Cast++
	case "activate":
		c.Activate++
		if num[0] != '2' {
			return
		}
	}
	if c.First == 0 {
		c.First = max(1, e.State.TurnNumber)
	}
}

func (e *Engine) countEvent(ev GameEvent) {
	switch ev.Type {
	case "game_start":
		for i := range e.usage.Seats {
			p := e.State.Players[i]
			for _, c := range p.Hand {
				e.countCard(i, c, "hand")
			}
		}
	case "use_item", "counter_revealed", "ability_used":
		i, ok := ev.Data["player"].(int)
		if !ok {
			return
		}
		card, _ := ev.Data["card"].(map[string]any)
		id, _ := card["instance_id"].(string)
		num, _ := card["number"].(string)
		e.countInstance(i, id, num, "activate")
	}
}
