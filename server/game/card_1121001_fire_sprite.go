package game

type Card1121001FireSprite struct{ AlwaysActive }

func (Card1121001FireSprite) ID() string { return "1121001" }

func (Card1121001FireSprite) Name() string { return "火焰精灵" }

func (Card1121001FireSprite) MatchesConsumption(ctx *EffectContext) bool {
	if ctx.Source == nil {
		return false
	}
	if ctx.Target != nil && ctx.Target != ctx.Source {
		return false
	}
	return true
}

func (b Card1121001FireSprite) OnConsume(ctx *EffectContext) error {
	if !b.MatchesConsumption(ctx) {
		return nil
	}
	return ApplyStatusToSelf(StatusBurn, 1)(ctx)
}
