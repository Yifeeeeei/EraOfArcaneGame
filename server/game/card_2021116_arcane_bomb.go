package game

import "fmt"

type Card2021116ArcaneBomb struct{ AlwaysActive }

func (Card2021116ArcaneBomb) ID() string { return "2021116" }

func (Card2021116ArcaneBomb) Name() string { return "奥能炸弹" }

func (Card2021116ArcaneBomb) ValidateItemUse(ctx *EffectContext) error {
	if len(arcaneBombTargets(ctx)) == 0 {
		return fmt.Errorf("对方前排没有可选目标")
	}
	return nil
}

func (Card2021116ArcaneBomb) OnUseItem(ctx *EffectContext) error {
	candidates := arcaneBombTargets(ctx)
	if len(candidates) != 0 {
		ctx.Engine.SetPendingAction(ctx.PlayerID, "arcane_bomb_target",
			"奥能炸弹:选择1个敌方前排单位造成2点伤害", candidates, 1, 1,
			func(selected []string) {
				e := ctx.Engine
				target := e.findUnitByInstanceID(firstSelected(selected))
				if target != nil && e.isEnemy(ctx.PlayerID, target.OwnerID) && isCurrentFrontRowUnit(e.State.Players[target.OwnerID], target) {
					ctx.DealDamage(target, 2)
				}
			})
	}
	return nil
}

func arcaneBombTargets(ctx *EffectContext) []map[string]any {
	e := ctx.Engine
	return e.enemyUnits(ctx.PlayerID, true, func(card *CardInstance) bool {
		return isCurrentFrontRowUnit(e.State.Players[card.OwnerID], card)
	})
}
