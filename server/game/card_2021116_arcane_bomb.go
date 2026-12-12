package game

import "fmt"

type Card2021116ArcaneBomb struct{ AlwaysActive }

func (Card2021116ArcaneBomb) ID() string { return "2021116" }

func (Card2021116ArcaneBomb) Name() string { return "奥能炸弹" }

func (Card2021116ArcaneBomb) ValidateItemUse(ctx *EffectContext) error {
	if len(ctx.Engine.frontRowEnemyCandidates(ctx.PlayerID)) == 0 {
		return fmt.Errorf("对方前排没有可选目标")
	}
	return nil
}

func (Card2021116ArcaneBomb) OnUseItem(ctx *EffectContext) error {
	candidates := ctx.Engine.frontRowEnemyCandidates(ctx.PlayerID)
	if len(candidates) != 0 {
		ctx.Engine.SetPendingAction(ctx.PlayerID, "arcane_bomb_target",
			"奥能炸弹:选择1个敌方前排单位造成2点伤害", candidates, 1, 1,
			func(selected []string) {
				target := ctx.Engine.selectedFrontRowEnemy(ctx.PlayerID, firstSelected(selected), candidates)
				if target != nil {
					ctx.DealDamage(target, 2)
				}
			})
	}
	return nil
}
