package game

type Card1521108ContradictoryKnight struct{ AlwaysActive }

func (Card1521108ContradictoryKnight) ID() string { return "1521108" }

func (Card1521108ContradictoryKnight) Name() string { return "矛盾的骑士" }

func (Card1521108ContradictoryKnight) OnDeath(ctx *EffectContext) error {
	if ctx.Source == nil || ctx.Source.Card == nil {
		return nil
	}
	knight := ctx.Engine.State.Players[ctx.PlayerID].graveyardCard(ctx.Source.InstanceID)
	if knight == nil {
		return nil
	}
	reduced := *knight.Card
	reduced.Life = max(reduced.Life-1, 0)
	if reduced.Life == 0 {
		knight.Card = &reduced
		knight.CurrentLife = 0
		return nil
	}
	opponentID := ctx.OpponentID
	candidates := ctx.Engine.friendlyEmptyUnitPositions(opponentID)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(opponentID, "contradictory_knight_summon",
		"矛盾的骑士:选择位置为你召唤此卡", candidates, 1, 1,
		func(selected []string) {
			pos, ok := positionFromSelectionID(firstSelected(selected))
			if !ok || !pos.Valid() {
				return
			}
			opponent := ctx.Engine.State.Players[opponentID]
			if opponent.Units[pos.Col][pos.Row] != nil {
				return
			}
			if !ctx.Engine.removeCardFromGraveyard(ctx.PlayerID, knight) {
				return
			}
			knight.Card = &reduced
			knight.CurrentLife = maxLife(knight)
			ctx.Engine.commitCompanionEntry(opponentID, knight, pos, true, nil)
		})
	return nil
}
