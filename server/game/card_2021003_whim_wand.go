package game

import "fmt"

type Card2021003WhimWand struct{ AlwaysActive }

func (Card2021003WhimWand) ID() string { return "2021003" }

func (Card2021003WhimWand) Name() string { return "随心魔杖" }

func (Card2021003WhimWand) PerTurnLabel(*CardInstance) string { return "消耗重置" }

func (Card2021003WhimWand) AbilityRequiresTap(trigger EffectTrigger) bool {
	return trigger == TriggerPerTurn
}

func (Card2021003WhimWand) RepeatableActiveAbility() bool { return true }

func (Card2021003WhimWand) canReset(ctx *EffectContext, skill *CardInstance) bool {
	return ctx.Engine.isLowCostCombatSpell(ctx.Engine.State.Players[ctx.PlayerID], skill) &&
		skill.IsHorizontal && ctx.Engine.canResetCard(skill) && ctx.Engine.acceptsCardEffect(ctx.Source, skill)
}

func (b Card2021003WhimWand) ValidateAbility(ctx *EffectContext, trigger EffectTrigger) error {
	if trigger != TriggerPerTurn {
		return nil
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	for _, skill := range ctx.Engine.ruleSources(ps) {
		if skill.Card.IsSkill() && b.canReset(ctx, skill) {
			return nil
		}
	}
	return fmt.Errorf("没有使用花费小于3的可选法术")
}

func (b Card2021003WhimWand) OnPerTurn(ctx *EffectContext) error {
	e := ctx.Engine
	ps := e.State.Players[ctx.PlayerID]
	candidates := e.friendlySkillsIncludingBound(ctx.PlayerID, func(skill *CardInstance) bool {
		return b.canReset(ctx, skill)
	})
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingActionWithError(ctx.PlayerID, "reset_skill",
		"选择1个使用花费小于3的法术重置",
		candidates, 1, 1, nil, false,
		func(selected []string, _ map[string]any) error {
			card := e.findSkill(ps, firstSelected(selected))
			if !b.canReset(ctx, card) || !e.canConsumeCard(ctx.Source) {
				return fmt.Errorf("无法支付消耗或重置所选法术")
			}
			e.runResolution("whim wand consume and reset", func() {
				e.consumeCardForEffectWithTriggers(ctx.PlayerID, ctx.Source, nil, ctx.Source.Card.Number)
			}, func() {
				if e.cardStillOnField(card) {
					e.resetCard(card)
				}
			})
			return nil
		})
	return nil
}
