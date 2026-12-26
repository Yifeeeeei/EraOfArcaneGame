package bot

// 祈祷之焰 (free to learn, one fire a use) gathers three markers a turn and
// later trades them all for a fire companion from the hand that costs no more.
const (
	prayerFlame   = "3121103"
	prayerMarkers = "祈祷之焰标记物"
)

// prayerPlan returns the cost of the best companion the markers can bring now,
// and of the best one another use would allow.
func prayerPlan(s state, markers int) (now, later int) {
	for _, c := range s.You.Hand {
		if c == nil || c.Type != "伙伴" || c.Category != "火" {
			continue
		}
		if n := sum(c.Cost); n <= markers {
			now = max(now, n)
		} else if n <= markers+3 {
			later = max(later, n)
		}
	}
	return
}

func prayerReady(s state, markers int) bool {
	now, later := prayerPlan(s, markers)
	return now > 0 && later < now+2
}

// prayer adds to the score of using the spell.
func (p *Policy) prayer(c *card, s state) int {
	if c.Number != prayerFlame {
		return 0
	}
	m := c.Statuses[prayerMarkers]
	if prayerReady(s, m) {
		now, _ := prayerPlan(s, m)
		return 150 + 50*now
	}
	if m >= 9 {
		return -2000
	}
	return 0
}

func (p *Policy) prayerChoice(s state) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != "prayer_flame_choice" && pa.Type != "prayer_flame_summon_card" {
		return Decision{}, false
	}
	pick, best := "", -1
	if pa.Type == "prayer_flame_choice" {
		pick = "add_markers"
		c := dawnFind(s.You.Skills, prayerFlame)
		for _, x := range pa.Candidates {
			if text(x["instance_id"]) == "summon" && c != nil && prayerReady(s, c.Statuses[prayerMarkers]) {
				pick = "summon"
			}
		}
	} else {
		for _, x := range pa.Candidates {
			id := text(x["instance_id"])
			if c := s.You.find(id); c != nil && sum(c.Cost) > best {
				pick, best = id, sum(c.Cost)
			}
		}
	}
	if pick == "" {
		return Decision{}, false
	}
	move := action("resolve_action", map[string]any{"selected": []string{pick}, "decision_id": pa.ID, "payment": map[string]int{}})
	return Decision{move, "祈祷之焰"}, !p.blocked[Fingerprint(move)]
}

// prayerOrder uses 祈祷之焰 when it brings a companion, and otherwise with fire
// that nothing else wants. Trained weights know nothing about this spell.
func (p *Policy) prayerOrder(d dawnPosition, moves dawnMoves) {
	c := dawnFind(d.You.Skills, prayerFlame)
	top, end := -100000, -100000
	for _, m := range moves {
		if d.payable(m.cost) {
			top = max(top, m.score)
		}
		if m.move.Action == "end_turn" {
			end = m.score
		}
	}
	if top >= 1000 {
		return
	}
	for i, m := range moves {
		id := text(m.move.Data["instance_id"])
		if c != nil && m.move.Action == "cast_spell" && id == c.ID {
			n := c.Statuses[prayerMarkers]
			switch {
			case prayerReady(d.state, n):
				moves[i].score = top + 1
			case n < 9:
				moves[i].score = end + 1
			}
		}
		// It costs nothing to learn, so it is ready whenever fire is left.
		if m.move.Action == "learn_skill" {
			if x := d.You.find(id); x != nil && x.Number == prayerFlame {
				moves[i].score = top + 1
			}
		}
	}
}

// prayerSlot returns the learned 祈祷之焰 when every slot is taken: it was free,
// so it is the one to give way to a new skill.
func (p *Policy) prayerSlot(s state, known int) string {
	if c := dawnFind(s.You.Skills, prayerFlame); c != nil && known >= s.You.SkillSlots && !c.Horizontal {
		return c.ID
	}
	return ""
}
