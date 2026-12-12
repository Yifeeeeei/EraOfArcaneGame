package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card1211103SeaHeroineCoralWendy struct{ AlwaysActive }

func (Card1211103SeaHeroineCoralWendy) ID() string { return "1211103" }

func (Card1211103SeaHeroineCoralWendy) Name() string { return "海上巾帼 珊瑚 雯迪" }

func (Card1211103SeaHeroineCoralWendy) PerTurnLimit() int { return 2 }

func (Card1211103SeaHeroineCoralWendy) MatchesSpellCast(ctx *EffectContext) bool {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || ctx.Target == nil || ctx.Target.Card == nil {
		return false
	}
	if ctx.Source.UsedThisTurn >= perTurnLimit(ctx.Source) || !isFriendlySpellCast(ctx) || !isCombatSpellCard(ctx.Target.Card) ||
		spellUsePaymentTotal(ctx.Target) >= 3 || !ctx.Target.IsHorizontal || !ctx.Engine.canResetCard(ctx.Target) {
		return false
	}
	return true
}

func (b Card1211103SeaHeroineCoralWendy) OnSpellCast(ctx *EffectContext) error {
	if !b.MatchesSpellCast(ctx) {
		return nil
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if ctx.Engine.findSkill(ps, ctx.Target.InstanceID) != physicalSpellSource(ctx.Target) {
		return nil
	}
	cost := map[string]int{model.ElementWater: 2}
	if !ctx.Engine.canPayCost(ps, cost) {
		return nil
	}
	ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "coral_wendy_reset_spell",
		"海上巾帼 珊瑚 雯迪:是否支付2水重置刚使用的法术", []map[string]any{candidateInfo(ctx.Target, "skill", "own")}, 0, 1, cost, false,
		func(selected []string, data map[string]any) error {
			if len(selected) == 0 {
				return nil
			}
			if selected[0] != ctx.Target.InstanceID || ctx.Source.UsedThisTurn >= perTurnLimit(ctx.Source) {
				return fmt.Errorf("invalid coral wendy reset")
			}
			target := ctx.Engine.findSkill(ctx.Engine.State.Players[ctx.PlayerID], selected[0])
			if target == nil || target.Card == nil || !target.IsHorizontal || !ctx.Engine.canResetCard(target) {
				return fmt.Errorf("invalid coral wendy reset")
			}
			if !ctx.Engine.payCostForAction(ps, cost, ActionMessage{Data: data}) {
				return fmt.Errorf("invalid coral wendy payment")
			}
			ctx.Engine.resetCard(target)
			ctx.Source.UsedThisTurn++
			return nil
		})
	return nil
}
