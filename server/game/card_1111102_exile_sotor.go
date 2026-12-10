package game

import "eraofarcane/model"

type Card1111102ExileSotor struct{ AlwaysActive }

func (Card1111102ExileSotor) ID() string   { return "1111102" }
func (Card1111102ExileSotor) Name() string { return "\"流放者\" 索拓尔" }

func (Card1111102ExileSotor) OnEnter(ctx *EffectContext) error {
	e, ps := ctx.Engine, ctx.Engine.State.Players[ctx.PlayerID]
	for i, skill := range ps.SkillPool {
		if skill == nil || skill.Card.Number != "3121015" || e.validateSkillLearnPermissionModifiers(ctx.PlayerID, skill) != nil {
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
	return nil
}

func (Card1111102ExileSotor) ExpandSpellTargets(ctx *EffectContext, target SpellTarget, extraTargets []SpellTarget) []SpellTarget {
	e, playerID := ctx.Engine, ctx.PlayerID
	if ctx.Target == nil || ctx.Target.Card == nil || ctx.Target.Card.Category != model.ElementFire || isSorcerySkill(ctx.Target.Card) {
		return extraTargets
	}
	if e == nil || target.Type != "unit" || !target.Position.Valid() || playerID < 0 || playerID >= len(e.State.Players) {
		return extraTargets
	}
	targetOwnerID := e.opponentID(playerID)
	if target.OwnerID != nil {
		targetOwnerID = *target.OwnerID
	}
	if targetOwnerID < 0 || targetOwnerID >= len(e.State.Players) {
		return extraTargets
	}
	for _, delta := range []struct{ col, row int }{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		extra := SpellTarget{Type: "unit", Position: Position{Col: target.Position.Col + delta.col, Row: target.Position.Row + delta.row}}
		if !extra.Position.Valid() || e.State.Players[targetOwnerID].Units[extra.Position.Col][extra.Position.Row] == nil {
			continue
		}
		ownerID := targetOwnerID
		extra.OwnerID = &ownerID
		if e.validateSpellTarget(playerID, ctx.Target, extra) != nil {
			continue
		}
		if spellTargetsContain(extraTargets, extra) {
			continue
		}
		extraTargets = append(extraTargets, extra)
	}
	return extraTargets
}
