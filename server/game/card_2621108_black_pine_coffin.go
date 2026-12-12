package game

import (
	"eraofarcane/model"
)

type Card2621108BlackPineCoffin struct{ AlwaysActive }

func (Card2621108BlackPineCoffin) ID() string { return "2621108" }

func (Card2621108BlackPineCoffin) Name() string { return "黑松棺木" }

func (Card2621108BlackPineCoffin) OnEnter(ctx *EffectContext) error {
	candidates := ctx.Engine.friendlyHandCards(ctx.PlayerID, isLowCostShadowCompanion)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "black_pine_coffin_discard_shadow_companions",
		"黑松棺木:丢弃最多2张低费暗影伙伴并结算它们的遗言", candidates, 0, min(2, len(candidates)),
		func(selected []string) {
			discarded := ctx.Engine.discardSelectedHandCardsMatching(ctx.PlayerID, selected, 2, isLowCostShadowCompanion)
			manual := ctx.Engine.manualTriggerOrder()
			var entries []orderedTrigger
			for _, card := range discarded {
				data := map[string]any{
					"death_cause": "black_pine_coffin",
					"from_zone":   "hand",
				}
				// The coffin invokes deathrattles without a death on the field.
				if manual {
					entries = append(entries, ctx.Engine.cardTriggers(TriggerOnDeath, card, nil, data)...)
				} else {
					ctx.Engine.triggerEffects(TriggerOnDeath, card, nil, data)
				}
			}
			if manual {
				ctx.Engine.runTriggerGroup("黑松棺木的遗言", entries)
			}
		})
	return nil
}

func isLowCostShadowCompanion(card *CardInstance) bool {
	return card != nil && card.Card != nil &&
		card.Card.IsCompanion() &&
		card.Card.Category == model.ElementShadow &&
		totalElementCost(card.Card.ElementsCost) < 5
}
