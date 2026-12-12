package bot

import "sort"

// The engine supplies contribution amounts for each whole material. In
// particular, a life requirement uses the current life, not the printed load.
func (p *Policy) chooseEntryDevour(pa *pending) Decision {
	requirement := elements(pa.Context["devour_requirement"])
	required := sum(requirement)
	needsSpace := pa.Context["entry_needs_position"] == true
	type material struct {
		id     string
		opens  bool
		amount int
	}
	var materials []material
	seen := map[string]bool{}
	for _, c := range pa.Candidates {
		id := text(c["instance_id"])
		if id == "" || seen[id] || c["can_select"] == false {
			continue
		}
		amount := 0
		contribution := elements(c["devour_contribution"])
		for key, needed := range requirement {
			if needed > 0 {
				amount += contribution[key]
			}
		}
		if required > 0 && amount <= 0 {
			continue
		}
		seen[id] = true
		materials = append(materials, material{id, c["entry_opens_position"] == true, amount})
	}
	// Current numeric devours each require a single attribute. For each
	// possible opening material, take the largest remaining contributions
	// first to minimize the number of sacrificed cards.
	sort.SliceStable(materials, func(i, j int) bool { return materials[i].amount > materials[j].amount })
	bestCount, bestAmount := len(materials)+1, 0
	bestOpens := false
	var best Decision
	for i, first := range materials {
		if needsSpace && !first.opens {
			continue
		}
		selected := []string{first.id}
		paid, opens := first.amount, first.opens
		for j, candidate := range materials {
			if len(selected) >= pa.Max || len(selected) >= pa.Min && paid >= required {
				break
			}
			if i != j {
				selected = append(selected, candidate.id)
				paid += candidate.amount
				opens = opens || candidate.opens
			}
		}
		count := len(selected)
		if count < pa.Min || count > pa.Max || paid < required || count > bestCount {
			continue
		}
		if count == bestCount && (bestOpens && !opens || opens == bestOpens && paid >= bestAmount) {
			continue
		}
		move := action("resolve_action", map[string]any{"selected": selected, "decision_id": pa.ID})
		if !p.blocked[Fingerprint(move)] {
			best = Decision{move, "满足吞噬条件并为入场伙伴留出位置"}
			bestCount, bestAmount, bestOpens = count, paid, opens
		}
	}
	return best
}
