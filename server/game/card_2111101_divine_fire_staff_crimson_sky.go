package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card2111101DivineFireStaffCrimsonSky struct{ AlwaysActive }

func (Card2111101DivineFireStaffCrimsonSky) ID() string { return "2111101" }

func (Card2111101DivineFireStaffCrimsonSky) Name() string { return "神火杖 赤空" }

func (Card2111101DivineFireStaffCrimsonSky) MatchesSpellHit(ctx *EffectContext) bool {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || ctx.Target == nil || ctx.Target.Card == nil {
		return false
	}
	attacker, _ := ctx.ExtraData["attacker"].(int)
	if attacker != ctx.PlayerID || ctx.Target.Card.Category != model.ElementFire || !isCombatSpellCard(ctx.Target.Card) || !ctx.Engine.acceptsCardEffect(ctx.Source, ctx.Target) || !triggeredTurnAvailable(ctx.Source) {
		return false
	}
	return true
}

func (b Card2111101DivineFireStaffCrimsonSky) OnSpellHit(ctx *EffectContext) error {
	if !b.MatchesSpellHit(ctx) {
		return nil
	}
	staff := ctx.Source
	skill := ctx.Target
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	cost := map[string]int{model.ElementFire: 1}
	if !ctx.Engine.canPayCost(ps, cost) {
		return nil
	}
	ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "divine_fire_staff_empower_spell",
		"神火杖 赤空:可以支付1火，使命中的火焰法术永久获得穿透和+1威",
		[]map[string]any{candidateInfo(staff, "equipment", "own")}, 0, 1, cost, false,
		func(selected []string, data map[string]any) error {
			if len(selected) == 0 || !triggeredTurnAvailable(staff) || !ctx.Engine.cardStillOnField(staff) {
				return nil
			}
			if skill == nil || skill.Card == nil || !isCombatSpellCard(skill.Card) || !ctx.Engine.acceptsCardEffect(staff, skill) || skill.Card.Category != model.ElementFire {
				return nil
			}
			if !ctx.Engine.payCostForAction(ps, cost, ActionMessage{Data: data}) {
				return fmt.Errorf("神火杖 赤空需要支付1火")
			}
			useTriggeredTurn(staff)
			skill.PowerBonus++
			skill.Statuses[permanentPierceStatus] = 1
			ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
				"source": cardToInfo(staff),
				"target": cardToInfo(skill),
				"effect": "permanent_fire_spell_empower",
				"power":  1,
				"pierce": true,
			}})
			return nil
		})
	return nil
}

const permanentPierceStatus = "永久穿透"
