package bot

import "eraofarcane/game"

// riderTiming saves 神火兽骑手 for a turn with a fire attack, and plays it ahead
// of that attack: its bonus is gone before our next turn. Without another
// companion or item that brings load it still comes down early.
func (p *Policy) riderTiming(s state, opts map[string]game.DecisionCard, moves []*intent) {
	rider := dawnFind(s.You.Hand, fireRider)
	if rider == nil {
		return
	}
	var summon *intent
	for _, m := range moves {
		if m.move.Action == "summon" && text(m.move.Data["instance_id"]) == rider.ID {
			summon = m
		}
	}
	if summon == nil {
		return
	}
	d := newDawnPosition(s, opts)
	card := func(m *intent) *card {
		id := text(m.move.Data["instance_id"])
		for _, c := range append(s.You.spells(), s.You.Hand...) {
			if c != nil && c.ID == id {
				return c
			}
		}
		return nil
	}
	strike, develop := 0, false
	for _, m := range moves {
		c := card(m)
		if m == summon || c == nil || m.score <= 0 {
			continue
		}
		switch m.move.Action {
		case "cast_spell", "use_item":
			if c.Category == "火" && !c.Sorcery && c.PrintedAttack > 0 && m.move.Data["target_col"] != nil {
				if _, ok := payment(s, d.available, plus(rider.Cost, m.cost)); ok {
					strike = max(strike, m.score)
				}
				continue
			}
			fallthrough
		case "summon", "equip":
			if _, ok := payment(s, d.available, m.cost); ok && sum(c.Gain) > 0 {
				develop = true
			}
		}
	}
	switch {
	case strike >= 1000: // the kill needs no help
	case strike > 0:
		summon.score = max(summon.score, strike+1)
	case develop:
		summon.score = -1
	}
}
