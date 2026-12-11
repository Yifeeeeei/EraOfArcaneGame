package game

import (
	"eraofarcane/model"
)

type Card1121109DivineFireRider struct{ AlwaysActive }

func (Card1121109DivineFireRider) ID() string { return "1121109" }

func (Card1121109DivineFireRider) Name() string { return "神火兽骑手" }

func (Card1121109DivineFireRider) OnEnter(ctx *EffectContext) error {
	choices := []map[string]any{
		{"instance_id": "power", "name": "火焰法术+2威", "zone": "choice", "side": "own"},
		{"instance_id": "attack", "name": "火焰法术+1攻", "zone": "choice", "side": "own"},
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "divine_fire_rider_spell_bonus",
		"神火兽骑手:选择你的火焰法术直到下个回合结束获得的效果", choices, 1, 1,
		func(selected []string) {
			switch firstSelected(selected) {
			case "power":
				ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
					Type:              TempModSkillPowerBonus,
					Element:           model.ElementFire,
					Amount:            2,
					ExpiresAtTurnEnd:  true,
					ExpiresOnPlayerID: ctx.OpponentID,
				})
			case "attack":
				ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
					Type:              TempModCurrentTurnElementDamage,
					Element:           model.ElementFire,
					Amount:            1,
					ExpiresAtTurnEnd:  true,
					ExpiresOnPlayerID: ctx.OpponentID,
				})
			}
		})
	return nil
}
