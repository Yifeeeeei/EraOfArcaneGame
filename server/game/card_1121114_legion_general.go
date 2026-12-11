package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card1121114LegionGeneral struct{ AlwaysActive }

func (Card1121114LegionGeneral) ID() string { return "1121114" }

func (Card1121114LegionGeneral) Name() string { return "军团将星" }

func (Card1121114LegionGeneral) PerTurnLabel(*CardInstance) string { return "消耗其他火焰伙伴" }

func legionGeneralTargets(ctx *EffectContext) []map[string]any {
	return ctx.Engine.alliedUnits(ctx.PlayerID, false, func(card *CardInstance) bool {
		return card != ctx.Source && isFireCompanion(card) && ctx.Engine.canConsumeCard(card)
	})
}

func (Card1121114LegionGeneral) ValidateAbility(ctx *EffectContext, trigger EffectTrigger) error {
	if trigger == TriggerPerTurn && len(legionGeneralTargets(ctx)) == 0 {
		return fmt.Errorf("没有可消耗的其他友方火焰伙伴")
	}
	return nil
}

func (Card1121114LegionGeneral) OnPerTurn(ctx *EffectContext) error {
	candidates := legionGeneralTargets(ctx)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "legion_general_consume_companion",
		"军团将星:消耗1个其他友方火焰伙伴", candidates, 1, 1,
		func(selected []string) {
			target := ctx.Engine.findUnitByInstanceID(firstSelected(selected))
			if target == nil || target == ctx.Source || !ctx.Engine.sameTeam(ctx.PlayerID, target.OwnerID) || !isFireCompanion(target) || !ctx.Engine.canConsumeCard(target) {
				return
			}
			bonus := totalElementCost(target.Card.ElementsCost)
			if bonus <= 0 {
				return
			}
			ctx.Engine.runResolution("legion general", func() {
				ctx.Engine.consumeCardForEffectWithTriggers(target.OwnerID, target, nil, "1121114")
			}, func() {
				ctx.Engine.addNextElementSpellPowerBonus(ctx.PlayerID, model.ElementFire, bonus)
			})
		})
	return nil
}
