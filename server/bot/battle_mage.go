package bot

import "eraofarcane/game"

// 炎者: twice a game, once a turn, a fire spell that hits may deal one more
// damage for one fire. Attacks count on it and keep that fire back.
const (
	yanHero    = "4111103"
	yanCounter = "战狂 炎者标记物"
	yanPrompt  = "battle_mage_yan_damage"
)

// yanWorth is the least gain that is worth one of the two uses.
const yanWorth = 25

func (s state) yanReady() bool {
	h := s.You.Hero
	return h != nil && h.Number == yanHero && h.Statuses[yanCounter] > 0 && h.Used == 0
}

// yanGain is what one more damage on this unit brings after a hit of n.
func (p *Policy) yanGain(d dawnPosition, u *card, n int) (gain int, lethal bool) {
	if u == nil || u.Life <= n {
		return 0, false
	}
	if u.Type == "人物" {
		if u.Life == n+1 {
			return 1000, true
		}
		if d.defenseless() { // every point counts, so look a turn ahead
			if next := d.yanNext(u); u.Life-n-1 <= next && u.Life-n > next {
				return 90, false
			}
			return max(yanWorth+5, p.gw(22)), false
		}
		if u.Life-n-1 <= 2 {
			return p.gw(24), false
		}
		return p.gw(22), false
	}
	if u.Life == n+1 {
		before, after := 0, 22+17*sum(u.Gain)+6*u.Attack
		if n > 0 {
			before = min(12, 5*n)
		}
		if u.Aura || len(u.Bound) > 0 {
			after += 30
		}
		return after - before, false
	}
	return 3, false
}

// defenseless tells that the opponent knows attack spells and may defend with
// none of them, as after "断指" or with 断绝之刃.
func (s state) defenseless() bool {
	known := false
	for _, c := range s.Opponent.spells() {
		if c == nil || c.Sorcery {
			continue
		}
		if c.CanDefend {
			return false
		}
		known = known || !c.Horizontal
	}
	return known
}

// yanNext is the most one learned fire spell takes from this hero next turn,
// with the second use of the extra damage.
func (s state) yanNext(hero *card) int {
	best := 0
	for _, c := range s.You.Skills {
		if c != nil && c.Category == "火" && !c.Sorcery && !c.DefenseOnly && (c.Pierce || hero.Position != nil && hero.Position.Row <= s.Opponent.front()) {
			best = max(best, c.PrintedAttack)
		}
	}
	if best > 0 && s.You.Hero != nil && s.You.Hero.Statuses[yanCounter] > 1 {
		best++
	}
	return best
}

// yanBonus adds the best use of the extra damage to an attack's value. The
// second result tells whether one fire has to be kept for it.
func (p *Policy) yanBonus(d dawnPosition, c *card, t game.DecisionTarget, v dawnDamageValue) (dawnDamageValue, bool) {
	if c.Category != "火" || !d.yanReady() || !d.payable(plus(t.Cost, map[string]int{"火": 1})) {
		return v, false
	}
	best, lethal := 0, false
	for _, hit := range t.Impacts {
		gain, kills := p.yanGain(d, d.Opponent.find(hit.InstanceID), hit.Damage)
		best, lethal = max(best, gain), lethal || kills
	}
	if best <= yanWorth {
		return v, false
	}
	v.points += best - yanWorth
	v.lethal = v.lethal || lethal
	return v, true
}

// yanChoice answers the hero's own prompt: the spell's damage is already dealt.
func (p *Policy) yanChoice(s state) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != yanPrompt || !p.generic() && p.plan == nil {
		return Decision{}, false
	}
	d := dawnPosition{state: s}
	best, pick := yanWorth, ""
	for _, c := range pa.Candidates {
		id := text(c["instance_id"])
		if gain, _ := p.yanGain(d, s.Opponent.find(id), 0); gain > best {
			best, pick = gain, id
		}
	}
	data := map[string]any{"selected": []string{}, "decision_id": pa.ID}
	reason := "留着追加伤害"
	if pick != "" {
		if pay, ok := payment(s, s.You.Elements, pa.Cost); ok {
			data["selected"], data["payment"], reason = []string{pick}, pay, "追加1点伤害"
		}
	}
	move := action("resolve_action", data)
	return Decision{move, reason}, !p.blocked[Fingerprint(move)]
}
