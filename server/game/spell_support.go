package game

import "fmt"

// A support choice reads a companion's stats without consuming it. The same
// companion may support several scrolls. Snapshot each bonus before payment.
type SpellSupportBehavior interface {
	HasActiveSpellSupport(*CardInstance) bool
	SpellSupportPower(*EffectContext, *CardInstance) int
}

type spellSupport struct {
	source *CardInstance
	power  int
}

type spellSupports []spellSupport

// A legality query must never reserve the companion, choose it for the player,
// or cache its contribution. Preparation checks the actual choice again.
func (e *Engine) validateSpellSupport(player int, source *CardInstance) error {
	b, ok := cardBehavior(source).(SpellSupportBehavior)
	if !ok || !b.HasActiveSpellSupport(source) {
		return nil
	}
	ctx := e.skillContext(player, source)
	for _, unit := range e.getAllFieldCards(e.State.Players[player]) {
		if b.SpellSupportPower(ctx, unit) > 0 {
			return nil
		}
	}
	return fmt.Errorf("%s 没有符合条件的己方伙伴", source.Card.Name)
}

func (s spellSupports) commit() {
	for _, plan := range s {
		plan.source.spellChoicePowerBonus = plan.power
	}
}

func (e *Engine) prepareSpellSupports(player int, sources []*CardInstance, action ActionMessage, retry func(ActionMessage) error) (spellSupports, bool, error) {
	choices, _ := action.Data["support_ids"].(map[string]any)
	var plans spellSupports
	for _, source := range sources {
		b, ok := cardBehavior(source).(SpellSupportBehavior)
		if !ok || !b.HasActiveSpellSupport(source) {
			continue
		}
		ctx := e.skillContext(player, source)
		id, _ := choices[source.InstanceID].(string)
		if id == "" && source.InstanceID == action.Data["instance_id"] {
			// Existing clients submit the main attack scroll's choice directly.
			id, _ = action.Data["support_id"].(string)
		}
		if id != "" {
			unit, zone := e.findFriendlyCandidate(player, id)
			power := b.SpellSupportPower(ctx, unit)
			if zone != "unit" || power <= 0 {
				return nil, false, fmt.Errorf("%s 需要选择符合条件的己方伙伴", source.Card.Name)
			}
			plans = append(plans, spellSupport{source, power})
			continue
		}
		var candidates []map[string]any
		for _, unit := range e.getAllFieldCards(e.State.Players[player]) {
			if power := b.SpellSupportPower(ctx, unit); power > 0 {
				option := candidateInfo(unit, "unit", "own")
				option["name"] = fmt.Sprintf("%s（+%d 威）", unit.Card.Name, power)
				candidates = append(candidates, option)
			}
		}
		if len(candidates) == 0 {
			return nil, false, fmt.Errorf("%s 没有符合条件的己方伙伴", source.Card.Name)
		}
		e.SetPendingActionWithError(player, "spell_support", source.Card.Name+" · 选择提供威力的伙伴", candidates, 1, 1, nil, false,
			func(ids []string, _ map[string]any) error {
				data := cloneExtraData(action.Data)
				selected := cloneExtraData(choices)
				selected[source.InstanceID] = firstSelected(ids)
				data["support_ids"] = selected
				return retry(ActionMessage{Action: action.Action, Data: data})
			})
		return nil, true, nil
	}
	return plans, false, nil
}
