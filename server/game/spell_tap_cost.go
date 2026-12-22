package game

import "fmt"

// SpellTapCostBehavior declares an additional tap payment for spell use,
// including defense and boosts. Eligibility and bonus queries are pure.
type SpellTapCostBehavior interface {
	HasActiveSpellTapCost(*CardInstance) bool
	OptionalSpellTapCost() bool
	SpellTapCostBonus(*EffectContext, *CardInstance) (bonus int, eligible bool)
}

type spellTapCost struct {
	source, target *CardInstance
	bonus          int
}

func (e *Engine) prepareSpellTapCosts(player int, sources []*CardInstance, action ActionMessage, retry func(ActionMessage) error) ([]spellTapCost, bool, error) {
	var tapSources []*CardInstance
	for _, source := range sources {
		if b, ok := cardBehavior(source).(SpellTapCostBehavior); ok && b.HasActiveSpellTapCost(source) {
			tapSources = append(tapSources, source)
		}
	}
	if len(tapSources) == 0 {
		return nil, false, nil
	}
	selected := make(map[string]string)
	if raw, ok := action.Data["consume_ids"].(map[string]any); ok {
		for id, value := range raw {
			selected[id], _ = value.(string)
		}
	}
	if len(tapSources) == 1 && selected[tapSources[0].InstanceID] == "" {
		if id, _ := action.Data["consume_id"].(string); id != "" {
			selected[tapSources[0].InstanceID] = id
		}
	}
	// Older clients sent sacrifice_id for the optional payment or for a lone scroll.
	if legacyID, _ := action.Data["sacrifice_id"].(string); legacyID != "" {
		for _, source := range tapSources {
			if _, chosen := selected[source.InstanceID]; chosen {
				continue
			}
			behavior := cardBehavior(source).(SpellTapCostBehavior)
			if behavior.OptionalSpellTapCost() || (action.Action == "use_item" && len(tapSources) == 1) {
				selected[source.InstanceID] = legacyID
				break
			}
		}
	}
	reserved := map[string]bool{}
	for _, id := range stringsFromAnySlice(anySliceFromData(action.Data, "overexert_ids")) {
		reserved[id] = true
	}
	var plans []spellTapCost
	var missing []*CardInstance
	for _, source := range tapSources {
		behavior := cardBehavior(source).(SpellTapCostBehavior)
		id := selected[source.InstanceID]
		if id == "" {
			if !behavior.OptionalSpellTapCost() {
				missing = append(missing, source)
			}
			continue
		}
		target := e.findCardOnField(e.State.Players[player], id)
		bonus, eligible := behavior.SpellTapCostBonus(e.skillContext(player, source), target)
		if reserved[id] || !eligible {
			return nil, false, fmt.Errorf("%s 的消耗费用需要另选可横置的友方伙伴，不能重复透支或消耗同一张牌", source.Card.Name)
		}
		reserved[id] = true
		plans = append(plans, spellTapCost{source, target, bonus})
	}
	if len(missing) > 0 {
		source := missing[0]
		behavior := cardBehavior(source).(SpellTapCostBehavior)
		var candidates []map[string]any
		for _, target := range e.getAllFieldCards(e.State.Players[player]) {
			if _, eligible := behavior.SpellTapCostBonus(e.skillContext(player, source), target); !reserved[target.InstanceID] && eligible {
				candidates = append(candidates, candidateInfo(target, "unit", "own"))
			}
		}
		if len(candidates) < len(missing) {
			return nil, false, fmt.Errorf("%s 没有足够的伙伴支付消耗费用", source.Card.Name)
		}
		e.SetPendingActionWithError(player, "spell_tap_cost", source.Card.Name+":选择要消耗的友方伙伴（保留在场）", candidates, 1, 1, nil, false,
			func(ids []string, _ map[string]any) error {
				data := cloneExtraData(action.Data)
				choices := make(map[string]any)
				for id, target := range selected {
					if target != "" {
						choices[id] = target
					}
				}
				choices[source.InstanceID] = firstSelected(ids)
				data["consume_ids"] = choices
				return retry(ActionMessage{Action: action.Action, Data: data})
			})
		return nil, true, nil
	}
	return plans, false, nil
}

// Commit all validated tap payments without emitting events or running effects.
// Grant bonuses only after the whole batch has been turned horizontal.
func (e *Engine) commitSpellTapCosts(plans []spellTapCost) {
	for _, plan := range plans {
		plan.target.IsHorizontal = true
	}
	for _, plan := range plans {
		plan.source.spellChoicePowerBonus = plan.bonus
	}
}

func (e *Engine) resolveSpellTapCosts(player int, plans []spellTapCost, after func()) {
	if len(plans) == 0 {
		after()
		return
	}
	steps := make([]func(), 0, len(plans)+1)
	for _, plan := range plans {
		steps = append(steps, func() {
			e.resolveConsumedCardForEffect(player, plan.target, nil, plan.source.Card.Number)
		})
	}
	steps = append(steps, after)
	e.runResolution("spell tap payment", steps...)
}
