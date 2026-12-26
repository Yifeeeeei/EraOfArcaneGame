package bot

// Fire decks can deal six damage from an ordinary board: one spell scroll with
// pierce and a few bonuses. One more life on the hero then beats one on a
// companion.
func (p *Policy) lifeChoice(s state) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != "life_flower_buff" && pa.Type != "lone_star_guardian_life" || s.You.Hero == nil || s.Opponent.Hero == nil {
		return Decision{}, false
	}
	if s.Opponent.Hero.Category != "火" {
		return Decision{}, false
	}
	for _, c := range pa.Candidates {
		if text(c["instance_id"]) == s.You.Hero.ID && c["can_select"] != false {
			return Decision{action("resolve_action", map[string]any{"selected": []string{s.You.Hero.ID}, "decision_id": pa.ID}), "对火先保住人物"}, true
		}
	}
	return Decision{}, false
}
