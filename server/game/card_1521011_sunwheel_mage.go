package game

import (
	"fmt"

	"eraofarcane/model"
)

type Card1521011SunwheelMage struct{ AlwaysActive }

func (Card1521011SunwheelMage) ID() string { return "1521011" }

func (Card1521011SunwheelMage) Name() string { return "日轮法师" }

func (e *Engine) isResettableLightSpell(skill *CardInstance) bool {
	return canReceiveSpellModifier(skill) && skill.Card.Category == model.ElementLight &&
		skill.IsHorizontal && e.canResetCard(skill)
}

func (Card1521011SunwheelMage) ValidateAbility(ctx *EffectContext, trigger EffectTrigger) error {
	if trigger == TriggerUltimate && len(ctx.Engine.friendlySkillsIncludingBound(ctx.PlayerID, ctx.Engine.isResettableLightSpell)) == 0 {
		return fmt.Errorf("日轮法师需要1个已横置且可重置的光辉法术")
	}
	return nil
}

func (Card1521011SunwheelMage) OnUltimate(ctx *EffectContext) error {
	e := ctx.Engine
	candidates := e.friendlySkillsIncludingBound(ctx.PlayerID, e.isResettableLightSpell)
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingActionWithError(ctx.PlayerID, "reset_skill",
		"选择1个光辉法术重置",
		candidates, 1, 1, nil, false,
		func(selected []string, _ map[string]any) error {
			skill := e.findSkill(e.State.Players[ctx.PlayerID], firstSelected(selected))
			if !e.isResettableLightSpell(skill) {
				return fmt.Errorf("所选光辉法术无法重置")
			}
			e.resetCard(skill)
			return nil
		})
	return nil
}
