package game

type Card3111101FlameInferno struct{ AlwaysActive }

func (Card3111101FlameInferno) ID() string { return "3111101" }

func (Card3111101FlameInferno) Name() string { return "火炎炼狱" }

func (Card3111101FlameInferno) OnSpellHit(ctx *EffectContext) error {
	if !isOwnSpellHit(ctx) {
		return nil
	}
	if ctx == nil || ctx.Engine == nil || ctx.ExtraData == nil {
		return nil
	}
	power := intFromData(ctx.ExtraData, "power", 0)
	burn := flameInfernoBurn(power, 0)
	if burn <= 0 {
		return nil
	}
	applyFlameInfernoBurn(ctx, spellHitAffectedUnitsFromData(ctx), burn, false)
	return nil
}

func (Card3111101FlameInferno) MatchesSpellBattle(ctx *EffectContext) bool {
	if ctx == nil || ctx.Engine == nil || ctx.ExtraData["attack_skill"] != ctx.Source || !boolFromData(ctx.ExtraData, "defense_success") {
		return false
	}
	return true
}

func (b Card3111101FlameInferno) OnDefend(ctx *EffectContext) error {
	if !b.MatchesSpellBattle(ctx) {
		return nil
	}
	power := intFromData(ctx.ExtraData, "attack_power", 0)
	defense := intFromData(ctx.ExtraData, "defense_power", 0)
	burn := flameInfernoBurn(power, defense)
	spell := ctx.Engine.State.PendingSpell
	if burn == 0 || spell == nil {
		return nil
	}
	applyFlameInfernoBurn(ctx, ctx.Engine.spellAffectedUnits(ctx.OpponentID, ctx.Source, spell.Target), burn, true)
	return nil
}

func applyFlameInfernoBurn(ctx *EffectContext, units []*CardInstance, amount int, defended bool) {
	var targets []string
	for _, unit := range units {
		if unit != nil && (defended || unit.CurrentLife > 0) && ctx.Engine.addStatus(unit, StatusBurn, amount) {
			targets = append(targets, unit.InstanceID)
		}
	}
	if len(targets) > 0 {
		ctx.Engine.emitLegendaryVFX("inferno_burn", map[string]any{
			"target_ids": targets, "amount": amount, "defended": defended,
		})
	}
}

func flameInfernoBurn(power, defense int) int {
	return max(0, power/8-max(0, defense-power)/4)
}
