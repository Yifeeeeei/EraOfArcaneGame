package game

import "eraofarcane/model"

type Card1111102ExileSotor struct{ AlwaysActive }

func (Card1111102ExileSotor) ID() string   { return "1111102" }
func (Card1111102ExileSotor) Name() string { return "\"流放者\" 索拓尔" }

func (Card1111102ExileSotor) OnEnter(ctx *EffectContext) error {
	e, ps := ctx.Engine, ctx.Engine.State.Players[ctx.PlayerID]
	var candidates []map[string]any
	eligible := func(skill *CardInstance) bool {
		if skill == nil || !isCombatSpellCard(skill.Card) {
			return false
		}
		cost := skill.Card.ElementsCost
		return totalElementCost(cost) < 6 && cost[model.ElementFire] > 0 && cost[model.ElementAir] > 0 &&
			!e.actionRestricted(RuleLearnSkill, skill) && e.validateSkillLearnPermissionModifiers(ctx.PlayerID, skill) == nil
	}
	for _, skill := range ps.SkillPool {
		if eligible(skill) {
			candidates = append(candidates, candidateInfo(skill, "skill_pool", "own"))
		}
	}
	if len(candidates) > 0 {
		e.SetPendingAction(ctx.PlayerID, "exile_sotor_bind_spell", "流放者 索拓尔:选择1个火气法术作为绑定技能", candidates, 1, 1, func(selected []string) {
			id := firstSelected(selected)
			for i, skill := range ps.SkillPool {
				if !eligible(skill) || skill.InstanceID != id || !e.cardStillOnField(ctx.Source) {
					continue
				}
				ps.SkillPool = append(ps.SkillPool[:i], ps.SkillPool[i+1:]...)
				skill.SlotIndex, skill.EnterTurn, skill.IsHorizontal = -1, e.State.TurnNumber, true
				e.ApplyKeywordOnEnter(skill)
				ctx.Source.BoundSkills = append(ctx.Source.BoundSkills, skill)
				e.applyNextLearnedSkillHasteModifier(ctx.PlayerID, skill)
				e.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
					"source": cardToInfo(ctx.Source), "effect": "bind_skill", "card": cardToInfo(skill),
				}})
				e.triggerEffects(TriggerOnEnter, skill, nil, nil)
				e.notifyCardEntered(ctx.PlayerID, skill, map[string]any{"entered_player": ctx.PlayerID, "learned_skill": true})
				break
			}
		})
	}
	return nil
}

func (Card1111102ExileSotor) ExpandSpellTargets(ctx *EffectContext, target SpellTarget, extraTargets []SpellTarget, boosts []*CardInstance) []SpellTarget {
	e, playerID := ctx.Engine, ctx.PlayerID
	if ctx.Target == nil || !isCombatSpellCard(ctx.Target.Card) || target.Type != "unit" {
		return extraTargets
	}
	expand := false
	for _, bound := range ctx.Source.BoundSkills {
		if physicalSpellSource(ctx.Target) == bound {
			expand = true
			break
		}
		if ctx.Target.Card.Category == model.ElementFire {
			for _, boost := range boosts {
				if physicalSpellSource(boost) == bound {
					expand = true
					break
				}
			}
		}
	}
	if !expand {
		return extraTargets
	}
	board := e.targetBoard(playerID, target)
	original := e.spellAffectedUnits(board, ctx.Target, target)
	positions := make(map[Position]bool)
	for _, unit := range original {
		if unit.Position != nil {
			positions[*unit.Position] = true
		}
	}
	for _, unit := range original {
		if unit.Position == nil {
			continue
		}
		for _, delta := range []Position{{Col: -1}, {Col: 1}, {Row: -1}, {Row: 1}} {
			pos := Position{Col: unit.Position.Col + delta.Col, Row: unit.Position.Row + delta.Row}
			if pos == target.Position || !pos.Valid() || positions[pos] || e.State.Players[board].Units[pos.Col][pos.Row] == nil {
				continue
			}
			extra := SpellTarget{Type: "unit", Position: pos, OwnerID: &board}
			if !spellTargetsContain(extraTargets, extra) {
				extraTargets = append(extraTargets, extra)
			}
		}
	}
	return extraTargets
}
