package bot

import (
	"eraofarcane/game"
	"math/bits"
	"slices"
)

// thrift pays for a chosen defence with the least load. The official rule
// takes any single card that covers the cost, however much of it is lost.
func (p *Policy) thrift(d Decision, s state, opts map[string]game.DecisionCard) Decision {
	if d.Action.Action != "defend" || p.encounter != "" {
		return d
	}
	list := func(key string) (ids []string) {
		all, _ := d.Action.Data[key].([]any)
		for _, x := range all {
			ids = append(ids, text(x))
		}
		return
	}
	used := list("overexert_ids")
	if len(used) == 0 {
		return d
	}
	var cost map[string]int
	boosts := list("boost_ids")
	mains := list("skill_ids")
	scrolls := list("scroll_ids")
	found := 0
	for _, x := range availableDefenseSources(s, opts) {
		if slices.Contains(mains, x.c.ID) || slices.Contains(scrolls, x.c.ID) {
			cost, found = plus(cost, x.cost), found+1
		} else if slices.Contains(boosts, x.c.ID) {
			cost, found = plus(cost, x.boostCost), found+1
		}
	}
	if found != len(mains)+len(scrolls)+len(boosts) {
		return d
	}
	price := func(c *card) int {
		n := 8*(sum(c.Gain)+max(0, c.Attack)) + 1
		if c.Type == "人物" {
			n += 16
		}
		return n
	}
	var cards []*card
	best := 0
	for _, c := range s.You.field() {
		if c == nil {
			continue
		}
		if slices.Contains(used, c.ID) {
			best += price(c)
		}
		if opts[c.ID].CanOverexert && sum(c.Gain) > 0 {
			cards = append(cards, c)
		}
	}
	slices.SortStableFunc(cards, func(a, b *card) int { return price(a) - price(b) })
	cards = cards[:min(len(cards), 12)]
	for mask := 1; mask < 1<<len(cards); mask++ {
		if bits.OnesCount(uint(mask)) > len(used)+3 {
			continue
		}
		total := 0
		for i, c := range cards {
			if mask&(1<<i) != 0 {
				total += price(c)
			}
		}
		if total >= best {
			continue
		}
		have, ids := plus(s.You.Elements, nil), []string{}
		for i, c := range cards {
			if mask&(1<<i) != 0 {
				have, ids = plus(have, c.Gain), append(ids, c.ID)
			}
		}
		pay, ok := payment(s, have, cost)
		if !ok {
			continue
		}
		data := map[string]any{}
		for k, v := range d.Action.Data {
			data[k] = v
		}
		data["overexert_ids"], data["payment"] = ids, pay
		move := action("defend", data)
		if !p.blocked[Fingerprint(move)] {
			best, d = total, Decision{move, d.Reason}
		}
	}
	return d
}
