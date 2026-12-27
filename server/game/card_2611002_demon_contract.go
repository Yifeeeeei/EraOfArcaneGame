package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card2611002DemonContract struct{ AlwaysActive }

func (Card2611002DemonContract) ID() string { return "2611002" }

func (Card2611002DemonContract) Name() string { return "与恶魔的契约书" }

func (Card2611002DemonContract) OnUseItem(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	sacrifices := ctx.Engine.friendlyUnits(ctx.PlayerID, true, func(card *CardInstance) bool {
		return len(ctx.Engine.demonContractTargets(ps, card)) > 0
	})
	if len(sacrifices) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "demon_contract_sacrifice", "选择1个友方单位作为献祭对象", sacrifices, 1, 1,
		func(selected []string) {
			if len(selected) == 0 {
				return
			}
			sacrifice := ctx.Engine.findFieldCardByInstance(ps, selected[0])
			if sacrifice == nil {
				return
			}
			targets := ctx.Engine.demonContractTargets(ps, sacrifice)
			if len(targets) == 0 {
				return
			}
			ctx.Engine.SetPendingAction(ctx.PlayerID, "demon_contract_destroy", "选择1个敌方伙伴并支付生命差额费用", targets, 1, 1,
				func(selected []string) {
					if len(selected) == 0 {
						return
					}
					target := findEnemyCardCandidate(ctx.Engine, ctx.PlayerID, selected[0], targets)
					if target == nil {
						return
					}
					if target.Position == nil || !ctx.Engine.isInSpellRangeOn(ctx.PlayerID, target.OwnerID, target.Position.Col, target.Position.Row, false) {
						return
					}
					cost := demonContractExtraCost(sacrifice, target)
					if len(cost) == 0 {
						resolveDemonContract(ctx, sacrifice, target)
						return
					}
					candidate := candidateInfo(target, "unit", "enemy")
					ownerID := target.OwnerID
					ctx.Engine.queuePendingAction(&PendingAction{
						PlayerID: ctx.PlayerID, Type: "demon_contract_payment", Prompt: "与恶魔的契约书:支付生命差额费用",
						Candidates: []map[string]any{candidate}, MinSelect: 1, MaxSelect: 1, Cost: cost,
						Available: func() bool {
							return ctx.Engine.liveSeat(ownerID) && ctx.Engine.unitInOwnerGrid(target, ownerID) &&
								ctx.Engine.unitInOwnerGrid(sacrifice, ctx.PlayerID) && sacrifice.CurrentLife > 0 && target.CurrentLife > 0
						},
						CallbackErr: func(selected []string, data map[string]any) error {
							if len(selected) == 0 || selected[0] != target.InstanceID {
								return fmt.Errorf("invalid demon contract target")
							}
							if !ctx.Engine.payCostForAction(ps, cost, ActionMessage{Data: data}) {
								return fmt.Errorf("invalid demon contract payment")
							}
							resolveDemonContract(ctx, sacrifice, target)
							return nil
						},
					})
				})
		})
	return nil
}

func (e *Engine) demonContractTargets(ps *PlayerState, sacrifice *CardInstance) []map[string]any {
	targets := e.enemyUnits(ps.PlayerID, false, func(card *CardInstance) bool {
		return card.Card.IsCompanion() &&
			card.Position != nil &&
			e.isInSpellRangeOn(ps.PlayerID, card.OwnerID, card.Position.Col, card.Position.Row, false) &&
			e.canPayCost(ps, demonContractExtraCost(sacrifice, card))
	})
	for _, c := range targets {
		target := e.findUnitByInstanceID(c["instance_id"].(string))
		c["preview_cost"] = demonContractExtraCost(sacrifice, target)
	}
	return targets
}

func resolveDemonContract(ctx *EffectContext, sacrifice *CardInstance, target *CardInstance) {
	if ctx == nil || ctx.Engine == nil || sacrifice == nil || target == nil {
		return
	}
	ctx.Engine.beginResolution()
	defer ctx.Engine.endResolution()
	ctx.Engine.destroyUnitWithCause(sacrifice, ctx.PlayerID, DeathCauseSacrifice)
	ctx.Engine.destroyUnitWithData(target, target.OwnerID, map[string]any{
		"attacker": ctx.PlayerID, "source_card": ctx.Source,
	})
	shuffleDemonContractIntoDeck(ctx)
}

func demonContractExtraCost(sacrifice *CardInstance, target *CardInstance) map[string]int {
	if sacrifice == nil || target == nil {
		return map[string]int{}
	}
	diff := abs(sacrifice.CurrentLife - target.CurrentLife)
	if diff <= 0 {
		return map[string]int{}
	}
	return map[string]int{model.ElementShadow: diff * 2}
}

func shuffleDemonContractIntoDeck(ctx *EffectContext) {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	for i, card := range ps.Graveyard {
		if card != nil && card.InstanceID == ctx.Source.InstanceID {
			ps.Graveyard = append(ps.Graveyard[:i], ps.Graveyard[i+1:]...)
			ps.Deck = append(ps.Deck, card)
			ctx.Engine.shuffleDeck(ctx.PlayerID)
			return
		}
	}
}

func (Card2611002DemonContract) ValidateItemPayment(e *Engine, ps *PlayerState) error {
	for _, column := range ps.Units {
		for _, sacrifice := range column {
			if sacrifice != nil && len(e.demonContractTargets(ps, sacrifice)) > 0 {
				return nil
			}
		}
	}
	return fmt.Errorf("Demon Contract requires a payable sacrifice and target")
}
