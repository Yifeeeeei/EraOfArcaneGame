package bot

import "eraofarcane/game"

// hitExtras is what a fire spell brings its caster beyond its own damage once
// it hits: 炎者 pays one fire for one more damage to one of the units, and
// 烈焰闪 returns three fire, which pays for that too.
func hitExtras(s state, opts map[string]game.DecisionCard) (extra map[string]int, refund int) {
	if s.Spell == nil || s.Spell.Skill == nil || s.Opponent.Hero == nil {
		return nil, 0
	}
	flash := s.Spell.Skill.Number == "3121109"
	hits := 0
	best, pick := 0, ""
	for _, u := range s.You.units() {
		hit := opts[u.ID].Incoming
		if hit == nil {
			continue
		}
		hits++
		left := u.Life - hit.Damage - hit.EffectDamage
		worth := 1
		switch {
		case hit.Destroyed || left <= 0:
			continue
		case u.Type == "人物" && left == 1:
			worth = 1000
		case left == 1:
			worth = 20 + 10*sum(u.Gain)
		case u.Type == "人物":
			worth = 15
		}
		if worth > best {
			best, pick = worth, u.ID
		}
	}
	if flash && hits > 0 {
		refund = 12
	}
	h := s.Opponent.Hero
	if pick != "" && h.Number == yanHero && h.Statuses[yanCounter] > 0 && h.Used == 0 && s.Spell.Skill.Category == "火" &&
		(flash || s.Opponent.Elements["火"] > 0) {
		extra = map[string]int{pick: 1}
	}
	return extra, refund
}
