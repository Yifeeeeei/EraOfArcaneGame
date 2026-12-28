package game

// Detached counters only. Never serialize these in a player's view or replay digest.
type CardUsage struct {
	Hand, Play, Learn, Cast, Activate, Generated, First int
}
type SeatUsage struct {
	Bot       bool
	Profile   string
	Cards     map[string]*CardUsage
	originals map[string]string
	seen      map[string]bool
	inHand    map[string]bool
}
type MatchUsage struct {
	AutomaticReason string
	First, Turns    int
	Seats           []SeatUsage
}

// Called once, after setup and before publishing an ordinary cloud engine.
func (e *Engine) EnableStatistics(seats []MatchSeat, profiles []string) {
	u := &MatchUsage{First: e.State.FirstPlayer, Seats: make([]SeatUsage, len(seats))}
	for i, s := range seats {
		p := e.State.Players[i]
		x := SeatUsage{Bot: s.IsBot, Profile: profiles[i], Cards: map[string]*CardUsage{}, originals: map[string]string{}, seen: map[string]bool{}, inHand: map[string]bool{}}
		for _, zone := range [][]*CardInstance{{p.Hero}, p.Hand, p.Deck, p.SkillPool, p.ExtraDeck, p.Skills[:], p.Equipment[:]} {
			for _, c := range zone {
				if c != nil && c.Card != nil {
					x.originals[c.InstanceID] = c.Card.Number
				}
			}
		}
		u.Seats[i] = x
	}
	e.usage = u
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
