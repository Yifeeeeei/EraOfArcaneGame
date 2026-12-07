package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card3621111DarkTornado struct{ AlwaysActive }

func (Card3621111DarkTornado) ID() string    { return "3621111" }
func (Card3621111DarkTornado) Name() string  { return "暗龙卷" }
func (Card3621111DarkTornado) Cooldown() int { return 1 }

func (Card3621111DarkTornado) SpellSacrificeElement() string { return model.ElementShadow }

func (Card3621111DarkTornado) HasActiveSkillUseCommitted(*CardInstance) bool { return true }

func (Card3621111DarkTornado) OnSkillUseCommitted(ctx *EffectContext) {
	source := physicalSpellSource(ctx.Source)
	if source.Statuses[StatusCooldown] == 0 && !ctx.Engine.shouldSkipCooldown(ctx.Engine.State.Players[ctx.PlayerID], source) {
		ctx.Engine.ApplyKeywordOnSkillUse(source)
	}
}

func (Card3621111DarkTornado) ModifySkillContribution(ctx *EffectContext, stats *SpellStats) {
	stats.DamageBonus += ctx.Source.spellSacrificeAttack
	stats.PowerBonus += ctx.Source.spellSacrificePower
}

func (Card3621111DarkTornado) ClearSkillUseState(skill *CardInstance) {
	skill.spellSacrificeAttack = 0
	skill.spellSacrificePower = 0
}

type SpellSacrificeBehavior interface {
	SpellSacrificeElement() string
}

type spellSacrifice struct {
	spell, target *CardInstance
	attack, power int
}

// Validates the sacrifices for the entire cast before any spell pays elements.
func (e *Engine) prepareSpellSacrifices(playerID int, sources []*CardInstance, reserved []*CardInstance, action ActionMessage, retry func(ActionMessage) error) ([]spellSacrifice, bool, error) {
	var plans []spellSacrifice
	choices, _ := action.Data["spell_sacrifices"].(map[string]any)
	used := skillIDSet(reserved)
	for _, spell := range sources {
		behavior, ok := cardBehavior(spell).(SpellSacrificeBehavior)
		if !ok {
			continue
		}
		element := behavior.SpellSacrificeElement()
		targetAllowed := func(unit *CardInstance) bool {
			return unit != nil && unit.Card.IsCompanion() && unit.Card.Category == element && !used[unit.InstanceID]
		}
		choice, _ := choices[spell.InstanceID].(map[string]any)
		targetID, _ := choice["target"].(string)
		target := e.findUnitOnGrid(e.State.Players[playerID], targetID)
		if targetID != "" && !targetAllowed(target) {
			return nil, false, fmt.Errorf("%s的献祭目标无效", spell.Card.Name)
		}
		if target == nil {
			var candidates []map[string]any
			for _, unit := range e.getAllFieldCards(e.State.Players[playerID]) {
				if targetAllowed(unit) {
					candidates = append(candidates, candidateInfo(unit, "unit", "own"))
				}
			}
			if len(candidates) == 0 {
				return nil, false, fmt.Errorf("%s需要献祭1个暗影伙伴", spell.Card.Name)
			}
			e.SetPendingActionWithError(playerID, "spell_sacrifice_target", spell.Card.Name+":选择1个暗影伙伴献祭", candidates, 1, 1, nil, false, func(selected []string, _ map[string]any) error {
				id := firstSelected(selected)
				unit := e.findUnitOnGrid(e.State.Players[playerID], id)
				if !targetAllowed(unit) {
					return fmt.Errorf("献祭目标已不可用")
				}
				load := max(e.effectiveElementsGain(unit)[element], 0)
				if load == 0 {
					return retry(withSpellSacrifice(action, spell.InstanceID, id, 0))
				}
				options := []map[string]any{
					{"instance_id": "attack", "name": "+1 攻", "zone": "choice"},
					{"instance_id": "power", "name": "+2 威", "zone": "choice"},
				}
				pending := e.setPendingActionWithOptions(playerID, "spell_sacrifice_bonus",
					fmt.Sprintf("%s:分配%d点暗负载", spell.Card.Name, load), options, 1, min(2, load), nil, false, nil, nil,
					func(allocation []string, _ map[string]any) error {
						attack := 0
						if len(allocation) != load {
							return fmt.Errorf("必须分配全部%d点暗负载", load)
						}
						for _, option := range allocation {
							if option == "attack" {
								attack++
							}
						}
						return retry(withSpellSacrifice(action, spell.InstanceID, id, attack))
					}, nil, nil)
				pending.AllocationTotal = load
				return nil
			})
			return nil, true, nil
		}
		load := max(e.effectiveElementsGain(target)[element], 0)
		attack, _ := intFromAny(choice["attack"])
		if attack < 0 || attack > load {
			return nil, false, fmt.Errorf("%s的负载分配无效", spell.Card.Name)
		}
		used[targetID] = true
		plans = append(plans, spellSacrifice{spell: spell, target: target, attack: attack, power: (load - attack) * 2})
	}
	return plans, false, nil
}

func withSpellSacrifice(action ActionMessage, spellID, targetID string, attack int) ActionMessage {
	data := copyActionData(action)
	choices := make(map[string]any)
	if existing, ok := data["spell_sacrifices"].(map[string]any); ok {
		for id, value := range existing {
			choices[id] = value
		}
	}
	choices[spellID] = map[string]any{"target": targetID, "attack": attack}
	data["spell_sacrifices"] = choices
	action.Data = data
	return action
}

func (e *Engine) commitSpellSacrifices(playerID int, plans []spellSacrifice) {
	if len(plans) == 0 {
		return
	}
	e.beginResolution()
	defer e.endResolution()
	for _, plan := range plans {
		plan.spell.spellSacrificeAttack = plan.attack
		plan.spell.spellSacrificePower = plan.power
		e.destroyUnitWithCause(plan.target, playerID, DeathCauseSacrifice)
	}
}
