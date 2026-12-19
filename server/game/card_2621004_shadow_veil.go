package game

import "eraofarcane/model"

type Card2621004ShadowVeil struct{ AlwaysActive }

func (Card2621004ShadowVeil) ID() string { return "2621004" }

func (Card2621004ShadowVeil) Name() string { return "暗影帷幕" }

func (Card2621004ShadowVeil) MatchesIncomingHit(ctx *EffectContext) bool {
	if !isEnemySpellCast(ctx) {
		return false
	}
	return true
}

func (b Card2621004ShadowVeil) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	if !b.MatchesIncomingHit(ctx) {
		return nil
	}
	e, veil := ctx.Engine, ctx.Source
	ps := e.State.Players[ctx.PlayerID]
	e.SetPendingAction(ctx.PlayerID, "shadow_veil_sacrifice",
		"暗影帷幕:是否献祭此卡，使你的暗影伙伴本回合免受法术伤害",
		[]map[string]any{candidateInfo(veil, "equipment", "own")}, 0, 1, func(selected []string) {
			slot := equipmentSlotOf(ps, veil)
			if len(selected) == 0 || slot < 0 {
				return
			}
			e.moveEquipmentToGraveyard(ctx.PlayerID, slot, veil)
			e.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
				Type:             TempModCompanionSpellDamageImmunity,
				SourceCardNumber: veil.Card.Number,
				SourceName:       veil.Card.Name,
				Element:          model.ElementShadow,
				ExpiresAtOrdinal: e.turnOrdinal(),
			})
			if ps.Hero != nil {
				ps.Hero.Statuses["引魔"] = max(ps.Hero.Statuses["引魔"], 1)
			}
		})
	return nil
}
