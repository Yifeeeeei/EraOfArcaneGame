package game

import ()

type Card4011002NoFace struct{ AlwaysActive }

func (Card4011002NoFace) ID() string { return "4011002" }

func (Card4011002NoFace) Name() string { return "\"无面\"" }

func (Card4011002NoFace) MatchesUnitEntry(ctx *EffectContext) bool {
	return ctx.Target != nil && ctx.Source != nil && ctx.Target.OwnerID == ctx.PlayerID
}

func (b Card4011002NoFace) OnUnitEnter(ctx *EffectContext) error {
	if !b.MatchesUnitEntry(ctx) {
		return nil
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	for _, c := range ctx.Engine.getAllFieldCards(ps) {
		if c == ctx.Target {
			continue
		}
		if c.Card.Category == ctx.Target.Card.Category && ps.Hero != nil {
			ctx.DealDamage(ps.Hero, 1)
			ctx.Engine.emit(GameEvent{
				Type:   "effect_trigger",
				Player: -1,
				Data: map[string]any{
					"source": cardToInfo(ctx.Source),
					"effect": "same_element_penalty",
					"damage": 1,
				},
			})
			return nil
		}
	}
	return nil
}
