package game

import (
	"fmt"

	"eraofarcane/model"
)

type Card2521005RebirthScroll struct{ AlwaysActive }

func (Card2521005RebirthScroll) ID() string { return "2521005" }

func (Card2521005RebirthScroll) Name() string { return "新生卷轴" }

func (e *Engine) rebirthScrollTargets(ps *PlayerState) []map[string]any {
	if ps == nil {
		return nil
	}
	candidates := make([]map[string]any, 0)
	for _, card := range ps.Graveyard {
		if revivableCompanion(card) && card.Card.Category == model.ElementLight &&
			e.canPayCost(ps, card.Card.ElementsCost) && e.canEffectEntry(ps.PlayerID, card, nil, nil) {
			candidates = append(candidates, candidateInfo(card, "graveyard", "own"))
		}
	}
	return candidates
}

func (Card2521005RebirthScroll) ValidateItemPayment(e *Engine, ps *PlayerState) error {
	if len(e.rebirthScrollTargets(ps)) == 0 {
		return fmt.Errorf("新生卷轴需要能满足入场条件并支付费用的弃牌堆光辉伙伴")
	}
	return nil
}

func (Card2521005RebirthScroll) OnUseItem(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	candidates := ctx.Engine.rebirthScrollTargets(ps)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "rebirth_scroll",
		"选择1个死亡的光辉伙伴，支付入场费用并复活", candidates, 1, 1,
		func(selected []string) {
			reviveID := firstSelected(selected)
			card := ps.graveyardCard(reviveID)
			if !revivableCompanion(card) || card.Card.Category != model.ElementLight {
				return
			}
			revive := revival{card: card, cost: copyElementCost(card.Card.ElementsCost)}
			ctx.Engine.choosePaidEffectEntry(ctx.PlayerID, card, nil, nil, "rebirth_scroll_position",
				"选择复活位置并支付入场费用", revive.cost, map[string]any{"reviving_instance_id": reviveID},
				func(pos Position, materials []*CardInstance, data map[string]any) error {
					if card.Card.Category != model.ElementLight {
						return fmt.Errorf("新生卷轴的目标必须是光辉伙伴")
					}
					return ctx.Engine.commitRevival(ctx.PlayerID, revive, pos, materials, data)
				})
		})
	return nil
}
