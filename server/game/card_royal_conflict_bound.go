package game

import (
	"fmt"

	"eraofarcane/model"
)

type Card2511102FiveRainbowRing struct{ AlwaysActive }

func (Card2511102FiveRainbowRing) ID() string   { return "2511102" }
func (Card2511102FiveRainbowRing) Name() string { return "五虹之环" }
func (Card2511102FiveRainbowRing) OnEnter(ctx *EffectContext) error {
	bindSkillToHost(ctx, "3501101")
	return nil
}
func (Card2511102FiveRainbowRing) PerTurnLabel() string { return "回合技" }
func (Card2511102FiveRainbowRing) OnPerTurn(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || ctx.PlayerID < 0 || ctx.PlayerID >= len(ctx.Engine.State.Players) {
		return nil
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	candidates, _ := (Card2511102FiveRainbowRing{}).activationChoices(ctx)
	if len(candidates) == 0 {
		return nil
	}
	sourceID := ctx.Source.InstanceID
	ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "five_rainbow_ring_marker",
		"五虹之环:支付1点元素并放置同类标记", candidates, 1, 1, nil, false,
		func(selected []string, data map[string]any) error {
			elem := firstSelected(selected)
			if elem != model.ElementFire && elem != model.ElementWater && elem != model.ElementAir && elem != model.ElementEarth && elem != model.ElementLight {
				return fmt.Errorf("invalid rainbow marker element")
			}
			source := ctx.Engine.findEquipment(ps, sourceID)
			if source == nil {
				return nil
			}
			if !ctx.Engine.payCostForAction(ps, map[string]int{elem: 1}, ActionMessage{Data: data}) {
				return fmt.Errorf("invalid rainbow marker payment")
			}
			source.Statuses[fiveRainbowMarkerStatus(elem)]++
			return nil
		})
	return nil
}

func fiveRainbowMarkerStatus(elem string) string {
	return "五虹标记:" + elem
}

func (Card2511102FiveRainbowRing) activationChoices(ctx *EffectContext) ([]map[string]any, string) {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	candidates := []map[string]any{}
	for _, elem := range []string{model.ElementFire, model.ElementWater, model.ElementEarth, model.ElementAir, model.ElementLight} {
		if !ctx.Engine.canPayCost(ps, map[string]int{elem: 1}) {
			continue
		}
		candidates = append(candidates, map[string]any{
			"instance_id":  elem,
			"name":         elem,
			"zone":         "element",
			"side":         "own",
			"payment_cost": map[string]int{elem: 1},
		})
	}
	return candidates, "没有可支付的五色元素"
}
