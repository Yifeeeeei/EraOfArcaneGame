package game

import (
	"eraofarcane/model"
)

type Card1421110RockWallColossus struct{ AlwaysActive }

func (Card1421110RockWallColossus) ID() string { return "1421110" }

func (Card1421110RockWallColossus) Name() string { return "岩壁巨像" }

func (Card1421110RockWallColossus) MatchesUnitEntry(ctx *EffectContext) bool {
	return ctx != nil && ctx.Source != nil && ctx.Target != nil && ctx.Target.Card != nil &&
		ctx.Target.OwnerID == ctx.PlayerID && ctx.Target.Card.Category == model.ElementEarth && ctx.Target.Card.IsCompanion()
}

func (b Card1421110RockWallColossus) OnUnitEnter(ctx *EffectContext) error {
	if !b.MatchesUnitEntry(ctx) {
		return nil
	}
	if playerHasLearnedSpell(ctx.Engine.State.Players[ctx.PlayerID]) {
		return nil
	}
	ctx.Engine.gainLife(ctx.Target, 1, ctx.Source)
	return nil
}

var _ OnUnitEnterBehavior = Card1421110RockWallColossus{}
