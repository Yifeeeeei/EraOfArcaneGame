package game

func (Card3621107WillErosion) HasActiveExtraTarget(*CardInstance) bool { return true }

func (Card3621107WillErosion) SpellTargetGrant(ctx *EffectContext, skill *CardInstance, _ SpellTarget) SpellTargetGrant {
	if ctx.Source != skill {
		return SpellTargetGrant{}
	}
	return SpellTargetGrant{AllowSameExtraTarget: true, Pierce: ctx.Engine.redMoonActive(ctx.PlayerID)}
}
