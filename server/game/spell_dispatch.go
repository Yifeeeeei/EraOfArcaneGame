package game

// dispatchPreparedSpell is shared by paid, free and virtual casts. Payment,
// readiness and target preparation have already succeeded. Every cast now
// uses the same counter -> defense/hit -> continuation protocol.
func (e *Engine) dispatchPreparedSpell(spell *SpellCast, data map[string]any, virtual bool) {
	playerID, skill, target := spell.AttackerID, spell.Skill, spell.Target
	e.capturePriorSpellCasts(spell)
	// Count each paid use once, even if a later counter cancels the attack.
	// Snapshot the main attack first so a same-number boost cannot buff it.
	for _, boost := range spell.BoostSkills {
		e.recordSpellUse(playerID, boost, false)
	}
	if isSorcerySkill(skill.Card) {
		resolve := func() {
			e.runResolution("sorcery", func() {
				if e.shouldResolveSorceryHit(skill) {
					e.resolveSpellHit(playerID, skill, target, spell.BoostSkills, spell.ExtraTargets)
				}
			}, func() {
				if !virtual {
					e.removeStoredArchmageStaffSkillAfterUse(playerID, skill)
					e.notifySorceryResolved(playerID, skill)
				}
				e.finishSkillUses(append([]*CardInstance{skill}, spell.BoostSkills...)...)
			})
		}
		if !e.triggerSpellCastFieldEffectsWithContinuation(playerID, skill, data, resolve) {
			resolve()
		}
		return
	}
	e.State.PendingSpell = spell
	continueSpell := func() {
		if e.State.PendingSpell == nil {
			return
		}
		if !e.spellAllowsDefense(playerID, target) {
			e.resolvePendingSpellHit()
			return
		}
		e.openDefenseWindow()
	}
	resumeDefense := func() {
		if e.spellAllowsDefense(playerID, target) {
			e.State.ResumePhase = PhaseDefenseWindow
		}
	}
	afterBoostCounters := func() {
		if e.State.PendingSpell != spell {
			return
		}
		if e.promptDispelAttackBoost(spell, spell.BoostSkills, continueSpell) {
			resumeDefense()
			return
		}
		continueSpell()
	}
	continueAfterCounters := func() {
		if e.promptAttackBoostSpellCastCounters(playerID, spell.BoostSkills, afterBoostCounters) {
			resumeDefense()
			return
		}
		afterBoostCounters()
	}
	if e.triggerSpellCastFieldEffectsWithContinuation(playerID, skill, data, continueAfterCounters) {
		resumeDefense()
		return
	}
	continueAfterCounters()
}

// Cast entry points record the use before dispatching triggers. Keep that public
// count intact, but preserve the earlier-use count for this spell's resolution.
func (e *Engine) capturePriorSpellCasts(spell *SpellCast) {
	count := max(0, spellCastByNumberThisTurn(e.State.Players[spell.AttackerID], spell.Skill.Card.Number)-1)
	spell.priorSameNumberCasts = &count
}
