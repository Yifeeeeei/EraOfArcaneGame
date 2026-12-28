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
	skills := d.You.spells()
	volley := d.fireVolley(nil)
	growing := dawnFind(skills, primalFlame) != nil
	hasFodder := dawnFind(skills, "3121103") != nil || dawnFind(skills, "3121012") != nil
	hero := d.You.Hero
	if hero != nil && d.options[hero.ID].CanUltimate && (volley >= 2 || volley == 1 && ownTurn(d.state) >= 4) {
		moves.add(dawnAbility(hero, "ultimate"), nil, 1270, "梵天在连击前开启绝技，命中后永久增加火焰负载")
	}
	donor, recipient := false, false
	for _, c := range skills {
		if c == nil {
			continue
		}
		o := d.options[c.ID]
		donor = donor || fireDonor(c) > 0 && (c.Horizontal || c.Number == "3121107")
		recipient = recipient || fireRecipient(c) > 0 && fireDonor(c) == 0
		if c.Number == firePassion && o.CanCast && d.You.DeckCount > 0 && d.fireVolley(o.UseCost) >= min(2, volley) && volley > 0 {
			moves.add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 1240, "先释放激情之火，让后续命中补充手牌")
		}
	}
	for _, c := range d.You.Equipment {
		if c != nil && c.Number == "2021003" && !c.Horizontal && d.options[c.ID].CanPerTurn {
			for _, spell := range skills {
				if spell != nil && spell.Horizontal && !spell.Sorcery && !spell.DefenseOnly && sum(d.options[spell.ID].UseCost) < 3 && d.payable(d.options[spell.ID].UseCost) {
					moves.add(dawnAbility(c, "per_turn"), nil, 902, "随心魔杖重置低费法术")
					break
				}
			}
		}
	}
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		score := 0
		switch c.Number {
		case "1121001":
			score = 1150
		case "2121001":
			score = 1085
		case "1121002":
			score = 980
		case "1121108", "1021001":
			score = 886
		case "2121107":
			if d.You.DeckCount > 0 {
				score = 920
			}
		case "1121112":
			score = 687
			if sum(c.Cost) <= 1 {
				score = 980
			}
		case "1121006", "1121007":
			score = 819
		case "1121014":
			score = 727
		case "1121109":
			score = 515
			if d.fireVolley(c.Cost) >= 2 {
				score = 1180
			}
		case "1111001":
			if ownTurn(d.state) >= 3 {
				score = 736
			}
		case "1011002":
			if corrosionSpells(d.You) >= 3 {
				score = 812
			}
		case "2021003":
			if recipient {
				score = 665
			}
		case "2111002":
			if d.fireVolley(c.Cost) >= 1 {
				score = 785
			}
		case offeringTorch:
			if donor && recipient {
				score = 1130
			}
		}
		d.deployContender(moves, c, score)
	}
	priority := map[string]int{fireBall: 922, "3121002": 777, "3121003": 729, "3121004": 642, firePassion: 985, "3121107": 754}
	if dawnFind(d.You.units(), "1121108") != nil || dawnFind(d.You.units(), "1021001") != nil {
		priority["3121015"] = 749
	}
	if ownTurn(d.state) >= 2 && corrosionSpells(d.You) > 0 {
		priority[primalFlame] = 872
		if dawnFind(d.You.Hand, offeringTorch) != nil {
			priority["3121107"] = 853
		}
	}
	if growing && !hasFodder {
		priority["3121103"] = 837
		if dawnFind(d.You.Pool, "3121103") == nil {
			priority["3121012"] = 765
		}
	}
	d.contenderLearn(moves, cycled, priority)
}
