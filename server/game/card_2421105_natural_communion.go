package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card2421105NaturalCommunion struct{ AlwaysActive }

func (Card2421105NaturalCommunion) ID() string { return "2421105" }

func (Card2421105NaturalCommunion) Name() string { return "自然交感" }

func (Card2421105NaturalCommunion) OnUseItem(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil {
		return nil
	}
	partners := uprightEarthCompanions(ctx.Engine.State.Players[ctx.PlayerID])
	if len(partners) < 2 {
		return nil
	}
	candidates := make([]map[string]any, 0, len(partners))
	for _, unit := range partners {
		info := candidateInfo(unit, "unit", "own")
		load := ctx.Engine.effectiveElementsGain(unit)
		info["elements_gain"] = load
		info["fixed_load"] = ctx.Engine.fixedCommunionLoad(unit, load)
		candidates = append(candidates, info)
	}
	ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "natural_communion_distribute",
		"自然交感:选择2个竖置的地脉伙伴，重新分配负载", candidates, 2, 2, nil, false,
		func(selected []string, data map[string]any) error {
			ps := ctx.Engine.State.Players[ctx.PlayerID]
			a := ctx.Engine.findUnitOnGrid(ps, selected[0])
			b := ctx.Engine.findUnitOnGrid(ps, selected[1])
			if !uprightEarthCompanion(a) || !uprightEarthCompanion(b) || a == b {
				return fmt.Errorf("自然交感需要2个不同的竖置地脉伙伴")
			}
			distribution, err := parseLoadDistribution(data["load_distribution"])
			if err != nil {
				return err
			}
			aLoad, okA := distribution[a.InstanceID]
			bLoad, okB := distribution[b.InstanceID]
			if !okA || !okB || len(distribution) != 2 {
				return fmt.Errorf("自然交感需要为选择的2个伙伴提交负载分配")
			}
			totalBefore := mergeElementCosts(ctx.Engine.effectiveElementsGain(a), ctx.Engine.effectiveElementsGain(b))
			totalAfter := mergeElementCosts(aLoad, bLoad)
			if !sameElementCost(totalBefore, totalAfter) {
				return fmt.Errorf("自然交感的新负载分配必须保持总负载不变")
			}
			for _, pair := range []struct {
				card    *CardInstance
				desired map[string]int
			}{{a, aLoad}, {b, bLoad}} {
				for elem, minimum := range ctx.Engine.fixedCommunionLoad(pair.card, ctx.Engine.effectiveElementsGain(pair.card)) {
					if pair.desired[elem] < minimum {
						return fmt.Errorf("光环提供的负载不能通过分配变为负数")
					}
				}
			}
			beforeA, beforeB := ctx.Engine.effectiveElementsGain(a), ctx.Engine.effectiveElementsGain(b)
			ctx.Engine.applyRedistributedEffectiveLoad(a, aLoad)
			ctx.Engine.applyRedistributedEffectiveLoad(b, bLoad)
			ctx.Engine.notifyRedistributedLoad(ctx.PlayerID, a, beforeA, aLoad, ctx.Source)
			ctx.Engine.notifyRedistributedLoad(ctx.PlayerID, b, beforeB, bLoad, ctx.Source)
			ctx.Engine.emit(GameEvent{
				Type:   "natural_communion_distribute",
				Player: -1,
				Data: map[string]any{
					"player": ctx.PlayerID,
					"cards":  []any{cardToInfo(a), cardToInfo(b)},
				},
			})
			return nil
		})
	return nil
}

var _ OnUseItemBehavior = Card2421105NaturalCommunion{}

func (Card2421105NaturalCommunion) ValidateItemUse(ctx *EffectContext) error {
	if len(uprightEarthCompanions(ctx.Engine.State.Players[ctx.PlayerID])) < 2 {
		return fmt.Errorf("自然交感需要2个竖置的地脉伙伴")
	}
	return nil
}

// Load supplied by another card's aura stays with this unit.
func (e *Engine) fixedCommunionLoad(unit *CardInstance, load map[string]int) map[string]int {
	intrinsic := effectiveElementsGainWithStealth(unit, e.hasActiveStealth(unit))
	fixed := map[string]int{}
	for elem, amount := range load {
		if amount > intrinsic[elem] {
			fixed[elem] = amount - intrinsic[elem]
		}
	}
	return fixed
}

func uprightEarthCompanion(card *CardInstance) bool {
	return card != nil && card.Card != nil && !card.IsHorizontal && card.Card.IsCompanion() && card.Card.Category == model.ElementEarth
}

func uprightEarthCompanions(ps *PlayerState) []*CardInstance {
	var units []*CardInstance
	for _, col := range ps.Units {
		for _, unit := range col {
			if uprightEarthCompanion(unit) {
				units = append(units, unit)
			}
		}
	}
	return units
}

func parseLoadDistribution(raw any) (map[string]map[string]int, error) {
	input, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("missing load_distribution")
	}
	result := make(map[string]map[string]int, len(input))
	for instanceID, value := range input {
		elemMap, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid load distribution")
		}
		load := make(map[string]int)
		for elem, amountRaw := range elemMap {
			if !isNonArcaneElement(elem) && elem != model.ElementArcane {
				return nil, fmt.Errorf("invalid load element")
			}
			amount, ok := intFromAny(amountRaw)
			if !ok || amount < 0 {
				return nil, fmt.Errorf("invalid load amount")
			}
			if amount > 0 {
				load[elem] = amount
			}
		}
		result[instanceID] = load
	}
	return result, nil
}

func sameElementCost(a, b map[string]int) bool {
	for _, elem := range model.AllElements {
		if a[elem] != b[elem] {
			return false
		}
	}
	return true
}

func applyRedistributedLoad(card *CardInstance, load map[string]int) {
	if card == nil {
		return
	}
	card.ElementsGainBonus = make(map[string]int)
	setElementsGain(card, load)
}

func (e *Engine) applyRedistributedEffectiveLoad(card *CardInstance, desired map[string]int) {
	// Preserve continuous/intrinsic modifiers instead of baking them into the set value.
	oldSet := card.ElementsGainSet
	oldBonus := card.ElementsGainBonus
	card.ElementsGainSet = map[string]int{}
	card.ElementsGainBonus = nil
	offset := e.effectiveElementsGain(card)
	card.ElementsGainSet = oldSet
	card.ElementsGainBonus = oldBonus
	base := map[string]int{}
	for _, elem := range model.AllElements {
		base[elem] = desired[elem] - offset[elem]
	}
	card.ElementsGainBonus = nil
	setElementsGain(card, base)
}
func (e *Engine) notifyRedistributedLoad(playerID int, card *CardInstance, before, after map[string]int, source *CardInstance) {
	for _, elem := range model.AllElements {
		delta := after[elem] - before[elem]
		if delta == 0 {
			continue
		}
		trigger, key, amount := TriggerOnLoadGain, "load_gain", delta
		if delta < 0 {
			trigger, key, amount = TriggerOnLoadLoss, "load_loss", -delta
		}
		data := map[string]any{key + "_player": playerID, key + "_target": card, key + "_source": source, "element": elem, "amount": amount}
		e.triggerWithFields(trigger, playerID, card, source, data, data)
	}
}
