package game

type Card3521001Healing struct{ AlwaysActive }

func (Card3521001Healing) ID() string { return "3521001" }

func (Card3521001Healing) Name() string { return "治疗术" }

func (Card3521001Healing) AllowsFriendlySpellTarget() bool {
	return true
}

func (Card3521001Healing) OnSpellHit(ctx *EffectContext) error {
	if !isOwnSpellHit(ctx) {
		return nil
	}
	target := ctx.Target
	if target == nil || !ctx.Engine.sameTeam(target.OwnerID, ctx.PlayerID) {
		return nil
	}
	ctx.Engine.healUnit(target, 2, ctx.Source)
	ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
		"source": cardToInfo(ctx.Source),
		"target": cardToInfo(target),
		"effect": "heal",
		"amount": 2,
	}})
	return nil
}
