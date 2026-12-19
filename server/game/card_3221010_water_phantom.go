package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card3221010WaterPhantom struct{ AlwaysActive }

func (Card3221010WaterPhantom) ID() string { return "3221010" }

func (Card3221010WaterPhantom) Name() string { return "水幻影" }

func (Card3221010WaterPhantom) OnSpellCast(ctx *EffectContext) error {
	if !isFriendlySpellCast(ctx) || ctx.Target != nil {
		return nil
	}
	candidates := ctx.Engine.friendlyUnits(ctx.PlayerID, true, func(card *CardInstance) bool {
		if !card.Card.IsCompanion() || card.Card.Category != model.ElementWater || card.EnterTurn != ctx.Engine.State.TurnNumber {
			return false
		}
		// The original is a separate battlefield card and may itself pay for the copy.
		copy := &CardInstance{Card: card.Card, OwnerID: ctx.PlayerID}
		return ctx.Engine.canEffectEntry(ctx.PlayerID, copy, nil, nil)
	})
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "water_phantom_copy_target", "水幻影:选择本回合你召唤的1个水纹伙伴", candidates, 1, 1, func(selected []string) {
		target := selectedUnitFromCandidates(ctx.Engine, selected, candidates)
		if target == nil {
			return
		}
		e := ctx.Engine
		definition := *target.Card
		definition.Life = 1
		copy := e.newCardInstance(&definition, ctx.PlayerID, e.State.TurnNumber)
		copy.Statuses["水幻影复制"] = 1
		e.chooseEffectEntry(ctx.PlayerID, copy, nil, nil, "water_phantom_copy_position", "水幻影:选择复制体的入场位置",
			func(pos Position, materials []*CardInstance) error {
				if !e.unitInOwnerGrid(target, ctx.PlayerID) || target.Card.Category != model.ElementWater || target.EnterTurn != e.State.TurnNumber {
					return fmt.Errorf("水幻影的复制目标已不可用")
				}
				deaths := e.spendEntryDevour(ctx.PlayerID, materials)
				e.commitCompanionEntry(ctx.PlayerID, copy, pos, true, map[string]any{"via": "water_phantom"}, deaths...)
				return nil
			})
	})
	return nil
}
