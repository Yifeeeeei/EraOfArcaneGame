package bot

import "eraofarcane/game"

// The next relevant action matters more than the printed number of marks.
// In particular, a spent unit is already unavailable until its own end step.
func spellStatusLoss(unit *card, hit game.DecisionImpact, canOverexert bool) int {
	if unit == nil {
		return 0
	}
	load := sum(unit.Gain)
	value := 0
	if hit.Stun > 0 && unit.Statuses[game.StatusStun] == 0 && !unit.Horizontal {
		value += 9 * min(5, load)
		if canOverexert {
			value += 2 * min(5, load)
		}
		value += 5 * min(3, max(0, unit.Attack))
	}
	if hit.Freeze > 0 && unit.Statuses[game.StatusFreeze] == 0 {
		frozen := 4*min(5, load) + 3*min(3, max(0, unit.Attack))
		if unit.Horizontal {
			frozen *= 2
		}
		value = max(value, frozen)
	}
	if hit.Petrify > 0 && unit.Statuses[game.StatusPetrify] == 0 && (unit.Aura || unit.HasPerTurn || unit.HasPrayer) {
		value += 18
	}
	return value + 10*hit.LoadLoss
}

func incomingSpellThreat(s state, opts map[string]game.DecisionCard) (score int, lethal bool) {
	var extra map[string]int
	if s.You.refined {
		extra, score = hitExtras(s, opts)
	}
	for _, unit := range s.You.units() {
		hit := opts[unit.ID].Incoming
		if hit == nil {
			continue
		}
		damage := hit.Damage + hit.EffectDamage + extra[unit.ID]
		nextDamage := damage + hit.Burn
		remaining := unit.Life - nextDamage - unit.Statuses[game.StatusBurn]
		score += spellStatusLoss(unit, *hit, opts[unit.ID].CanOverexert)
		if unit.Type == "人物" {
			switch {
			case hit.Destroyed || nextDamage > 0 && remaining <= 0:
				lethal = true
				score += 150
			case damage >= 2 && remaining <= 2 || damage >= 3:
				score += 70
			case hit.EffectDamage > 0:
				score += 13 * hit.EffectDamage
			case nextDamage >= 2:
				score += 23
			}
		} else if hit.Destroyed || nextDamage > 0 && remaining <= 0 {
			score += 12 + 13*sum(unit.Gain)
			if unit.Aura || unit.HasPrayer || unit.Number == dawnSunwheel && !unit.UltimateUsed {
				score += 24
			}
		} else if hit.EffectDamage > 0 {
			score += 9 * hit.EffectDamage
		}
	}
	return score, lethal
}
