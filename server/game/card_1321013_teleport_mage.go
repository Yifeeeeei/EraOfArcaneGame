package game

import "fmt"

type Card1321013TeleportMage struct{ AlwaysActive }

func (Card1321013TeleportMage) ID() string { return "1321013" }

func (Card1321013TeleportMage) Name() string { return "传送法师" }

func (Card1321013TeleportMage) activationChoices(ctx *EffectContext) ([]map[string]any, string) {
	return ctx.Engine.friendlyUnits(ctx.PlayerID, true, nil), "没有可移动单位"
}

func (b Card1321013TeleportMage) OnPerTurn(ctx *EffectContext) error {
	e, id := ctx.Engine, ctx.PlayerID
	units, _ := b.activationChoices(ctx)
	if len(units) == 0 {
		return fmt.Errorf("没有可移动单位")
	}
	e.SetPendingAction(id, "teleport_mage_unit", "传送法师 · 选择移动的友方单位", units, 1, 1, func(ids []string) {
		if u := selectedUnitFromCandidates(e, ids, units); u != nil {
			e.chooseMoveOrSwap(id, u, "teleport_mage_position", "传送法师")
		}
	})
	if pa := e.State.PendingAction; pa != nil && pa.Type == "teleport_mage_unit" {
		pa.previewContinuation = true
	}
	return nil
}

func (e *Engine) moveOrSwapCells(player int, unit *CardInstance) []map[string]any {
	if unit == nil || unit.Position == nil {
		return nil
	}
	var cells []map[string]any
	for _, c := range e.allUnitPositionsForPlayer(player, player) {
		pos := c["position"].(Position)
		if pos == *unit.Position {
			continue
		}
		c["name"] = "移动到空位"
		if other := e.State.Players[player].Units[pos.Col][pos.Row]; other != nil {
			c["name"] = "与" + other.Card.Name + "交换"
		}
		cells = append(cells, c)
	}
	return cells
}

func (e *Engine) chooseMoveOrSwap(player int, unit *CardInstance, kind, name string) {
	cells := e.moveOrSwapCells(player, unit)
	if len(cells) == 0 {
		return
	}
	e.SetPendingAction(player, kind, name+" · 为"+unit.Card.Name+"选择移动或交换位置", cells, 1, 1, func(ids []string) {
		if pos, ok := positionFromSelectionID(firstSelected(ids)); ok {
			e.moveOrSwapUnitToPosition(player, unit.InstanceID, pos)
		}
	})
}
