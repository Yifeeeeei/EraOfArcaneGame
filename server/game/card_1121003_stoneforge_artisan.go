package game

import (
	"fmt"
)

type Card1121003StoneforgeArtisan struct{ AlwaysActive }

func (Card1121003StoneforgeArtisan) AbilityRequiresTap(trigger EffectTrigger) bool {
	return trigger == TriggerPerTurn
}

func (Card1121003StoneforgeArtisan) ID() string { return "1121003" }

func (Card1121003StoneforgeArtisan) Name() string { return "锻石工匠" }

func (Card1121003StoneforgeArtisan) PerTurnLabel(*CardInstance) string {
	return "消耗强化法术"
}

func (Card1121003StoneforgeArtisan) ValidateAbility(ctx *EffectContext, trigger EffectTrigger) error {
	if trigger == TriggerPerTurn && len(ctx.Engine.friendlySkillsIncludingBound(ctx.PlayerID, canReceiveSpellModifier)) == 0 {
		return fmt.Errorf("没有可强化的法术")
	}
	return nil
}

func (Card1121003StoneforgeArtisan) OnPerTurn(ctx *EffectContext) error {
	if ctx.Source == nil || ctx.Source.IsHorizontal {
		return fmt.Errorf("锻石工匠需要竖置才能消耗")
	}
	candidates := ctx.Engine.friendlySkillsIncludingBound(ctx.PlayerID, canReceiveSpellModifier)
	if len(candidates) == 0 {
		return fmt.Errorf("没有可强化的法术")
	}
	ctx.Engine.consumeCardForEffectWithTriggers(ctx.PlayerID, ctx.Source, nil, ctx.Source.Card.Number)
	ctx.Engine.SetPendingAction(ctx.PlayerID, "spell_power_bonus",
		"选择你的1个法术，本回合获得+2威",
		candidates, 1, 1,
		func(selected []string) {
			skill := ctx.Engine.findSkill(ctx.Engine.State.Players[ctx.PlayerID], firstSelected(selected))
			if !canReceiveSpellModifier(skill) {
				return
			}
			ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
				Type:             TempModSkillPowerBonus,
				SourceCardNumber: ctx.Source.Card.Number,
				SourceName:       ctx.Source.Card.Name,
				TargetInstanceID: skill.InstanceID,
				Amount:           2,
				ExpiresTurn:      ctx.Engine.State.TurnNumber,
			})
		})
	return nil
}
