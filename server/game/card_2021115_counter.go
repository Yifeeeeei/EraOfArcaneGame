package game

import "slices"

type Card2021115InfusionRuneE struct{ AlwaysActive }

func (Card2021115InfusionRuneE) ID() string   { return "2021115" }
func (Card2021115InfusionRuneE) Name() string { return "注能符文E型" }

func (Card2021115InfusionRuneE) CounterTriggers() []EffectTrigger {
	return []EffectTrigger{TriggerOnDefend}
}

func (b Card2021115InfusionRuneE) CanTriggerCounter(ctx *CounterContext) bool {
	return ctx.Event.Trigger == TriggerOnDefend && ctx.Source.OwnerID == ctx.Event.DefenderID &&
		len(b.resettableMainSpells(ctx.Engine, ctx.Source, ctx.Event.DefenseSkills)) > 0
}

func (b Card2021115InfusionRuneE) MatchesSpellBattle(ctx *EffectContext) bool {
	return len(b.resettableMainSpells(ctx.Engine, ctx.Source, spellInstancesFromData(ctx.ExtraData, "defense_skills"))) > 0
}

func (b Card2021115InfusionRuneE) OnDefend(ctx *EffectContext) error {
	e := ctx.Engine
	targets := b.resettableMainSpells(e, ctx.Source, spellInstancesFromData(ctx.ExtraData, "defense_skills"))
	if len(targets) == 0 {
		return nil
	}
	reset := func(skill *CardInstance) {
		if !e.canResetCard(skill) || !e.cardStillOnField(skill) {
			return
		}
		e.resetCard(skill)
		e.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
			Type:             TempModCurrentTurnSkillCostZero,
			SourceCardNumber: ctx.Source.Card.Number,
			SourceName:       ctx.Source.Card.Name,
			TargetInstanceID: skill.InstanceID,
			ExpiresAtOrdinal: e.turnOrdinal(),
			RemainingUses:    -1,
			targetVisit:      fieldVisit(skill),
		})
	}
	if len(targets) == 1 {
		reset(targets[0])
		return nil
	}
	candidates := make([]map[string]any, 0, len(targets))
	for _, target := range targets {
		candidates = append(candidates, e.fieldSkillCandidateInfo(target, "skill", "own"))
	}
	e.SetPendingAction(ctx.PlayerID, "infusion_rune_e_reset", "注能符文E型:选择要重置并免除本回合使用花费的主防御法术",
		candidates, 1, 1, func(selected []string) {
			for _, target := range targets {
				if target.InstanceID == firstSelected(selected) {
					reset(target)
					return
				}
			}
		})
	return nil
}

func (Card2021115InfusionRuneE) resettableMainSpells(e *Engine, rune *CardInstance, defenseSpells []*CardInstance) []*CardInstance {
	var result []*CardInstance
	for _, spell := range defenseSpells {
		physical := physicalSpellSource(spell)
		if physical == nil || !physical.Card.IsSkill() || physical.OwnerID != rune.OwnerID ||
			!e.cardStillOnField(physical) || !e.acceptsCardEffect(rune, physical) || !e.canResetCard(physical) {
			continue
		}
		if !slices.Contains(result, physical) {
			result = append(result, physical)
		}
	}
	return result
}
