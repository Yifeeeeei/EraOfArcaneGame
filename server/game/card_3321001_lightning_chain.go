package game

type Card3321001LightningChain struct{ AlwaysActive }

func (Card3321001LightningChain) ID() string { return "3321001" }

func (Card3321001LightningChain) Name() string { return "闪电链" }

func (Card3321001LightningChain) SpellDamage(ctx *EffectContext) int {
	return 1
}

func (Card3321001LightningChain) HasActiveExtraTarget(*CardInstance) bool { return true }

func (Card3321001LightningChain) SpellTargetGrant(ctx *EffectContext, skill *CardInstance, _ SpellTarget) SpellTargetGrant {
	return SpellTargetGrant{ExtraTargetIgnoreRange: ctx.Source == skill}
}
