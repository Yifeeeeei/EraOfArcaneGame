package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card4311103DancerTraki struct{ AlwaysActive }

func (Card4311103DancerTraki) ID() string   { return "4311103" }
func (Card4311103DancerTraki) Name() string { return "舞女 特拉奇" }

func (Card4311103DancerTraki) AbilityElementCost(trigger EffectTrigger) map[string]int {
	if trigger == TriggerUltimate {
		return map[string]int{model.ElementAir: 2}
	}
	return nil
}

func (b Card4311103DancerTraki) OnUltimate(ctx *EffectContext) error {
	e := ctx.Engine
	if !e.payCostForAction(e.State.Players[ctx.PlayerID], b.AbilityElementCost(TriggerUltimate), ActionMessage{Data: ctx.ExtraData}) {
		return fmt.Errorf("舞女 特拉奇需要支付2气")
	}
	choices := []map[string]any{
		{"instance_id": "draw", "name": "双方各抽2张", "zone": "choice"},
		{"instance_id": "discard", "name": "双方各弃2张", "zone": "choice"},
	}
	e.SetPendingAction(ctx.PlayerID, "traki_ultimate", "舞女 特拉奇:选择双方抽牌或弃牌", choices, 1, 1,
		func(selected []string) {
			if firstSelected(selected) == "draw" {
				e.runResolution("traki draws",
					func() { e.drawCards(ctx.PlayerID, 2) },
					func() { e.drawCards(ctx.OpponentID, 2) },
				)
				return
			}
			b.discard(ctx)
		})
	return nil
}

func (Card4311103DancerTraki) discard(ctx *EffectContext) {
	e := ctx.Engine
	var own, opposing []string
	choose := func(seat int, selection *[]string) {
		candidates := e.friendlyHandCards(seat, nil)
		count := min(2, len(candidates))
		if count == 0 {
			return
		}
		e.SetPendingAction(seat, "traki_discard", fmt.Sprintf("舞女 特拉奇:选择弃置%d张手牌", count),
			candidates, count, count, func(selected []string) { *selection = selected })
	}
	e.runResolution("traki discard",
		func() { choose(ctx.PlayerID, &own) },
		func() { choose(ctx.OpponentID, &opposing) },
		func() {
			for _, id := range own {
				e.discardFriendlyCandidate(ctx.PlayerID, id)
			}
			for _, id := range opposing {
				e.discardFriendlyCandidate(ctx.OpponentID, id)
			}
		},
	)
}
