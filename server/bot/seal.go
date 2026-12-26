package bot

import "eraofarcane/game"

// 封印卷轴 and 奥术封印 stop one enemy spell through its owner's next turn.
// Against a deck with one great spell, 破晓 above all, that is a turn gained,
// provided the right spell is chosen.
const (
	sealScroll = "2021010"
	sealSpell  = "3021108"
)

// menace ranks an enemy spell by the harm it can do on its next turn.
func menace(c *card) int {
	if c == nil || c.Sorcery || c.DefenseOnly || c.Statuses[game.StatusSeal] > 0 {
		return 0
	}
	return 10*max(0, c.Attack, c.PrintedAttack) + 3*max(c.AttackPower, c.Power)
}

func (s state) menaces() (top *card, rest int) {
	for _, c := range s.Opponent.Skills {
		if top == nil || menace(c) > menace(top) {
			if top != nil {
				rest = max(rest, menace(top))
			}
			top = c
		} else {
			rest = max(rest, menace(c))
		}
	}
	return
}

// sealing is what a seal is worth now: much when one spell stands out.
func (p *Policy) sealing(c *card, s state) int {
	if c.Number != sealScroll && c.Number != sealSpell {
		return 0
	}
	top, rest := s.menaces()
	if top == nil || menace(top) < 35 {
		return -250
	}
	return 120 + 4*min(60, menace(top)-rest)
}

func (p *Policy) sealChoice(s state) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != "sealing_scroll" && pa.Type != "arcane_seal_skill" || p.plan == nil && !p.generic() {
		return Decision{}, false
	}
	var best *card
	for _, x := range pa.Candidates {
		if c := s.Opponent.find(text(x["instance_id"])); c != nil && (best == nil || menace(c) > menace(best)) {
			best = c
		}
	}
	if best == nil {
		return Decision{}, false
	}
	move := action("resolve_action", map[string]any{"selected": []string{best.ID}, "decision_id": pa.ID, "payment": map[string]int{}})
	return Decision{move, "封印最危险的" + best.Name}, !p.blocked[Fingerprint(move)]
}
