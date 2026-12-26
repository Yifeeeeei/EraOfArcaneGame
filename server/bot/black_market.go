package bot

import "strings"

// 黑市商贩 throws an item away, from the hand or the equipment, and draws two.
// The one to give is equipment whose counters are gone.
const blackMarket = "1021012"

// marketWorth is how gladly an item is given away; positive is a good trade.
func (p *Policy) marketWorth(c *card, s state) int {
	if c == nil || c.Type != "道具" {
		return -1000
	}
	worn := false
	for _, e := range s.You.Equipment {
		worn = worn || e != nil && e.ID == c.ID
	}
	if worn {
		if c.SetCounter || c.Aura || sum(c.Gain) > 0 {
			return -60 - 20*sum(c.Gain)
		}
		left := 0
		for name, n := range c.Statuses {
			if strings.HasSuffix(name, "标记物") {
				left += n
			}
		}
		if storedEnergy[c.Number] != nil {
			return 60 - 70*left
		}
		return -40
	}
	if storedEnergy[c.Number] != nil && ownTurn(s) >= 6 {
		return 15 // too late to pay for itself
	}
	return -20 - 4*sum(c.Cost)
}

func (p *Policy) marketReady(c *card, s state) bool {
	if c.Number != blackMarket {
		return true
	}
	for _, list := range [][]*card{s.You.Equipment, s.You.Hand} {
		for _, i := range list {
			if i != nil && p.marketWorth(i, s) > 0 {
				return true
			}
		}
	}
	return false
}

func (p *Policy) marketChoice(s state) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != "discard_card" || !p.generic() && p.plan == nil {
		return Decision{}, false
	}
	best, pick := -1000, ""
	for _, c := range pa.Candidates {
		id := text(c["instance_id"])
		if v := p.marketWorth(s.You.find(id), s); v > best {
			best, pick = v, id
		}
	}
	if pick == "" {
		return Decision{}, false
	}
	move := action("resolve_action", map[string]any{"selected": []string{pick}, "decision_id": pa.ID, "payment": map[string]int{}})
	return Decision{move, "卖掉用完的装备，抽2张"}, !p.blocked[Fingerprint(move)]
}
