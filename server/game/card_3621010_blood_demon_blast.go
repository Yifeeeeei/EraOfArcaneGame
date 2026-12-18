package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card3621010BloodDemonBlast struct{ AlwaysActive }

func (Card3621010BloodDemonBlast) ID() string { return "3621010" }

func (Card3621010BloodDemonBlast) Name() string { return "血魔爆" }

func bloodDemonOffering(ps *PlayerState, unit *CardInstance) bool {
	return unit != nil && unit.Card != nil && unit.Card.IsCompanion() && unit.Card.Category == model.ElementShadow &&
		!unit.IsHorizontal && unit.Position != nil && unit.Position.Row == ps.GetFrontRow()
}

func (Card3621010BloodDemonBlast) ValidateSkillUse(ctx *EffectContext, skill *CardInstance, purpose skillPurpose) error {
	if ctx.Source != skill || purpose != skillPurposeAttack {
		return nil
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if row := ps.GetFrontRow(); row >= 0 {
		for _, col := range ps.Units {
			if bloodDemonOffering(ps, col[row]) {
				return nil
			}
		}
	}
	return fmt.Errorf("血魔爆需要献祭1个前排竖置的暗影伙伴")
}

func (Card3621010BloodDemonBlast) OnSpellCast(ctx *EffectContext) error {
	if !isSpellBeingCast(ctx) {
		return nil
	}
	player := ctx.Engine.State.Players[ctx.PlayerID]
	candidates := ctx.Engine.friendlyUnits(ctx.PlayerID, false, func(card *CardInstance) bool {
		return bloodDemonOffering(player, card)
	})
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "blood_demon_blast",
		"血魔爆:献祭1个前排竖置的暗影伙伴", candidates, 1, 1, nil, false,
		func(selected []string, _ map[string]any) error {
			unit := ctx.Engine.findUnitOnGrid(player, firstSelected(selected))
			if !bloodDemonOffering(player, unit) {
				return fmt.Errorf("血魔爆只能献祭前排竖置的暗影伙伴")
			}
			damage := max(unit.CurrentLife, 0)
			ctx.Engine.destroyUnitWithCause(unit, ctx.PlayerID, DeathCauseSacrifice)
			if damage <= 0 {
				return nil
			}
			targets := ctx.Engine.enemyUnits(ctx.PlayerID, true, func(card *CardInstance) bool {
				return card.Position != nil && ctx.Engine.isInSpellRangeOn(ctx.PlayerID, card.OwnerID, card.Position.Col, card.Position.Row, false)
			})
			if len(targets) == 0 {
				return nil
			}
			ctx.Engine.SetPendingAction(ctx.PlayerID, "blood_demon_blast_target", "血魔爆:选择法力范围内1个敌人造成伤害", targets, 1, 1, func(targetSelected []string) {
				target := selectedUnitFromCandidates(ctx.Engine, targetSelected, targets)
				if target != nil {
					ctx.Engine.ApplyDamage(DamageRequest{Target: target, Amount: damage, SourcePlayer: ctx.PlayerID, SourceKnown: true, Source: ctx.Source})
				}
			})
			return nil
		})
	return nil
}
