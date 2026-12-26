package bot

import (
	"eraofarcane/game"
	"slices"
	"sort"
)

// defensePrice is what a defence costs beyond its payment. A spell spent on
// defence stays spent through its owner's next turn, so a plan may charge
// Sword for each point of attack the blocks take from the next attack.
func (p *Policy) defensePrice(s state, main *card, boosts []string) int {
	if !p.refined {
		return 0
	}
	price := -guardEffect[main.Number]
	if p.plan == nil || p.plan.Sword == 0 {
		return price
	}
	for _, c := range s.You.Skills {
		if c == nil || c.Horizontal || c.Sorcery || c.DefenseOnly || c.PrintedAttack <= 0 {
			continue
		}
		if c.ID == main.ID || slices.Contains(boosts, c.ID) {
			price += p.plan.Sword * c.PrintedAttack
		}
	}
	return price
}

// drive is the attack to make instead of ending the turn, if the plan asks for
// it. Our spells and load are upright again at once, but what the opponent
// blocks with stays tapped through its own turn.
func (p *Policy) drive(s state, opts map[string]game.DecisionCard, attacks dawnMoves) (Decision, bool) {
	if p.plan == nil || !p.plan.Drive || p.steps >= 60 {
		return Decision{}, false
	}
	sort.SliceStable(attacks, func(i, j int) bool { return attacks[i].score > attacks[j].score })
	for _, m := range attacks {
		if p.blocked[Fingerprint(m.move)] {
			continue
		}
		if move, ok := p.fund(s, opts, m.move, m.cost); ok {
			return Decision{move, m.reason}, true
		}
	}
	return Decision{}, false
}
