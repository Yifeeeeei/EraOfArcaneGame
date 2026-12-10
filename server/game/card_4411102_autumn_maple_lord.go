package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card4411102AutumnMapleLord struct{ AlwaysActive }

func (Card4411102AutumnMapleLord) ID() string   { return "4411102" }
func (Card4411102AutumnMapleLord) Name() string { return "秋枫领主 狄利克雷" }

func (Card4411102AutumnMapleLord) OnOverexertPayment(ctx *EffectContext, event OverexertPaymentEvent) {
	e := ctx.Engine
	spent := make(map[string]int)
	for elem, amount := range event.Payment {
		spent[elem] = max(amount-event.PoolSpent[elem], 0)
	}
	var earthCards []*CardInstance
	reward := make(map[string]int)
	for _, card := range event.Units {
		isEarth := card.Card.Category == model.ElementEarth
		if isEarth && totalElementCost(e.effectiveElementsGain(card)) > 0 {
			earthCards = append(earthCards, card)
		}
		for elem, amount := range e.effectiveElementsGain(card) {
			if amount <= 0 {
				continue
			}
			used := min(spent[elem], amount)
			spent[elem] -= used
			if isEarth && amount > used {
				reward[elem] += 2 * (amount - used)
			}
		}
	}
	if len(reward) == 0 {
		return
	}
	options := []map[string]any{{"instance_id": "take_reward", "name": "获得双倍剩余元素", "zone": "choice"}}
	e.SetPendingAction(ctx.PlayerID, "autumn_maple_lord_reward",
		fmt.Sprintf("秋枫领主 狄利克雷:获得%d点剩余元素，之后透支的地脉卡各失去1点负载", totalElementCost(reward)),
		options, 0, 1, func(selected []string) {
			if len(selected) == 0 {
				return
			}
			e.State.Players[ctx.PlayerID].GainElements(reward)
			e.emit(GameEvent{Type: "autumn_maple_lord_overexert_reward", Player: ctx.PlayerID, Data: map[string]any{
				"player": ctx.PlayerID, "source": cardToInfo(ctx.Source), "reward": reward,
			}})
			steps := make([]func(), 0, len(earthCards))
			for _, card := range earthCards {
				steps = append(steps, func() { loseAutumnMapleLoad(ctx, card) })
			}
			e.runResolution("autumn maple lord load loss", steps...)
		})
}

func loseAutumnMapleLoad(ctx *EffectContext, card *CardInstance) {
	e := ctx.Engine
	if !e.isBattlefieldInstance(card) {
		return
	}
	var elements []string
	for _, elem := range model.AllElements {
		if reducibleElementLoad(card, elem) > 0 {
			elements = append(elements, elem)
		}
	}
	if len(elements) == 1 {
		e.reduceCardElementLoadWithTriggers(ctx.PlayerID, card, elements[0], 1, ctx.Source)
	}
	if len(elements) > 1 {
		e.SetPendingAction(ctx.PlayerID, "autumn_maple_lord_load", card.Card.Name+":选择失去的1点负载",
			elementChoiceCandidates(card.Card.Number, elements...), 1, 1, func(selected []string) {
				if e.isBattlefieldInstance(card) {
					e.reduceCardElementLoadWithTriggers(ctx.PlayerID, card, firstSelected(selected), 1, ctx.Source)
				}
			})
	}
}
