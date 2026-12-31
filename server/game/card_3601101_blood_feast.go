package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card3601101BloodFeast struct{ AlwaysActive }

func (Card3601101BloodFeast) ID() string { return "3601101" }

func (Card3601101BloodFeast) Name() string { return "鲜血盛宴" }

func (Card3601101BloodFeast) AllowsFriendlySpellTarget() bool {
	return true
}

func (Card3601101BloodFeast) ValidateSpellTarget(ctx *EffectContext, target SpellTarget, targetUnit *CardInstance) error {
	if ctx == nil || target.Type != "unit" || targetUnit == nil || targetUnit.OwnerID != ctx.PlayerID {
		return fmt.Errorf("鲜血盛宴只能攻击友方单位")
	}
	return nil
}

func (Card3601101BloodFeast) OnSpellHit(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || ctx.Source.Card == nil || ctx.Source.Card.Number != "3601101" || !isOwnSpellHit(ctx) {
		return nil
	}
	choices := []map[string]any{
		{"instance_id": "gain_shadow", "name": "获得2暗", "zone": "choice", "side": "own"},
		{"instance_id": "heal_hero", "name": "人物回复1血", "zone": "choice", "side": "own"},
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "blood_feast_reward",
		"鲜血盛宴:选择命中奖励", choices, 1, 1,
		func(selected []string) {
			switch firstSelected(selected) {
			case "gain_shadow":
				ctx.Engine.State.Players[ctx.PlayerID].GainElements(map[string]int{model.ElementShadow: 2})
			case "heal_hero":
				hero := ctx.Engine.playerHeroCard(ctx.PlayerID)
				if hero != nil && hero.CurrentLife < maxLife(hero) {
					ctx.Engine.healUnit(hero, 1, ctx.Source)
				}
			}
		})
	return nil
}

func (Card3601101BloodFeast) bindingCost() map[string]int {
	return map[string]int{model.ElementShadow: 1}
}

func (b Card3601101BloodFeast) activationChoices(ctx *EffectContext) ([]map[string]any, string) {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if findSkillSlotCard(ps, ctx.Source.InstanceID) != ctx.Source {
		return nil, "只能绑定技能槽中的鲜血盛宴"
	}
	hero := ctx.Engine.playerHeroCard(ctx.PlayerID)
	if hero == nil {
		return nil, "没有可绑定的人物"
	}
	if !ctx.Engine.canPayCost(ps, b.bindingCost()) {
		return nil, "鲜血盛宴需要支付1暗绑定到人物"
	}
	return []map[string]any{candidateInfo(hero, "unit", "own")}, ""
}

func (b Card3601101BloodFeast) OnUltimate(ctx *EffectContext) error {
	candidates, reason := b.activationChoices(ctx)
	if len(candidates) == 0 {
		return fmt.Errorf("%s", reason)
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	cost := b.bindingCost()
	ctx.Engine.SetPendingActionWithError(ctx.PlayerID, "blood_feast_bind", "鲜血盛宴:支付1暗绑定到人物", candidates, 1, 1, cost, false, func(selected []string, data map[string]any) error {
		skill, slot := findSkillSlotByInstance(ps, ctx.Source.InstanceID)
		hero := ctx.Engine.playerHeroCard(ctx.PlayerID)
		if skill != ctx.Source || hero == nil || hero.InstanceID != firstSelected(selected) {
			return fmt.Errorf("invalid binding target")
		}
		if !ctx.Engine.payCostForAction(ps, cost, ActionMessage{Data: data}) {
			return fmt.Errorf("invalid payment")
		}
		ps.Skills[slot] = nil
		ctx.Source.SlotIndex = -1
		markTransferredBoundSkill(ctx.Source)
		hero.BoundSkills = append(hero.BoundSkills, ctx.Source)
		ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{"source": cardToInfo(ctx.Source), "target": cardToInfo(hero), "effect": "bind_existing_skill"}})
		return nil
	})
	return nil
}

func (e *Engine) playerHeroCard(playerID int) *CardInstance {
	ps := e.State.Players[playerID]
	if ps == nil {
		return nil
	}
	if ps.Hero != nil {
		return ps.Hero
	}
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			card := ps.Units[col][row]
			if card != nil && card.Card != nil && card.Card.IsHero() {
				return card
			}
		}
	}
	return nil
}
