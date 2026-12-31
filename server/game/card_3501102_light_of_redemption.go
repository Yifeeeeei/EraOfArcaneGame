package game

import (
	"fmt"

	"eraofarcane/model"
)

type Card3501102LightOfRedemption struct{ AlwaysActive }

func (Card3501102LightOfRedemption) ID() string    { return "3501102" }
func (Card3501102LightOfRedemption) Name() string  { return "救赎之光" }
func (Card3501102LightOfRedemption) Cooldown() int { return 1 }

func (Card3501102LightOfRedemption) targets(ctx *EffectContext) []map[string]any {
	return ctx.Engine.alliedUnits(ctx.PlayerID, false, func(card *CardInstance) bool {
		return card.Card.IsCompanion() && ctx.Engine.acceptsCardEffect(ctx.Source, card)
	})
}

func (b Card3501102LightOfRedemption) PrepareSpellCast(ctx *EffectContext, _ SpellTarget, _ ActionMessage) (SpellCastOptions, error) {
	if len(b.targets(ctx)) == 0 {
		return SpellCastOptions{}, fmt.Errorf("救赎之光需要1个友方伙伴")
	}
	return SpellCastOptions{}, nil
}

func (b Card3501102LightOfRedemption) OnSpellCast(ctx *EffectContext) error {
	if !isSpellBeingCast(ctx) {
		return nil
	}
	e := ctx.Engine
	targets := b.targets(ctx)
	if len(targets) == 0 {
		return nil
	}
	e.SetPendingAction(ctx.PlayerID, "redemption_heal_companion",
		"救赎之光：选择1个友方伙伴，回满生命并获得+1血和1光负载", targets, 1, 1,
		func(selected []string) {
			target := selectedUnitFromCandidates(e, selected, targets)
			if target == nil || !target.Card.IsCompanion() || !e.sameTeam(ctx.PlayerID, target.OwnerID) {
				return
			}
			e.healUnit(target, maxLife(target), ctx.Source)
			e.gainLife(target, 1, ctx.Source)
			e.addElementsGainBonus(target, target.OwnerID, model.ElementLight, 1, ctx.Source)
		})
	return nil
}
