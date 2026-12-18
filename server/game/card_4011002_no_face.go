package game

type Card4011002NoFace struct{ AlwaysActive }

func (Card4011002NoFace) ID() string { return "4011002" }

func (Card4011002NoFace) Name() string { return "\"无面\"" }

func (Card4011002NoFace) IsPrayerAbility() bool { return true }

func (Card4011002NoFace) OnPerTurn(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	seen := make(map[string]bool)
	for _, c := range ctx.Engine.getAllFieldCards(ps) {
		if seen[c.Card.Category] {
			ctx.DealDamage(ps.Hero, 1)
			return nil
		}
		seen[c.Card.Category] = true
	}
	return nil
}
