package game

import (
	"fmt"
)

type Card1511001WhiteRobeSage struct{ AlwaysActive }

func (Card1511001WhiteRobeSage) ID() string { return "1511001" }

func (Card1511001WhiteRobeSage) Name() string { return "白袍大贤者 掌号使" }

func (Card1511001WhiteRobeSage) OnUltimate(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if ps.FindEmptyPosition() == nil {
		return nil
	}
	targets, _ := (Card1511001WhiteRobeSage{}).activationChoices(ctx)
	if len(targets) == 0 {
		return nil
	}
	for _, c := range targets {
		target := ctx.Engine.findUnitByInstanceID(c["instance_id"].(string))
		c["preview_cost"] = ctx.Engine.effectiveCardPlayCost(ps, target)
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "white_robe_sage_control",
		"白袍大贤者:选择法力范围内1个可支付费用的敌方伙伴获得控制权", targets, 1, 1,
		func(selected []string) {
			target := selectedUnitFromCandidates(ctx.Engine, selected, targets)
			if target == nil || target.Position == nil || !target.Card.IsCompanion() {
				return
			}
			if !ctx.Engine.isInSpellRangeOn(ctx.PlayerID, target.OwnerID, target.Position.Col, target.Position.Row, cardHasPierce(ctx.Source)) {
				return
			}
			costs := ctx.Engine.cardPlayCostOptions(ps, target)
			positions := ctx.Engine.friendlyEmptyUnitPositions(ctx.PlayerID)
			if len(positions) == 0 {
				return
			}
			ownerID := target.OwnerID
			available := func() bool {
				return ctx.Engine.liveSeat(ownerID) && ctx.Engine.unitInOwnerGrid(target, ownerID)
			}
			ctx.Engine.queuePendingAction(&PendingAction{
				PlayerID: ctx.PlayerID, Type: "white_robe_sage_position", Prompt: "白袍大贤者:选择获得控制权后的入场位置",
				Candidates: positions, MinSelect: 1, MaxSelect: 1, Available: available,
				Callback: func(posSelected []string) {
					if len(posSelected) == 0 {
						return
					}
					pos, ok := positionFromSelectionID(posSelected[0])
					if !ok {
						return
					}
					candidate := candidateInfo(target, "unit", "enemy")
					ctx.Engine.queuePendingAction(&PendingAction{
						PlayerID: ctx.PlayerID, Type: "white_robe_sage_payment", Prompt: "白袍大贤者:支付目标入场费用以获得控制权",
						Candidates: []map[string]any{candidate}, MinSelect: 1, MaxSelect: 1, Cost: costs[0], CostOptions: costs.alternatives(), Available: available,
						CallbackErr: func(selected []string, data map[string]any) error {
							if len(selected) == 0 || selected[0] != target.InstanceID {
								return fmt.Errorf("invalid control target")
							}
							cost := costs.choose(ctx.Engine, ps, target, paymentPurposePlay, ActionMessage{Data: data})
							return resolveWhiteRobeSageControl(ctx, target, pos, cost, data)
						},
					})
				},
			})
		})
	return nil
}

func (Card1511001WhiteRobeSage) activationChoices(ctx *EffectContext) ([]map[string]any, string) {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if ps.FindEmptyPosition() == nil {
		return nil, "己方没有空位"
	}
	targets := ctx.Engine.enemyUnits(ctx.PlayerID, false, func(card *CardInstance) bool {
		if card == nil || card.Position == nil || !card.Card.IsCompanion() {
			return false
		}
		if !ctx.Engine.isInSpellRangeOn(ctx.PlayerID, card.OwnerID, card.Position.Col, card.Position.Row, cardHasPierce(ctx.Source)) {
			return false
		}
		return ctx.Engine.canPayCost(ps, ctx.Engine.effectiveCardPlayCost(ps, card))
	})
	return targets, "没有空位或可支付的敌方伙伴"
}
