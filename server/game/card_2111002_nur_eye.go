package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card2111002NurEye struct{ AlwaysActive }

func (Card2111002NurEye) ID() string { return "2111002" }

func (Card2111002NurEye) Name() string { return "努尔之眼" }

func (Card2111002NurEye) IsPrayerAbility() bool { return true }

func (eye Card2111002NurEye) MatchesDamage(_ *EffectContext, event DamageEvent) bool {
	fromEye := event.Kind == "effect" && event.Source != nil && event.Source.Card != nil && event.Source.Card.Number == eye.ID()
	return event.Amount > 0 && event.IsFire() && !fromEye
}

func (Card2111002NurEye) DamageScope() DamageScope { return DamageAny }

func (eye Card2111002NurEye) OnDamaged(ctx *EffectContext, event DamageEvent) error {
	if eye.MatchesDamage(ctx, event) {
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
		candidates := ctx.Engine.alliedUnits(ctx.PlayerID, true, nil)
		for _, unit := range ctx.Engine.enemyUnitsInSpellRange(ctx.PlayerID) {
			candidates = append(candidates, candidateInfo(unit, "unit", "enemy"))
		}
		if len(candidates) == 0 {
			return nil
		}
		ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "nur_eye_fire_damage", "努尔之眼:选择法力范围内1个单位造成2点火焰伤害", candidates, 1, 1, nil, false,
			func(selected []string, _ map[string]any) error {
				target := selectedUnitFromCandidates(ctx.Engine, selected, candidates)
				if target == nil || target.Position == nil || !ctx.Engine.isInSpellRangeOn(ctx.PlayerID, target.OwnerID, target.Position.Col, target.Position.Row, false) {
					return fmt.Errorf("努尔之眼的目标不在法力范围内")
				}
				ctx.DealDamage(target, 2)
				return nil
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
