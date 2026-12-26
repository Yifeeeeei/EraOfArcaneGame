package game

import "fmt"

// PlanningDecider is the seat that has to act now, or -1.
func (e *Engine) PlanningDecider() int { return e.decisionPlayer() }

// PlanningSignature identifies a play regardless of how it is paid for.
func (e *Engine) PlanningSignature(m PlanningMove) string {
	if len(m.Steps) == 0 {
		return ""
	}
	last := m.Steps[len(m.Steps)-1]
	d := last.Data
	out := last.Action
	for _, k := range []string{"instance_id", "attacker_id", "ability_type", "col", "row", "target_type", "target_col", "target_row", "target_id",
		"replace_id", "boost_ids", "skill_ids", "scroll_ids", "selected", "devour_ids"} {
		v, ok := d[k]
		if s := fmt.Sprint(v); ok && s != "" && s != "[]" && s != "<nil>" {
			out += "|" + k + "=" + s
		}
	}
	// The same spot on one's own board is another target.
	if _, own := d["target_owner"]; own && d["target_col"] != nil && !e.planningAimsAtEnemy(d) {
		out += "|own"
	}
	return out
}

// planningAimsAtEnemy tells whose board a target is on, for the player deciding now.
func (e *Engine) planningAimsAtEnemy(d map[string]any) bool {
	if _, ok := d["target_owner"]; !ok {
		return true
	}
	return intFromData(d, "target_owner", -1) != e.decisionPlayer()
}
