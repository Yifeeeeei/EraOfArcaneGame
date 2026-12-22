package game

import (
	"fmt"
)

type Card3201002WinterComes struct{ AlwaysActive }

func (Card3201002WinterComes) ID() string { return "3201002" }

func (Card3201002WinterComes) Name() string { return "凛冬将至" }

func (Card3201002WinterComes) ValidateSkillUse(ctx *EffectContext, skill *CardInstance, purpose skillPurpose) error {
	if ctx.Source != skill {
		return nil
	}
	if winterComesPaymentBow(ctx) == nil {
		return fmt.Errorf("winter comes requires winter bow with 5 water counters")
	}
	return nil
}

// Use the actual host when bound. A copied or independently learned version
// can use a charged bow controlled by the caster.
func winterComesPaymentBow(ctx *EffectContext) *CardInstance {
	var fallback *CardInstance
	for _, equipment := range ctx.Engine.State.Players[ctx.PlayerID].Equipment {
		if equipment == nil || equipment.Card.Number != "2211002" {
			continue
		}
		charged := equipment.Statuses[winterBowWaterMark] >= 5
		if cardInstanceInSlice(equipment.BoundSkills, ctx.Source) {
			if charged {
				return equipment
			}
			return nil
		}
		if charged && fallback == nil {
			fallback = equipment
		}
	}
	return fallback
}

// Field observers see every cast. Spend the marks only for the skill that
// was actually committed, including defense and reinforcement uses.
func (Card3201002WinterComes) OnSkillUseCommitted(ctx *EffectContext) {
	if bow := winterComesPaymentBow(ctx); bow != nil {
		bow.Statuses[winterBowWaterMark] -= 5
	}
}
