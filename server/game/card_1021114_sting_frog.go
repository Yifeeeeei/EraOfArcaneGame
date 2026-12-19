package game

type Card1021114StingFrog struct{ AlwaysActive }

func (Card1021114StingFrog) ID() string { return "1021114" }

func (Card1021114StingFrog) Name() string { return "蛰蛙" }

func (Card1021114StingFrog) MatchesSpellCast(ctx *EffectContext) bool {
	if ctx == nil || ctx.Engine == nil || ctx.Target == nil || ctx.Target.Card == nil || !ctx.Target.Card.IsSkill() || !isFriendlySpellCast(ctx) {
		return false
	}
	if !hasCardTag(ctx.Target.Card, "驱动") && !hasCardTag(ctx.Target.Card, "聚能") {
		return false
	}
	return true
}

func (b Card1021114StingFrog) OnSpellCast(ctx *EffectContext) error {
	if !b.MatchesSpellCast(ctx) {
		return nil
	}
	ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
		Type:        TempModSkillPowerBonus,
		Amount:      1,
		ExpiresTurn: ctx.Engine.State.TurnNumber,
	})
	return nil
}

var _ OnSpellCastBehavior = Card1021114StingFrog{}
