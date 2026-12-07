package game

import (
	"fmt"
)

type Card2521102MoonlightDust struct{ AlwaysActive }

func (Card2521102MoonlightDust) ID() string { return "2521102" }

func (Card2521102MoonlightDust) Name() string { return "月霞之尘" }

func (Card2521102MoonlightDust) OnUseItem(ctx *EffectContext) error {
	choices := make([]map[string]any, 0, 2)
	if ctx.Engine.hasEnemySetCounter(ctx.PlayerID) {
		choices = append(choices, map[string]any{"instance_id": "destroy_counters", "name": "摧毁敌方盖放的所有卡牌", "zone": "choice", "side": "own"})
	}
	if len(ctx.Engine.unitsWithStealth()) > 0 {
		choices = append(choices, map[string]any{"instance_id": "remove_stealth", "name": "使场上所有单位失去隐蔽", "zone": "choice", "side": "own"})
	}
	if len(choices) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "moonlight_dust_mode",
		"月霞之尘:选择1项效果", choices, 1, 1,
		func(selected []string) {
			switch firstSelected(selected) {
			case "destroy_counters":
				ctx.Engine.destroyEnemySetCounters(ctx.PlayerID)
			case "remove_stealth":
				for _, unit := range ctx.Engine.unitsWithStealth() {
					delete(unit.Statuses, StatusStealth)
				}
			}
		})
	return nil
}

func (Card2521102MoonlightDust) ValidateItemUse(ctx *EffectContext) error {
	e, playerID := ctx.Engine, ctx.PlayerID
	if !e.hasEnemySetCounter(playerID) && len(e.unitsWithStealth()) == 0 {
		return fmt.Errorf("月霞之尘需要敌方有盖牌或场上有隐蔽单位")
	}
	return nil
}

func (e *Engine) hasEnemySetCounter(playerID int) bool {
	for _, seat := range e.enemySeats(playerID) {
		for _, card := range e.State.Players[seat].Equipment {
			if card != nil && card.IsSetCounter {
				return true
			}
		}
	}
	return false
}

func (e *Engine) destroyEnemySetCounters(playerID int) {
	for _, seat := range e.enemySeats(playerID) {
		for i, card := range e.State.Players[seat].Equipment {
			if card != nil && card.IsSetCounter {
				e.moveEquipmentToGraveyard(seat, i, card)
			}
		}
	}
}

func (e *Engine) unitsWithStealth() []*CardInstance {
	var result []*CardInstance
	for _, player := range e.State.Players {
		for _, col := range player.Units {
			for _, unit := range col {
				if unit != nil && unit.Statuses[StatusStealth] > 0 {
					result = append(result, unit)
				}
			}
		}
	}
	return result
}
