package game

type Card2021116ArcaneBomb struct{ AlwaysActive }

func (Card2021116ArcaneBomb) ID() string { return "2021116" }

func (Card2021116ArcaneBomb) Name() string { return "奥能炸弹" }

func (Card2021116ArcaneBomb) OnUseItem(ctx *EffectContext) error {
	e := ctx.Engine
	candidates := e.alliedUnits(ctx.PlayerID, true, nil)
	candidates = append(candidates, e.enemyUnits(ctx.PlayerID, true, func(card *CardInstance) bool {
		return card.Position != nil && e.isInSpellRangeOn(ctx.PlayerID, card.OwnerID, card.Position.Col, card.Position.Row, false)
	})...)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "arcane_bomb_target",
		"奥能炸弹:选择法力范围内1个单位造成2点伤害", candidates, 1, 1,
		func(selected []string) {
			target := ctx.Engine.findUnitByInstanceID(firstSelected(selected))
			if target != nil {
				ctx.DealDamage(target, 2)
			}
		})
	return nil
}
