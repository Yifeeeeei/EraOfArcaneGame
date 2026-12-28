package bot

import (
	"eraofarcane/game"
	"sort"
)

const (
	primalFlame   = "3111102"
	firePassion   = "3121007"
	offeringTorch = "2121110"
	fireBall      = "3121001"
)

// Plan around the current spell costs. A ready scroll counts only if it has
// a legal target and fits in the same budget as the rest of the sequence.
func (d dawnPosition) fireVolley(extra map[string]int) int {
	var shots []map[string]int
	for _, c := range append(d.You.spells(), d.You.Hand...) {
		if c == nil || c.Category != "火" || c.Sorcery {
			continue
		}
		o := d.options[c.ID]
		if !o.CanCast || c.Scroll && !o.CanUseItem {
			continue
		}
		for _, t := range o.Targets {
			if t.Damage > 0 || len(t.Impacts) > 0 {
				shots = append(shots, t.Cost)
				break
			}
		}
	}
	sort.SliceStable(shots, func(i, j int) bool { return sum(shots[i]) < sum(shots[j]) })
	count := 0
	for _, cost := range shots {
		if next := plus(extra, cost); d.payable(next) {
			extra = next
			count++
		}
	}
	return count
}

func fireDonor(c *card) int {
	if c.Sorcery || c.Category != "火" || c.DefenseOnly || c.Number == fireBall || c.Number == "3121015" || c.Attack < 2 {
		return 0
	}
	score := 25*c.Attack + 2*c.AttackPower
	if c.Horizontal {
		score += 45
	}
	if c.Number == "3121107" {
		score += 30
	}
	return score
}
func fireRecipient(c *card) int {
	if c.Sorcery || c.DefenseOnly || c.Category != "火" {
		return 0
	}
	score := 0
	switch c.Number {
	case fireBall:
		score = 120
	case "3121015":
		score = 105
	case "3121002", "3121003", "3121004":
		score = 80
	}
	if score > 0 && !c.Horizontal {
		score += 25
	}
	return score
}

func (d dawnPosition) tournamentFire(moves *dawnMoves, cycled map[string]bool) {
	plan := &brahmaPlan
	skills := d.You.spells()
	volley := d.fireVolley(nil)
	growing := dawnFind(skills, primalFlame) != nil
	hasFodder := dawnFind(skills, "3121103") != nil || dawnFind(skills, "3121012") != nil
	donor, recipient := false, false
	strike := 0
	for _, m := range *moves {
		if m.followUp == "fire-hit" && d.payable(m.cost) {
			strike = max(strike, m.score)
		}
	}
	hero := d.You.Hero
	// Generic brahma winds up only for a projected hit. The local deck can
	// also use Passion before the volley, so arm both before the first hit.
	if hero != nil && d.options[hero.ID].CanUltimate && volley >= 2 && strike > 0 && strike < 1000 {
		moves.add(dawnAbility(hero, "ultimate"), nil, 870, "梵天在连击前开启绝技，命中后永久增加火焰负载")
	}
	for _, c := range skills {
		if c == nil {
			continue
		}
		o := d.options[c.ID]
		donor = donor || fireDonor(c) > 0 && (c.Horizontal || c.Number == "3121107")
		recipient = recipient || fireRecipient(c) > 0 && fireDonor(c) == 0
		if c.Number == firePassion && o.CanCast && d.You.DeckCount > 0 && volley > 0 && d.fireVolley(o.UseCost) >= min(2, volley) {
			score := plan.w(7) + plan.liking(d.state, c) - 6*sum(o.UseCost) + 500
			moves.add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, score, "先释放激情之火，让后续命中补充手牌")
		}
	}
	for _, c := range d.You.Equipment {
		if c != nil && c.Number == "2021003" && !c.Horizontal && d.options[c.ID].CanPerTurn && volley == 0 {
			for _, spell := range skills {
				if spell != nil && spell.Horizontal && !spell.Sorcery && !spell.DefenseOnly && sum(d.options[spell.ID].UseCost) < 3 && d.payable(d.options[spell.ID].UseCost) {
					moves.add(dawnAbility(c, "per_turn"), nil, 352, "随心魔杖重置低费法术")
					break
				}
			}
		}
	}
	for _, c := range d.You.Hand {
		if c == nil || c.Scroll {
			continue
		}
		score := plan.body(d.state, c)
		switch c.Number {
		case "1121109":
			if d.fireVolley(c.Cost) > 0 && strike < 1000 {
				score = max(score, strike+1)
			} else if d.companions > 1 {
				continue
			}
		case "1111001":
			if ownTurn(d.state) < 3 {
				score -= 60
			}
		case "1011002":
			if ownTurn(d.state) < 5 {
				score -= 60
			}
		case "2021003":
			if !recipient {
				continue
			}
		case "2111002":
			if d.fireVolley(c.Cost) < 1 {
				continue
			}
		case offeringTorch:
			// This is specific to the tournament recipe. Upstream brahma has
			// neither this item nor Primal Flame, so only trade a real donor.
			if !donor || !recipient {
				continue
			}
			score = 790
		}
		d.deployContender(moves, c, score)
	}
	priority := plan.learnScores(d)
	// Local tournament cards. Reserve a sacrificial skill for Primal Flame
	// and make a cheap receiver available before spending the torch.
	if !growing && corrosionSpells(d.You) > 0 {
		priority[primalFlame] += 140
	}
	if growing && !hasFodder {
		priority["3121103"] += 185
	}
	if !growing || hasFodder {
		delete(priority, "3121103")
	}
	if dawnFind(d.You.Hand, offeringTorch) != nil {
		priority["3121107"] += 70
	}
	if d.You.DeckCount > 0 {
		priority[firePassion] += 110
	}
	d.contenderLearn(moves, cycled, priority)
}
