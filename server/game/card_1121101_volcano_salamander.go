package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card1121101VolcanoSalamander struct{ AlwaysActive }

func (Card1121101VolcanoSalamander) ID() string { return "1121101" }

func (Card1121101VolcanoSalamander) Name() string { return "火山蝾螈" }

func (Card1121101VolcanoSalamander) MasteryMax() int { return 2 }

func (Card1121101VolcanoSalamander) OnMastery(ctx *EffectContext, level int) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || level != 2 || !ctx.Engine.cardStillOnField(ctx.Source) {
		return nil
	}
	candidates := ctx.Engine.friendlyHandCards(ctx.PlayerID, func(card *CardInstance) bool {
		return isFireCompanionWithEntryCostLessThanEight(card) && ctx.Engine.canEffectEntry(ctx.PlayerID, card, ctx.Source, nil)
	})
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "volcano_salamander_summon_card",
		"火山蝾螈:选择1个入场费用小于8的火焰伙伴免费召唤", candidates, 1, 1,
		func(selected []string) {
			e := ctx.Engine
			card := e.findFriendlyHandCard(ctx.PlayerID, firstSelected(selected))
			e.chooseEffectEntry(ctx.PlayerID, card, ctx.Source, nil, "volcano_salamander_summon_position",
				"火山蝾螈:选择召唤位置", func(pos Position, materials []*CardInstance) error {
					if !e.cardStillOnField(ctx.Source) || e.findFriendlyHandCard(ctx.PlayerID, card.InstanceID) != card || !isFireCompanionWithEntryCostLessThanEight(card) {
						return fmt.Errorf("火山蝾螈或所选伙伴已不可用")
					}
					e.removeFriendlyHandCard(ctx.PlayerID, card.InstanceID)
					e.destroyUnitWithCause(ctx.Source, ctx.PlayerID, DeathCauseSacrifice)
					deaths := e.spendEntryDevour(ctx.PlayerID, materials)
					e.commitCompanionEntry(ctx.PlayerID, card, pos, true, nil, deaths...)
					return nil
				})
		})
	return nil
}

func isFireCompanionWithEntryCostLessThanEight(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.IsCompanion() &&
		card.Card.Category == model.ElementFire &&
		totalElementCost(card.Card.ElementsCost) < 8
}
