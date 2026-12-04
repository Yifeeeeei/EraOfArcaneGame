package game

import (
	"eraofarcane/model"
)

type Card2211101DeepSword struct{ AlwaysActive }

func (Card2211101DeepSword) ID() string { return "2211101" }

func (Card2211101DeepSword) Name() string { return "珊瑚秘宝 深邃之剑" }

func (Card2211101DeepSword) OnSelfDraw(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil {
		return nil
	}
	if drawnPlayer, ok := ctx.ExtraData["drawn_player"].(int); !ok || drawnPlayer != ctx.PlayerID {
		return nil
	}
	e := ctx.Engine
	friendly, enemy := 0, 0
	for _, seat := range e.teamSeats(ctx.PlayerID) {
		friendly += e.currentFieldSpellPower(seat)
	}
	for _, seat := range e.enemySeats(ctx.PlayerID) {
		enemy += e.currentFieldSpellPower(seat)
	}
	if enemy <= friendly {
		return nil
	}
	e.SetPendingAction(ctx.PlayerID, "deep_sword_reveal_damage",
		"珊瑚秘宝 深邃之剑:是否展示并对法力范围内所有敌人造成2点伤害",
		[]map[string]any{candidateInfo(ctx.Source, "hand", "own")}, 0, 1, func(selected []string) {
			if len(selected) == 0 || e.findFriendlyHandCard(ctx.PlayerID, ctx.Source.InstanceID) == nil {
				return
			}
			ps := e.State.Players[ctx.PlayerID]
			if ps.RevealedHand == nil {
				ps.RevealedHand = make(map[string]bool)
			}
			ps.RevealedHand[ctx.Source.InstanceID] = true
			var targets []*CardInstance
			for _, seat := range e.enemySeats(ctx.PlayerID) {
				for col, column := range e.State.Players[seat].Units {
					for row, unit := range column {
						if unit != nil && e.isPositionInSpellRangeOn(ctx.PlayerID, seat, col, row, false) {
							targets = append(targets, unit)
						}
					}
				}
			}
			e.beginResolution()
			defer e.endResolution()
			for _, target := range targets {
				if e.unitStillOnField(target) {
					e.ApplyDamage(DamageRequest{Target: target, Amount: 2, Kind: "effect", Element: model.ElementWater, Source: ctx.Source})
				}
			}
		})
	return nil
}

func (Card2211101DeepSword) CanBeFlippedOrSearched(*CardInstance) bool { return false }

func (e *Engine) currentFieldSpellPower(playerID int) int {
	total := 0
	for _, skill := range e.ruleSources(e.State.Players[playerID]) {
		if isCombatSpellCard(skill.Card) {
			total += e.currentSpellPower(skill)
		}
	}
	return total
}
