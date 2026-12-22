package game

import "eraofarcane/model"

func (Card2121102FireCloudFan) SpellTargetGrant(ctx *EffectContext, skill *CardInstance, target SpellTarget) SpellTargetGrant {
	e, playerID := ctx.Engine, ctx.PlayerID
	if e == nil || skill == nil || !isCombatSpellCard(skill.Card) || target.Type != "unit" || !target.Position.Valid() {
		return SpellTargetGrant{}
	}
	if skill.Card.Category != model.ElementFire && skill.Card.Category != model.ElementAir {
		return SpellTargetGrant{}
	}
	owner := e.targetBoard(playerID, target)
	if !e.isEnemy(playerID, owner) || !e.liveSeat(owner) {
		return SpellTargetGrant{}
	}
	opponent := e.State.Players[owner]
	frontRow := opponent.GetFrontRow()
	if frontRow < 0 || target.Position.Row <= frontRow {
		return SpellTargetGrant{}
	}
	frontOfTarget := target.Position.Row - 1
	return SpellTargetGrant{IgnoreRange: frontOfTarget >= 0 && opponent.Units[target.Position.Col][frontOfTarget] == nil}
}

type Card2121102FireCloudFan struct{ AlwaysActive }

func (Card2121102FireCloudFan) ID() string   { return "2121102" }
func (Card2121102FireCloudFan) Name() string { return "火云扇" }
