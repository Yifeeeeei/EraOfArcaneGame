package game

type Card3421110CrushingStone struct{ AlwaysActive }

func (Card3421110CrushingStone) ID() string { return "3421110" }

func (Card3421110CrushingStone) Name() string { return "粉碎石破" }

func (Card3421110CrushingStone) ModifySkillContribution(ctx *EffectContext, stats *SpellStats) {
	if ctx == nil || ctx.ExtraData == nil || ctx.ExtraData["purpose"] != string(skillPurposeAttack) {
		return
	}
	target, _ := ctx.ExtraData["spell_target_unit"].(*CardInstance)
	// Suppressing petrification does not remove the layers on the target.
	if target != nil && target.Statuses[StatusPetrify] > 0 {
		stats.PowerBonus += 2
	}
}
