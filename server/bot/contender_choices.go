package bot

import (
	"eraofarcane/game"
	"sort"
)

func (p *Policy) contenderChoice(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	pa := s.Pending
	if !p.isContender() || pa == nil {
		return Decision{}, false
	}
	if p.profile == BigEarthProfileID {
		switch pa.Type {
		case "growth_potion_reset", "sturdy_scroll_target", "forest_insight_shuffle_hand", "discard", "discard_hand":
		default:
			return p.corrosionChoice(s, opts)
		}
	}
	ranks := map[string]int{}
	var ids []string
	count := pa.Min
	for _, raw := range pa.Candidates {
		id := text(raw["instance_id"])
		if id == "" || raw["can_select"] == false {
			continue
		}
		c := s.You.find(id)
		score := 0
		switch pa.Type {
		case "divine_fire_rider_spell_bonus":
			if id == "attack" {
				score = 1
			}
		case "speckled_sparrow_discard_summon":
			score = 2 - number(asMap(raw["position"])["row"])
			count = 1
		case "su_damage_enemy", "sparrow_silverleaf_entry_damage":
			target := s.Opponent.find(id)
			if target == nil {
				continue
			}
			amount := 1
			if pa.Type == "su_damage_enemy" {
				score = airSingleHit(target)
				if target.Type == "人物" && target.Position != nil && target.Life <= 3 && dawnFind(s.You.Hand, suSparrow) != nil && s.Opponent.front() == target.Position.Row {
					score = 1000
				}
				break
			}
			if pa.Type == "sparrow_silverleaf_entry_damage" {
				amount = min(3, s.You.Discarded)
			}
			if target.Type == "人物" {
				score = 85
			}
			if target.Life <= amount {
				score += 50 + sum(target.Gain)*22
				if target.Type == "人物" {
					score += 1000
				}
			}
		default:
			if c == nil {
				continue
			}
			switch pa.Type {
			case "bottled_lightning_stun":
				score = -30 * sum(c.Gain)
				if c.Horizontal {
					score += 30
				}
				if c.Type == "人物" {
					score -= 500
				}
			case "su_discard_air", "discard_any", "lost_silverleaf_discard":
				score = airDiscardPriority(s, c)
				if pa.Type == "su_discard_air" && c.Number == suSparrow {
					score -= 500
				}
				if pa.Type == "discard_any" && score > stormPlan.w(29) {
					count++
				}
			case "goshawk_air_skill_buff":
				if !c.Horizontal {
					score = 80
				}
				if c.Number == "3321001" || c.Number == "3321102" {
					score += 55
				}
				if c.Pierce {
					score += 25
				}
			case "primal_divine_flame_exile":
				if c.Attack > c.PrintedAttack && !c.Sorcery {
					continue
				}
				switch c.Number {
				case "3121103":
					score = 100
				case "3121012":
					score = 92
				case "3121004", "3121003":
					score = 37
				case firePassion:
					if s.You.DeckCount > 0 {
						continue
					}
					score = 60
				default:
					continue
				}
				count = 1
			case "offering_torch_exile":
				score = fireDonor(c)
			case "offering_torch_buff":
				score = fireRecipient(c)
			case "reset_skill":
				score = fireRecipient(c) + c.Attack*65
				if c.DefenseOnly || c.Sorcery {
					score -= 250
				}
			case "sturdy_scroll_target":
				score = sum(c.Gain)
				if c.Type == "人物" {
					score += 60
				}
			case "growth_potion_reset":
				if !c.Horizontal || !corrosionResettable(c) {
					continue
				}
				score = sum(c.Gain)
			case "forest_insight_shuffle_hand", "discard", "discard_hand":
				switch p.profile {
				case BigEarthProfileID:
					score = -sum(c.Gain) * 10
					switch c.Number {
					case corGem, corDeer, corCommunion, corMerchant:
						score -= 50
					case "1011003":
						score += 15
					}
				case AirAggroProfileID:
					score = airDiscardPriority(s, c)
				default:
					return Decision{}, false
				}
			default:
				return Decision{}, false
			}
		}
		ranks[id] = score
		ids = append(ids, id)
	}
	count = min(count, min(pa.Max, len(ids)))
	if count < pa.Min || len(ids) == 0 {
		return Decision{}, false
	}
	sort.SliceStable(ids, func(i, j int) bool { return ranks[ids[i]] > ranks[ids[j]] })
	data := map[string]any{"decision_id": pa.ID, "selected": ids[:count]}
	if count > 0 && sum(pa.Cost) > 0 {
		pay, ok := payment(s, s.You.Elements, pa.Cost)
		if !ok {
			return Decision{}, false
		}
		data["payment"] = pay
	}
	move := action("resolve_action", data)
	return Decision{move, "处理" + pa.Type}, !p.blocked[Fingerprint(move)]
}
