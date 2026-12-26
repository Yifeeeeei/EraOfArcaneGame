package bot

import "eraofarcane/game"

// heartChoice keeps 冰霜之心 for a hit worth stopping. The fallback sacrificed
// it even to a spell without damage.
func (p *Policy) heartChoice(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != "frost_heart_sacrifice" || len(pa.Candidates) == 0 || p.profile == DreamWaterProfileID {
		return Decision{}, false
	}
	selected, reason := []string{}, "这一下不值得献祭冰霜之心"
	damage := 0 // all the heart can stop
	for _, u := range s.You.units() {
		if hit := opts[u.ID].Incoming; hit != nil {
			damage += hit.Damage
		}
	}
	if threat, lethal := incomingSpellThreat(s, opts); damage > 0 && (lethal || threat >= 20) {
		selected, reason = []string{text(pa.Candidates[0]["instance_id"])}, "冰霜之心抵消这次伤害"
	}
	move := action("resolve_action", map[string]any{"selected": selected, "decision_id": pa.ID})
	return Decision{move, reason}, !p.blocked[Fingerprint(move)]
}
