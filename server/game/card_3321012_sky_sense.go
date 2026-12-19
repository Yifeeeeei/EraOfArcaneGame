package game

type Card3321012SkySense struct{ AlwaysActive }

func (Card3321012SkySense) ID() string { return "3321012" }

func (Card3321012SkySense) Name() string { return "空天感应" }

func (Card3321012SkySense) HasActiveSpellStatModifier(card *CardInstance) bool {
	return abilityDurationActive(card)
}

func (Card3321012SkySense) ModifySpellStats(ctx *EffectContext, stats *SpellStats) {
	if ctx.ExtraData["purpose"] != string(skillPurposeAttack) {
		return
	}
	const bonus = 2
	stats.PowerOutsideFront += bonus
	target, ok := ctx.ExtraData["spell_target"].(SpellTarget)
	if !ok || target.Type != "unit" {
		return
	}
	defenderID := ctx.Engine.targetBoard(ctx.PlayerID, target)
	if !ctx.Engine.liveSeat(defenderID) {
		return
	}
	frontRow := ctx.Engine.State.Players[defenderID].GetFrontRow()
	// A row containing only hidden units can be ahead of the front.
	extraTargets := []SpellTarget{}
	if targets, ok := ctx.ExtraData["spell_targets"].([]SpellTarget); ok && len(targets) > 1 {
		extraTargets = targets[1:]
	}
	for _, unit := range ctx.Engine.spellHitUnits(ctx.PlayerID, defenderID, ctx.Target, target, extraTargets) {
		if unit.Position != nil && unit.Position.Row != frontRow {
			stats.PowerBonus += bonus
			return
		}
	}
}
