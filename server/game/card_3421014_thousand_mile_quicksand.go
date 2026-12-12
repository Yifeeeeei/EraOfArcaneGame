package game

type Card3421014ThousandMileQuicksand struct{ AlwaysActive }

func (Card3421014ThousandMileQuicksand) ID() string { return "3421014" }

func (Card3421014ThousandMileQuicksand) Name() string { return "千里流沙" }

func (Card3421014ThousandMileQuicksand) OnMainSpellMiss(skill *CardInstance) {
	// Only the printed cooldown is waived. Other effects may have added
	// their own cooldown, and missing never untaps the spell.
	if skill.printedCooldownApplied == 0 {
		return
	}
	source := physicalSpellSource(skill)
	if remaining := source.Statuses[StatusCooldown] - skill.printedCooldownApplied; remaining > 0 {
		source.Statuses[StatusCooldown] = remaining
	} else {
		delete(source.Statuses, StatusCooldown)
	}
	skill.printedCooldownApplied = 0
}
