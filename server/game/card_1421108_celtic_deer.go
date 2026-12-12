package game

type Card1421108CelticDeer struct{ AlwaysActive }

func (Card1421108CelticDeer) ID() string { return "1421108" }

func (Card1421108CelticDeer) Name() string { return "凯尔特灵鹿" }

func (Card1421108CelticDeer) MatchesSpellCast(ctx *EffectContext) bool {
	if ctx == nil || ctx.Source == nil || !triggeredTurnAvailable(ctx.Source) || ctx.Target == nil || ctx.Target.Card == nil {
		return false
	}
	if !ctx.Target.Card.IsSkill() || !hasCardTag(ctx.Target.Card, "灵媒") {
		return false
	}
	return true
}

func (b Card1421108CelticDeer) OnSpellCast(ctx *EffectContext) error {
	if !b.MatchesSpellCast(ctx) {
		return nil
	}
	if !useTriggeredTurn(ctx.Source) {
		return nil
	}
	ctx.Engine.resetCard(ctx.Source)
	return nil
}
