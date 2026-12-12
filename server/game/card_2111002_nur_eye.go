package game

import (
	"eraofarcane/model"
)

type Card2111002NurEye struct{ AlwaysActive }

func (Card2111002NurEye) ID() string { return "2111002" }

func (Card2111002NurEye) Name() string { return "努尔之眼" }

func (Card2111002NurEye) IsPrayerAbility() bool { return true }

func (Card2111002NurEye) MatchesDamage(ctx *EffectContext, event DamageEvent) bool {
	return event.Amount > 0 && event.IsFire() && !(event.Kind == "effect" && event.Source != nil && event.Source.Card != nil && event.Source.Card.Number == ctx.Source.Card.Number)
}

func (Card2111002NurEye) DamageScope() DamageScope { return DamageAny }

func (eye Card2111002NurEye) OnDamaged(ctx *EffectContext, event DamageEvent) error {
	if event.Amount > 0 && event.IsFire() {
		if event.Kind == "effect" && event.Source != nil && event.Source.Card != nil && event.Source.Card.Number == eye.ID() {
			return nil
		}
		ctx.Source.Statuses[nurEyeFireMark] += event.Amount
		ctx.Source.Statuses["火焰标记"] = ctx.Source.Statuses[nurEyeFireMark]
	}
	return nil
}

func (Card2111002NurEye) OnPerTurn(ctx *EffectContext) error {
	newMarkers := ctx.Source.Statuses[nurEyeFireMark]
	ctx.Source.Statuses[nurEyeFireMark] = 0
	ctx.Source.Statuses["火焰标记"] = 0
	switch newMarkers {
	case 0:
		ctx.Engine.discardFriendlyCandidate(ctx.PlayerID, ctx.Source.InstanceID)
		return nil
	case 1:
		ctx.Engine.State.Players[ctx.PlayerID].GainElements(map[string]int{model.ElementFire: 2})
	case 2:
		addNurEyeTurnSpellBonus(ctx, TempModSkillPowerBonus, 2)
	case 3:
		addNurEyeTurnSpellBonus(ctx, TempModCurrentTurnElementDamage, 1)
	default:
		candidates := append(ctx.Engine.friendlyUnits(ctx.PlayerID, true, nil), ctx.Engine.enemyUnits(ctx.PlayerID, true, nil)...)
		ctx.Engine.SetPendingAction(ctx.PlayerID, "nur_eye_fire_damage", "努尔之眼:选择1个单位造成2点火焰伤害", candidates, 1, 1, func(selected []string) {
			for _, ps := range ctx.Engine.State.Players {
				target := ctx.Engine.findUnitOnGrid(ps, firstSelected(selected))
				if target != nil {
					ctx.DealDamage(target, 2)
					return
				}
			}
		})
	}
	return nil
}

func addNurEyeTurnSpellBonus(ctx *EffectContext, kind ModifierKind, amount int) {
	ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
		Type:              kind,
		SourceCardNumber:  ctx.Source.Card.Number,
		SourceName:        ctx.Source.Card.Name,
		Element:           model.ElementFire,
		Amount:            amount,
		ExpiresAtTurnEnd:  true,
		ExpiresOnPlayerID: ctx.Engine.State.CurrentTurn,
	})
}
