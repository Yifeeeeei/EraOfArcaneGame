package game

// Finishing a use may itself open a choice. Callers include it in a resolution
// frame, so the next spell/turn step cannot overtake that choice.
type SkillUseFinishedBehavior interface {
	HasActiveSkillUseFinished(*CardInstance) bool
	OnSkillUseFinished(*EffectContext)
}

func (AlwaysActive) HasActiveSkillUseFinished(*CardInstance) bool { return true }

// Cleanup is lifecycle bookkeeping, and still runs when effects are petrified.
type SkillUseCleanupBehavior interface{ ClearSkillUseState(*CardInstance) }

type FieldSpellUseFinishedBehavior interface {
	HasActiveSkillUseFinished(*CardInstance) bool
	OnFieldSpellUseFinished(*EffectContext, *CardInstance)
}

type OwnSkillUseFinishedBehavior interface {
	HasActiveSkillUseFinished(*CardInstance) bool
	OnOwnSkillUseFinished(*EffectContext, *CardInstance)
}

func (e *Engine) notifyOwnSkillUseFinished(skill *CardInstance) {
	if physical := physicalSpellSource(skill); physical == nil || physical.Card == nil || !physical.Card.IsSkill() {
		return
	}
	for _, source := range e.ruleSources(e.State.Players[skill.OwnerID]) {
		if b, ok := cardBehavior(source).(OwnSkillUseFinishedBehavior); ok && b.HasActiveSkillUseFinished(source) {
			b.OnOwnSkillUseFinished(e.skillContext(skill.OwnerID, source), skill)
		}
	}
}

// Reactions resolve outside the attack's main and boost lists. Their owner's
// draw (including a replacement choice) must finish before combat continues.
func (e *Engine) finishSkillReaction(skill *CardInstance, resume func()) {
	e.runResolution("finish skill reaction", func() { e.notifyOwnSkillUseFinished(skill) }, resume)
}

func (e *Engine) finishSkillUses(skills ...*CardInstance) {
	seen := map[*CardInstance]bool{}
	for _, skill := range skills {
		if skill == nil || seen[skill] {
			continue
		}
		seen[skill] = true
		skill.printedCooldownApplied = 0
		if b, ok := cardBehavior(skill).(SkillUseCleanupBehavior); ok {
			b.ClearSkillUseState(skill)
		}
		if b, ok := cardBehavior(skill).(SkillUseFinishedBehavior); ok && b.HasActiveSkillUseFinished(skill) && !e.hasEffectiveStatus(skill, StatusPetrify) {
			b.OnSkillUseFinished(e.skillContext(skill.OwnerID, skill))
		}
		e.notifyOwnSkillUseFinished(skill)
		if isCombatSpellCard(skill.Card) || isSpellScrollCard(skill.Card) && !isSorcerySkill(skill.Card) {
			for _, seat := range e.enemySeats(skill.OwnerID) {
				for _, source := range e.ruleSources(e.State.Players[seat]) {
					if b, ok := cardBehavior(source).(FieldSpellUseFinishedBehavior); ok &&
						!e.hasEffectiveStatus(source, StatusPetrify) && b.HasActiveSkillUseFinished(source) {
						b.OnFieldSpellUseFinished(e.skillContext(seat, source), skill)
					}
				}
			}
		}
		skill.usePayment = nil
	}
}
