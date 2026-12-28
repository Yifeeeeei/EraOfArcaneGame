package bot

import "eraofarcane/game"

const (
	stormChimera  = "1321010"
	suSparrow     = "1311101"
	windBreath    = "2321103"
	severedFinger = "1011103"
	thunderBeast  = "1321006"
)

func airDiscardPriority(c *card) int {
	switch c.Number {
	case windBreath:
		return 100
	case "1321102":
		return 85
	case "1011002", "1321113":
		return 70
	case "1321003", "1021106", "1321005":
		return 45
	case thunderBeast, severedFinger, suSparrow, stormChimera:
		return -50
	}
	return 20
}

func (d dawnPosition) airAggro(moves *dawnMoves, cycled map[string]bool) {
	units := d.You.units()
	skills := d.You.spells()
	chimera := dawnFind(units, stormChimera) != nil
	cheapTargets := false
	for _, u := range units {
		if u.Type == "伙伴" && u.Category == "气" && u.Horizontal && sum(u.Gain) <= 1 {
			cheapTargets = true
		}
	}
	combo := dawnFind(d.You.Hand, suSparrow) != nil
	finish := d.Opponent.Hero != nil && d.Opponent.Hero.Life <= 1 && d.Opponent.Shield == 0
	for _, c := range units {
		o := d.options[c.ID]
		switch c.Number {
		case "1021106":
			if o.CanPerTurn && len(d.You.Hand) < 5 && d.You.DeckCount > 0 {
				moves.add(dawnAbility(c, "per_turn"), nil, 995, "富豪补牌，寻找风暴奇美拉")
			}
		case "4311001":
			if !o.CanUltimate {
				continue
			}
			spare := 0
			for _, h := range d.You.Hand {
				if h != nil && h.Category == "气" && airDiscardPriority(h) > 0 {
					spare++
				}
			}
			if finish {
				moves.add(dawnAbility(c, "ultimate"), nil, 2450, "雷术士肃的绝技收尾")
			} else if spare >= 2 && (combo && d.space > 0 && sum(d.available) >= 3 || ownTurn(d.state) >= 3 && len(d.You.Hand) >= 4) {
				moves.add(dawnAbility(c, "ultimate"), nil, 1120, "丢弃大气手牌，衔接银叶的入场伤害")
			}
		case "1321005":
			if o.CanUltimate && sum(d.available) <= 2 {
				for _, h := range d.You.Hand {
					if h != nil && airDiscardPriority(h) >= 45 {
						moves.add(dawnAbility(c, "ultimate"), nil, 920, "驭风师将余牌转成大气，继续施法")
						break
					}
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
		case "1321002":
			score = 1160
		case "1321003":
			score = 620
			if c.Drawn {
				score = 1090
			}
		case "1021001":
			score = 1030
		case stormChimera:
			score = 1160
			if chimera {
				score = 640
			}
		case severedFinger, thunderBeast:
			score = 1130
		case "1321110", "2321007":
			score = 932
		case "1321108":
			score = 580
			if len(d.You.Hand) <= 2 {
				score = 1010
			}
		case "1321005":
			score = 849
		case "1021106":
			score = 736
		case "1321102", "1321113":
			score = 722
		case "2021101":
			if d.You.DeckCount > 0 {
				score = 978
			}
		case "2321006":
			if cheapTargets && sum(d.available) <= 2 {
				score = 730
			}
		case suSparrow:
			if d.You.Discarded > 0 {
				score = 970 + min(3, d.You.Discarded)*85
			}
		case "1011002":
			if corrosionSpells(d.You) >= 3 {
				score = 711
			}
		}
		d.deployContender(moves, c, score)
	}
	// A fast spell can matter immediately. Normally establish cheap attacks
	// and a chain target before learning the eagle to amplify a ready spell.
	castable := 0
	for _, c := range skills {
		if c == nil {
			continue
		}
		o := d.options[c.ID]
		if o.CanCast && !c.Sorcery {
			castable++
		}
		if c.Number == "3321007" && o.CanCast && len(d.You.Hand) <= 1 && d.You.DeckCount > 0 {
			// Source Wind charges for each drawn card inside resolution.
			prepaid := plus(o.UseCost, map[string]int{"气": min(5-len(d.You.Hand), sum(d.available)-sum(o.UseCost))})
			if prepaid["气"] <= o.UseCost["气"] {
				continue
			}
			if _, ok := payment(d.state, d.You.Elements, prepaid); ok {
				moves.add(dawnCast(c, game.DecisionTarget{Type: "none"}, nil, nil), o.UseCost, 651, "源力之风补充手牌")
			} else if d.payable(prepaid) {
				for _, in := range thunderIncomes(d.state, d.options, prepaid) {
					moves.add(in.move, nil, 651, "先为源力之风的抽牌留足大气")
				}
			}
		}
	}
	priority := map[string]int{"3321001": 874, "3321002": 812, "3321005": 762, "3321003": 506, "3321013": 720, "3321101": 760, "3321102": 682}
	if chimera {
		priority["3321002"], priority["3321005"] = 930, 903
	}
	if castable > 0 {
		priority["3321108"] = 830
	}
	if ownTurn(d.state) > 1 && sum(d.available) >= 6 {
		priority["3321110"] = 815
	}
	if len(d.You.Hand) <= 2 && d.You.DeckCount > 0 {
		priority["3321007"] = 646
	}
	if castable == 0 && ownTurn(d.state) > 1 && sum(d.available) >= 4 {
		priority["3321013"], priority["3321101"] = 857, 890
	}
	d.contenderLearn(moves, cycled, priority)
}
