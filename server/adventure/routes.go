package adventure

import (
	"math/rand/v2"
	"slices"

	"eraofarcane/adventure/content"
	"eraofarcane/cards"
)

// Existing journals without a variant continue along their original six
// stops. A fresh departure adopts the current map for that volume.
func (r *Run) nextLocations() []string {
	j := content.Volume(r.Journey).Journey
	remaining := func(ids []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(r.Route, id) })
	}
	switch r.Variant {
	case "siege":
		switch len(r.Route) {
		case 1, 2:
			return remaining(j.Districts)
		case 3:
			return []string{"c_bell"}
		}
	case "banquet":
		switch r.Node {
		case "m_feast", "m_mirror", "m_pines":
			return append(remaining(j.Detours), "m_grave")
		case "m_grave":
			return []string{"m_cup"}
		case "m_cup":
			return nil
		}
	}
	if len(r.Route) >= len(j.Path) {
		return nil
	}
	return slices.Clone(j.Path[len(r.Route)])
}

func (r *Run) atDecision() bool {
	if r.Variant == "siege" {
		return r.Node == "c_bell"
	}
	return len(r.Route) == 3
}

// Odd tiers are the three pack groups, even tiers the two relic pools.
func (r *Run) rewardTier() int {
	switch r.Variant {
	case "siege":
		if len(r.Route) == 3 {
			return 4
		}
		if len(r.Route) == 4 {
			return 3
		}
	case "banquet":
		switch r.Node {
		case "m_grave":
			return 5
		case "m_mirror", "m_pines":
			return 4
		}
	}
	return len(r.Route)
}

// Resolve the draw on victory, before the save is published. The original
// number order is irrelevant to the odds. Main cards and skills draw from
// separate urns without replacement so each pack is always playable.
func (r *Run) dealPack(p content.Pack) []string {
	var fixed, loose [2][]string
	for _, num := range p.Cards {
		i := 0
		if cards.PlayableCardDB[num].IsSkill() {
			i = 1
		}
		if slices.Contains(p.Guaranteed, num) {
			fixed[i] = append(fixed[i], num)
		} else {
			loose[i] = append(loose[i], num)
		}
	}
	result := make([]string, 0, 6)
	for i, count := range []int{4, 2} {
		options := loose[i]
		rand.Shuffle(len(options), func(x, y int) { options[x], options[y] = options[y], options[x] })
		// Only one copy of a skill can be equipped. Keep core cards fixed,
		// but prefer a new skill for the random slot when possible.
		if i == 1 {
			owned := func(n string) bool { return slices.Contains(r.Skills, n) || slices.Contains(r.Bag, n) }
			slices.SortStableFunc(options, func(a, b string) int {
				if owned(a) == owned(b) {
					return 0
				}
				if owned(a) {
					return 1
				}
				return -1
			})
		}
		result = append(result, fixed[i]...)
		result = append(result, options[:count-len(fixed[i])]...)
	}
	return result
}

// The oldest journals received only the two main cards and the first
// skill. Preserve their rewards and add three cards, even after camp swaps.
// Reinforce now tops up with a neutral card the light deck can cast.
var legacyTopUps = map[string][]string{
	"march":     {"1521103", "2521112", "3021001"},
	"heal":      {"1521102", "2521106", "3021002"},
	"pursuit":   {"1021015", "2021012", "3521104"},
	"dawn":      {"1521104", "2521005", "3021012"},
	"star":      {"1511102", "2521111", "3021108"},
	"pegasus":   {"2521014", "1521102", "3021003"},
	"cleanse":   {"1021109", "2521109", "3021105"},
	"reinforce": {"2521110", "1021006", "3021101"},
	"tome":      {"2021112", "1521013", "3021004"},
}
