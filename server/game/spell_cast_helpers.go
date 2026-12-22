package game

func isFriendlySpellCast(ctx *EffectContext) bool {
	event := ctx.SpellEvent()
	return !event.CasterKnown || ctx != nil && event.Caster == ctx.PlayerID
}
func isEnemySpellCast(ctx *EffectContext) bool {
	event := ctx.SpellEvent()
	return event.CasterKnown && ctx != nil && (ctx.Engine == nil && event.Caster != ctx.PlayerID ||
		ctx.Engine != nil && ctx.Engine.isEnemy(ctx.PlayerID, event.Caster))
}
func isSpellBeingCast(ctx *EffectContext) bool         { return ctx != nil && ctx.Target == nil }
func spellUsePurpose(ctx *EffectContext) skillPurpose  { return ctx.SpellEvent().Purpose }
func spellCastSourceElement(ctx *EffectContext) string { return ctx.SpellEvent().Element }
func isFriendlySpellHit(ctx *EffectContext) bool       { return isFriendlySpellCast(ctx) }
func spellCasterFromData(ctx *EffectContext) (int, bool) {
	event := ctx.SpellEvent()
	return event.Caster, event.CasterKnown
}
func isOwnSpellHit(ctx *EffectContext) bool {
	return ctx != nil && ctx.SpellEvent().Spell != nil && ctx.SpellEvent().Spell == ctx.Source
}

func (e *Engine) triggerSpellUseFieldEffectsWithContinuation(casterID int, source *CardInstance, extraData map[string]any, afterDone func()) bool {
	runFieldEffects := func() bool {
		fieldData := cloneExtraData(extraData)
		fieldData["skip_counter_traps"] = true
		e.triggerSpellObservers(TriggerOnSpellCast, casterID, source, fieldData)
		if e.State.PendingAction == nil {
			return false
		}
		e.continueAfterPendingAction(afterDone)
		return true
	}

	if e.State.PendingAction != nil {
		e.continueAfterPendingAction(func() {
			if !runFieldEffects() && afterDone != nil {
				afterDone()
			}
		})
		return true
	}
	return runFieldEffects()
}

func (e *Engine) triggerSpellCastFieldEffectsWithContinuation(casterID int, source *CardInstance, extraData map[string]any, afterDone func()) bool {
	runFieldEffectsAndCounters := func() bool {
		suppressesOpponentResponses := spellSuppressesOpponentResponses(source)
		fieldData := cloneExtraData(extraData)
		fieldData["skip_counter_traps"] = true

		spell := e.State.PendingSpell
		var bloodSandMarks map[*CardInstance]int
		if spell != nil && spell.Skill == source && spell.AttackerID == casterID {
			for _, card := range append([]*CardInstance{spell.Skill}, spell.BoostSkills...) {
				if _, ok := cardBehavior(card).(Card3411102BloodSandArray); ok {
					if bloodSandMarks == nil {
						bloodSandMarks = make(map[*CardInstance]int)
					}
					bloodSandMarks[card] = card.Statuses[bloodSandArrayMarkerStatus]
				}
			}
		}

		e.triggerSpellObservers(TriggerOnSpellCast, casterID, source, fieldData)

		promptCounters := func() bool {
			counterData := extraData
			if e.State.PendingSpell == spell && len(bloodSandMarks) > 0 &&
				e.refreshBloodSandCastPower(spell, bloodSandMarks) {
				// The original spell_cast event describes the declaration, not
				// the result of observers. Do not mutate its payload.
				counterData = cloneExtraData(extraData)
				counterData["power"] = spell.TotalPower
				counterData["power_sources"] = spell.PowerSources
			}
			counters := spellCastCounterCandidates(e, casterID, source, counterData, suppressesOpponentResponses)
			return e.promptCounterTrapQueue(counters, TriggerOnSpellCast, source, counterData, afterDone)
		}

		if e.State.PendingAction != nil {
			e.continueAfterPendingAction(func() {
				if !promptCounters() && afterDone != nil {
					afterDone()
				}
			})
			return true
		}

		return promptCounters()
	}

	if e.State.PendingAction != nil {
		e.continueAfterPendingAction(func() {
			if !runFieldEffectsAndCounters() && afterDone != nil {
				afterDone()
			}
		})
		return true
	}

	return runFieldEffectsAndCounters()
}

func spellCastCounterCandidates(e *Engine, casterID int, source *CardInstance, extraData map[string]any, suppressOpponent bool) []*CardInstance {
	counters := e.eligibleCounterTraps(casterID, TriggerOnSpellCast, source, extraData)
	for _, seat := range e.teamSeats(casterID) {
		if seat != casterID {
			counters = append(counters, e.eligibleCounterTraps(seat, TriggerOnSpellCast, source, extraData)...)
		}
	}
	if !suppressOpponent {
		counters = append(counters, e.enemyCounterTraps(casterID, TriggerOnSpellCast, source, extraData)...)
	}
	return counters
}

func (e *Engine) triggerSpellHitEffects(t EffectTrigger, caster int, skill, target *CardInstance, data map[string]any, combat bool) {
	if combat && e.manualTriggerOrder() {
		e.triggerSpellObservers(t, caster, skill, data, e.cardTriggers(t, skill, target, data)...)
		return
	}
	e.triggerEffects(t, skill, target, data)
	if combat {
		e.triggerSpellObservers(t, caster, skill, data)
	}
}

func (e *Engine) triggerSpellObservers(trigger EffectTrigger, caster int, skill *CardInstance, data map[string]any, group ...orderedTrigger) {
	// Only the main attack can suppress responses. Its restriction follows
	// the entire battle, including boosts and the defender's own casts.
	attacker, attack := caster, skill
	if spell := e.State.PendingSpell; spell != nil {
		attacker, attack = spell.AttackerID, spell.Skill
	} else if boolFromData(data, "boost_use") || boolFromData(data, "defense_use") {
		attack = nil
	}
	suppress := spellSuppressesOpponentResponses(attack)
	manual := e.manualTriggerOrder()
	observe := func(seat int) {
		if manual {
			group = append(group, e.fieldTriggers(trigger, seat, skill, data)...)
		} else {
			e.triggerFieldEffectsWithData(trigger, seat, skill, data)
		}
	}
	if !suppress || e.sameTeam(attacker, caster) {
		observe(caster)
	}
	for _, seat := range e.livingSeats() {
		if seat != caster && (!suppress || e.sameTeam(attacker, seat)) {
			observe(seat)
		}
	}
	if manual {
		e.runTriggerGroup(triggerLabel(trigger), group)
	}
}

func cloneExtraData(data map[string]any) map[string]any {
	cloned := make(map[string]any, len(data)+1)
	for key, value := range data {
		cloned[key] = value
	}
	return cloned
}
