package game

import (
	"fmt"

	"eraofarcane/model"
)

type Card4311003Muling struct{ AlwaysActive }

func (Card4311003Muling) ID() string { return "4311003" }

func (Card4311003Muling) Name() string { return "掌门 穆伶" }

func (Card4311003Muling) ValidateAbility(ctx *EffectContext, _ EffectTrigger) error {
	if len(ctx.Engine.mulingCandidates(ctx.PlayerID)) == 0 {
		return fmt.Errorf("穆伶需要双方各有一个法力范围内的伙伴，并能支付入场费用差值")
	}
	return nil
}

func (Card4311003Muling) OnUltimate(ctx *EffectContext) error {
	e, id := ctx.Engine, ctx.PlayerID
	e.queuePendingAction(&PendingAction{
		PlayerID: id, Type: "muling_return", Prompt: "选择双方各1个伙伴，支付入场费用差值的大气，将它们移回手牌",
		Candidates: e.mulingCandidates(id), MinSelect: 2, MaxSelect: 2,
		Refresh: func(pa *PendingAction) { pa.Candidates = e.mulingCandidates(id) },
		CallbackErr: func(selected []string, data map[string]any) error {
			first, second := e.findUnitByInstanceID(selected[0]), e.findUnitByInstanceID(selected[1])
			if first == nil || second == nil || e.sameTeam(first.OwnerID, second.OwnerID) {
				return fmt.Errorf("请选择双方各1个伙伴")
			}
			if e.isEnemy(id, first.OwnerID) {
				first, second = second, first
			}
			return e.resolveMulingPayment(id, first, second, data)
		},
	})
	return nil
}

func mulingCost(a, b *CardInstance) map[string]int {
	return map[string]int{model.ElementAir: abs(a.Card.TotalCost() - b.Card.TotalCost())}
}

// Include only companions with a payable counterpart. Both allied boards
// share the same side for this two-sided choice, while keeping their owner IDs.
func (e *Engine) mulingCandidates(playerID int) []map[string]any {
	enemies := e.enemyUnitsInSpellRange(playerID)
	var candidates []map[string]any
	eligible := make(map[*CardInstance]bool)
	for _, seat := range e.teamSeats(playerID) {
		for _, column := range e.State.Players[seat].Units {
			for _, friend := range column {
				if friend == nil || !friend.Card.IsCompanion() {
					continue
				}
				for _, enemy := range enemies {
					if enemy.Card.IsCompanion() && e.canPayCost(e.State.Players[playerID], mulingCost(friend, enemy)) {
						eligible[friend], eligible[enemy] = true, true
					}
				}
				if eligible[friend] {
					candidates = append(candidates, candidateInfo(friend, "unit", "own"))
				}
			}
		}
	}
	for _, enemy := range enemies {
		if eligible[enemy] {
			candidates = append(candidates, candidateInfo(enemy, "unit", "enemy"))
		}
	}
	return candidates
}

func (e *Engine) resolveMulingPayment(playerID int, friend, enemy *CardInstance, data map[string]any) error {
	ps := e.State.Players[playerID]
	cost := mulingCost(friend, enemy)
	if !e.canPayCost(ps, cost) {
		return fmt.Errorf("穆伶绝技费用不足，请重新选择伙伴")
	}
	pay := func(_ []string, choice map[string]any) error {
		if !e.payCostForAction(ps, cost, ActionMessage{Data: choice}) {
			return fmt.Errorf("穆伶绝技支付无效")
		}
		e.returnUnitToHand(friend, friend.OwnerID)
		e.returnUnitToHand(enemy, enemy.OwnerID)
		return nil
	}
	if data["payment"] != nil || cost[model.ElementAir] == 0 ||
		(ps.Elements[model.ElementArcane] == 0 && (!e.playerHasLightWildcard(ps) || ps.Elements[model.ElementLight] == 0)) {
		return pay(nil, data)
	}
	e.queuePendingAction(&PendingAction{
		PlayerID: playerID, Type: "muling_payment", Prompt: "穆伶：支付两名伙伴的入场费用差值",
		Candidates: []map[string]any{candidateInfo(enemy, "unit", "enemy")}, MinSelect: 1, MaxSelect: 1, Cost: cost,
		Available: func() bool {
			return e.unitInOwnerGrid(friend, friend.OwnerID) && e.unitInOwnerGrid(enemy, enemy.OwnerID)
		},
		CallbackErr: pay,
	})
	return nil
}

func (e *Engine) returnUnitToHand(unit *CardInstance, ownerID int) {
	if unit == nil || unit.OwnerID != ownerID || unit.Position == nil || !unit.Position.Valid() {
		return
	}
	ps := e.State.Players[ownerID]
	if ps.Units[unit.Position.Col][unit.Position.Row] != unit {
		return
	}
	ps.Units[unit.Position.Col][unit.Position.Row] = nil
	unit = e.leaveBattlefield(unit)
	unit.IsHorizontal = true
	e.addCardToHand(ownerID, unit)
	e.emit(GameEvent{
		Type:   "unit_returned",
		Player: -1,
		Data: map[string]any{
			"player": ownerID,
			"card":   cardToInfo(unit),
		},
	})
}
