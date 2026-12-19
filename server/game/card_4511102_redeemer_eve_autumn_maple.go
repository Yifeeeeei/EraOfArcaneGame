package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card4511102RedeemerEveAutumnMaple struct{ AlwaysActive }

func (Card4511102RedeemerEveAutumnMaple) ID() string { return "4511102" }

func (Card4511102RedeemerEveAutumnMaple) Name() string { return "救赎者 伊芙 秋枫" }

func (Card4511102RedeemerEveAutumnMaple) OnUltimate(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || ctx.Source.UltimateUsed {
		return nil
	}
	outnumbered := func() bool {
		return len(ctx.Engine.enemyUnits(ctx.PlayerID, true, nil)) > len(ctx.Engine.alliedUnits(ctx.PlayerID, true, nil))
	}
	if !outnumbered() {
		return fmt.Errorf("敌方场上单位数量必须比我方多")
	}
	woundedCount := 0
	forEachPlayerUnit(ctx.Engine.State.Players[ctx.PlayerID], true, func(unit *CardInstance) {
		if unit != nil && unit.CurrentLife < maxLife(unit) {
			woundedCount++
		}
	})
	if woundedCount <= 0 {
		return fmt.Errorf("救赎者 伊芙 秋枫需要受伤的友方单位")
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if !ctx.Engine.canPayCost(ps, map[string]int{model.ElementLight: woundedCount}) {
		return fmt.Errorf("救赎者 伊芙 秋枫需要%d点光元素", woundedCount)
	}
	woundedCompanion := func(card *CardInstance) bool {
		return card != nil && card.Card != nil && card.Card.IsCompanion() && !card.Card.IsHero() && card.CurrentLife < maxLife(card)
	}
	candidates := ctx.Engine.alliedUnits(ctx.PlayerID, false, woundedCompanion)
	if len(candidates) == 0 {
		return fmt.Errorf("救赎者 伊芙 秋枫需要受伤的友方伙伴")
	}
	ctx.Engine.queuePendingAction(&PendingAction{
		PlayerID: ctx.PlayerID, Type: "redeemer_eve_autumn_maple_target",
		Prompt:     fmt.Sprintf("救赎者 伊芙 秋枫:支付%d光,选择1个受伤友方伙伴获得+%d血和负载+%d光", woundedCount, woundedCount, woundedCount),
		Candidates: candidates, MinSelect: 1, MaxSelect: 1, Cost: map[string]int{model.ElementLight: woundedCount},
		Available: outnumbered,
		Refresh: func(pa *PendingAction) {
			pa.Candidates = ctx.Engine.alliedUnits(ctx.PlayerID, false, woundedCompanion)
		},
		CallbackErr: func(selected []string, data map[string]any) error {
			if ctx.Source == nil || !ctx.Engine.cardStillOnField(ctx.Source) {
				return fmt.Errorf("invalid Eve target or condition")
			}
			target := ctx.Engine.findUnitByInstanceID(firstSelected(selected))
			if !woundedCompanion(target) || !ctx.Engine.sameTeam(ctx.PlayerID, target.OwnerID) || !outnumbered() {
				return fmt.Errorf("invalid Eve target or condition")
			}
			x := 0
			forEachPlayerUnit(ctx.Engine.State.Players[ctx.PlayerID], true, func(unit *CardInstance) {
				if unit != nil && unit.CurrentLife < maxLife(unit) {
					x++
				}
			})
			if x <= 0 || !ctx.Engine.canPayCost(ps, map[string]int{model.ElementLight: x}) {
				return fmt.Errorf("invalid Eve target or condition")
			}
			if !ctx.Engine.payCostForAction(ps, map[string]int{model.ElementLight: x}, ActionMessage{Data: data}) {
				return fmt.Errorf("invalid payment")
			}
			ctx.Engine.gainLife(target, x, ctx.Source)
			ctx.Engine.addElementsGainBonus(target, target.OwnerID, model.ElementLight, x, ctx.Source)
			ctx.Source.UltimateUsed = true
			ctx.Engine.emit(GameEvent{
				Type:   "redeemer_eve_autumn_maple_blessing",
				Player: -1,
				Data: map[string]any{
					"player": ctx.PlayerID,
					"source": cardToInfo(ctx.Source),
					"target": cardToInfo(target),
					"amount": x,
				},
			})
			return nil
		},
	})
	return nil
}

var _ UltimateAbility = Card4511102RedeemerEveAutumnMaple{}

func forEachPlayerUnit(ps *PlayerState, includeHero bool, fn func(*CardInstance)) {
	if ps == nil || fn == nil {
		return
	}
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			unit := ps.Units[col][row]
			if unit == nil {
				continue
			}
			if !includeHero && unit.Card != nil && unit.Card.IsHero() {
				continue
			}
			fn(unit)
		}
	}
}
