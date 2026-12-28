package game

import "fmt"

// handleDefend handles the defender's response to a spell
func (e *Engine) handleDefend(playerID int, action ActionMessage) error {
	if err := e.validateDefenseResponder(playerID, action); err != nil {
		return err
	}

	defenseIDsRaw, _ := action.Data["skill_ids"].([]any)
	defenseScrollIDsRaw, _ := action.Data["scroll_ids"].([]any)
	boostIDsRaw, _ := action.Data["boost_ids"].([]any)
	overexertIDsRaw, _ := action.Data["overexert_ids"].([]any)
	// Reject multiple mains before selecting copied spells or committing costs.
	if len(defenseIDsRaw)+len(defenseScrollIDsRaw) > 1 {
		return fmt.Errorf("只能选择一个主防法术或卷轴，其他法术请用于强化")
	}

	ps := e.State.Players[playerID]
	defenseIDs := stringsFromAnySlice(defenseIDsRaw)
	defenseScrollIDs := stringsFromAnySlice(defenseScrollIDsRaw)
	boostIDs := stringsFromAnySlice(boostIDsRaw)
	overexertIDs := stringsFromAnySlice(overexertIDsRaw)
	if len(defenseIDs)+len(defenseScrollIDs) == 0 {
		if len(boostIDs)+len(overexertIDs) > 0 {
			return fmt.Errorf("defense requires a main spell before boosts or overexertion")
		}
		return e.handleNoDefend(playerID, action)
	}
	uses := []spellCopyUse{}
	for _, id := range append(defenseIDs, defenseScrollIDs...) {
		uses = append(uses, spellCopyUse{id, skillPurposeDefend})
	}
	for _, id := range boostIDs {
		uses = append(uses, spellCopyUse{id, skillPurposeDefenseBoost})
	}
	forms, handled, err := e.prepareSpellCopies(playerID, action, uses, nil, func(a ActionMessage) error { return e.handleDefend(playerID, a) })
	if handled || err != nil {
		return err
	}

	defenseSkills, _, err := e.collectSkillUses(ps, defenseIDs, skillPurposeDefend, nil, forms)
	if err != nil {
		return err
	}
	usedIDs := skillIDSet(defenseSkills)
	defenseScrolls, _, err := e.collectDefenseScrollUses(ps, defenseScrollIDs, usedIDs, forms)
	if err != nil {
		return err
	}
	usedIDs = mergeSkillIDSet(usedIDs, skillIDSet(defenseScrolls))
	mainSpells := append(append([]*CardInstance{}, defenseSkills...), defenseScrolls...)
	boostSkillIDs, boostScrollIDs := e.splitBoostIDs(ps, boostIDs)
	boostSkills, _, err := e.collectSkillUses(ps, boostSkillIDs, skillPurposeDefenseBoost, usedIDs, forms, mainSpells...)
	if err != nil {
		return err
	}
	usedIDs = mergeSkillIDSet(usedIDs, skillIDSet(boostSkills))
	boostScrolls, _, err := e.collectHandBoostScrollUses(ps, boostScrollIDs, usedIDs, skillPurposeDefenseBoost, forms, mainSpells...)
	if err != nil {
		return err
	}
	overexertUnits, err := e.collectOverexertUnits(ps, overexertIDs)
	if err != nil {
		return err
	}
	costPlan := newActionCostPlan(ps)
	quotes := spellQuotes{{total: map[string]int{}}}
	for _, defenseSkill := range defenseSkills {
		quotes.add(defenseSkill, costPlan.skillUseCostOptions(e, defenseSkill, skillPurposeDefend, nil, 0), action)
	}
	for _, defenseScroll := range defenseScrolls {
		quotes.add(defenseScroll, costOptions{costPlan.cardPlayCost(e, defenseScroll)}, action)
	}
	for _, boostSkill := range boostSkills {
		quotes.add(boostSkill, costPlan.skillUseCostOptions(e, boostSkill, skillPurposeDefenseBoost, nil, 0), action)
	}
	for _, boostScroll := range boostScrolls {
		quotes.add(boostScroll, costOptions{costPlan.cardPlayCost(e, boostScroll)}, action)
	}
	quote := quotes.choose(e, ps, action, overexertUnits, true)
	paymentParts, totalCost := quote.parts, quote.total
	if !e.canPayCostWithOverexertOptions(ps, totalCost, overexertUnits, e.playerHasLightWildcard(ps)) {
		return fmt.Errorf("not enough elements for defense")
	}
	tapSources := append(append([]*CardInstance{}, mainSpells...), boostSkills...)
	tapSources = append(tapSources, boostScrolls...)
	retry := func(a ActionMessage) error { return e.handleDefend(playerID, a) }
	supports, handled, err := e.prepareSpellSupports(playerID, tapSources, action, retry)
	if handled || err != nil {
		return err
	}
	tapCosts, handled, err := e.prepareSpellTapCosts(playerID, tapSources, action, retry)
	if handled || err != nil {
		return err
	}
	reservedSacrificeTargets := append([]*CardInstance{}, overexertUnits...)
	for _, tap := range tapCosts {
		reservedSacrificeTargets = append(reservedSacrificeTargets, tap.target)
	}
	sacrifices, handled, err := e.prepareSpellSacrifices(playerID, tapSources, reservedSacrificeTargets, action, func(a ActionMessage) error { return e.handleDefend(playerID, a) })
	if handled || err != nil {
		return err
	}
	if len(defenseSkills)+len(defenseScrolls)+len(boostSkills)+len(boostScrolls) > 0 {
		actualPayment, _, _ := e.paymentPlanFromAvailableForAction(ps, e.availableElementsWithOverexert(ps, overexertUnits), e.availableStrictArcaneWithOverexert(ps, overexertUnits), totalCost, action, e.playerHasLightWildcard(ps))
		if actualPayment == nil {
			for _, part := range paymentParts {
				if part.card.copySource != nil {
					available := e.availableElementsWithOverexert(ps, overexertUnits)
					e.retryCopiedSpellPayment(playerID, action, quotes.totals(), available, e.availableStrictArcaneWithOverexert(ps, overexertUnits), func(a ActionMessage) error { return e.handleDefend(playerID, a) })
					return nil
				}
			}
		}
		if actualPayment != nil {
			if handled, err := e.prepareUsePaymentAttributions(ps, paymentParts, actualPayment, action, func(a ActionMessage) error { return e.handleDefend(playerID, a) }); handled || err != nil {
				if err != nil {
					copied := false
					for _, part := range paymentParts {
						if part.card.copySource != nil {
							copied = true
							break
						}
					}
					if copied {
						available := e.availableElementsWithOverexert(ps, overexertUnits)
						e.retryCopiedSpellPayment(playerID, action, quotes.totals(), available, e.availableStrictArcaneWithOverexert(ps, overexertUnits), func(a ActionMessage) error { return e.handleDefend(playerID, a) })
						return nil
					}
				}
				return err
			}
		}
		assignedPayments, _ := e.constrainedSpellPayments(ps, paymentParts, actualPayment, paymentAttributions(action))
		if !e.payDefenseCostWithOptions(ps, totalCost, action, overexertUnits, e.playerHasLightWildcard(ps)) {
			return fmt.Errorf("invalid payment")
		}
		mains := append(append([]*CardInstance{}, defenseSkills...), defenseScrolls...)
		boosts := append(append([]*CardInstance{}, boostSkills...), boostScrolls...)
		e.State.PendingSpell.defensePowerBonuses = e.allocateSpellPowerBonuses(playerID, mains, boosts, skillPurposeDefend, skillPurposeDefenseBoost, true)
		supports.commit()
		e.commitSpellTapCosts(tapCosts)
		e.recordSpellUsePayments(ps, paymentParts, actualPayment, assignedPayments)
		e.destroyFuyeDoomedAfterExert(overexertUnits)
		tapSkills(defenseSkills)
		tapSkills(boostSkills)
		usedSkills := append([]*CardInstance{}, defenseSkills...)
		usedSkills = append(usedSkills, boostSkills...)
		for _, used := range usedSkills {
			e.notifySkillUseCommitted(playerID, used)
		}
		e.applySkillUseCooldownModifiers(ps, usedSkills...)
		e.State.PendingSpell.usedDefenseSpells = append(mains, boosts...)
		for _, defenseSkill := range defenseSkills {
			e.consumeNextSkillUseModifiersForPurpose(ps, defenseSkill, skillPurposeDefend)
		}
		e.moveHandSpellScrollsToGraveyard(ps, defenseScrolls, "defense")
		for _, boostSkill := range boostSkills {
			e.consumeNextSkillUseModifiersForPurpose(ps, boostSkill, skillPurposeDefenseBoost)
		}
		e.moveHandSpellScrollsToGraveyard(ps, boostScrolls, "defense")
		for i, skill := range defenseSkills {
			defenseSkills[i] = spellBeforeMastery(skill)
		}
		for i, boost := range boostSkills {
			boostSkills[i] = spellBeforeMastery(boost)
		}
		e.advanceMasteryForUsedSkills(playerID, usedSkills...)
	}

	defenseSources := append([]*CardInstance{}, defenseSkills...)
	defenseSources = append(defenseSources, defenseScrolls...)
	boostSources := append([]*CardInstance{}, boostSkills...)
	boostSources = append(boostSources, boostScrolls...)

	continueAfterDefenseSpellCounters := func() {
		if e.State.PendingSpell == nil {
			return
		}
		if e.promptDispelDefenseSpellIfEligible(e.State.PendingSpell.AttackerID, playerID, defenseSources, boostSources, len(overexertUnits)) {
			return
		}
		e.finishDefenseResolution(playerID, defenseSources, boostSources, len(overexertUnits))
	}
	e.runResolution("defense after payment",
		func() { e.commitSpellSacrifices(playerID, sacrifices) },
		func() {
			e.resolveSpellTapCosts(playerID, tapCosts, func() {
				if e.State.PendingSpell != nil && !e.promptDefenseSpellCastCounters(playerID, defenseSources, boostSources, overexertUnits, true, continueAfterDefenseSpellCounters) {
					continueAfterDefenseSpellCounters()
				}
			})
		},
	)
	return nil
}

func (e *Engine) promptDefenseSpellCastCounters(defenderID int, defenseSources []*CardInstance, boostSources []*CardInstance, overexertUnits []*CardInstance, includeMain bool, afterDone func()) bool {
	type defenseSpellSource struct {
		card    *CardInstance
		purpose skillPurpose
	}
	sources := make([]defenseSpellSource, 0, len(defenseSources)+len(boostSources))
	for _, source := range defenseSources {
		if includeMain && source != nil && source.Card != nil && isSpellLikeCard(source.Card) {
			sources = append(sources, defenseSpellSource{card: source, purpose: skillPurposeDefend})
		}
	}
	for _, source := range boostSources {
		if source != nil && source.Card != nil && isSpellLikeCard(source.Card) {
			sources = append(sources, defenseSpellSource{card: source, purpose: skillPurposeDefenseBoost})
		}
	}
	var promptNext func(int, bool)
	promptNext = func(index int, continuing bool) {
		for index < len(sources) {
			source := sources[index]
			index++
			if source.card.Statuses[iceSoulSealCancelledBoostStatus] > 0 {
				continue
			}
			cancelled := false
			power := e.defenseSourcePower(defenderID, source.card, defenseSources)
			data := map[string]any{
				"cast_player":     defenderID,
				"attacker":        defenderID,
				"skill":           cardToInfo(source.card),
				"power":           power,
				"purpose":         string(source.purpose),
				"is_sorcery":      isSorcerySkill(source.card.Card),
				"defense_use":     true,
				"boost_use":       source.purpose == skillPurposeDefenseBoost,
				"cancel_boost":    &cancelled,
				"overexert_units": overexertUnits,
			}
			continueAfterFieldEffects := func() {
				counters := e.enemyCounterTraps(defenderID, TriggerOnSpellCast, source.card, data)
				if e.promptCounterTrapQueue(counters, TriggerOnSpellCast, source.card, data, func() {
					promptNext(index, true)
				}) {
					return
				}
				promptNext(index, true)
			}
			if e.triggerSpellUseFieldEffectsWithContinuation(defenderID, source.card, data, continueAfterFieldEffects) {
				return
			}
			counters := e.enemyCounterTraps(defenderID, TriggerOnSpellCast, source.card, data)
			if e.promptCounterTrapQueue(counters, TriggerOnSpellCast, source.card, data, func() {
				promptNext(index, true)
			}) {
				return
			}
		}
		if continuing && afterDone != nil {
			afterDone()
		}
	}
	promptNext(0, false)
	return e.State.PendingAction != nil
}

func mergeSkillIDSet(a map[string]bool, b map[string]bool) map[string]bool {
	merged := make(map[string]bool, len(a)+len(b))
	for id := range a {
		merged[id] = true
	}
	for id := range b {
		merged[id] = true
	}
	return merged
}

func (e *Engine) collectDefenseScrollUses(ps *PlayerState, ids []string, reserved map[string]bool, copies ...map[string]*CardInstance) ([]*CardInstance, map[string]int, error) {
	scrolls := make([]*CardInstance, 0, len(ids))
	totalCost := make(map[string]int)
	costPlan := newActionCostPlan(ps)
	seen := make(map[string]bool)
	for id := range reserved {
		seen[id] = true
	}
	for _, id := range ids {
		if seen[id] {
			return nil, nil, fmt.Errorf("defense source %s selected more than once", id)
		}
		seen[id] = true
		card, _ := ps.FindHandCard(id)
		if card == nil {
			return nil, nil, fmt.Errorf("defense scroll not found: %s", id)
		}
		if !isSpellScrollCard(card.Card) {
			return nil, nil, fmt.Errorf("card %s is not a defense spell scroll", id)
		}
		if len(copies) > 0 {
			card = spellForm(card, copies[0])
		}
		if err := e.validateHandSpellScrollForPurpose(card, skillPurposeDefend); err != nil {
			return nil, nil, fmt.Errorf("defense scroll %s cannot be used for %s: %w", id, skillPurposeDefend, err)
		}
		scrolls = append(scrolls, card)
		for elem, amount := range costPlan.cardPlayCost(e, card) {
			totalCost[elem] += amount
		}
	}
	return scrolls, totalCost, nil
}

func (e *Engine) splitBoostIDs(ps *PlayerState, ids []string) ([]string, []string) {
	skillIDs := make([]string, 0, len(ids))
	scrollIDs := make([]string, 0)
	for _, id := range ids {
		if card, _ := ps.FindHandCard(id); card != nil && isSpellScrollCard(card.Card) {
			scrollIDs = append(scrollIDs, id)
			continue
		}
		skillIDs = append(skillIDs, id)
	}
	return skillIDs, scrollIDs
}

func (e *Engine) collectHandBoostScrollUses(ps *PlayerState, ids []string, reserved map[string]bool, purpose skillPurpose, copies map[string]*CardInstance, mainSpells ...*CardInstance) ([]*CardInstance, map[string]int, error) {
	scrolls := make([]*CardInstance, 0, len(ids))
	totalCost := make(map[string]int)
	seen := make(map[string]bool)
	costPlan := newActionCostPlan(ps)
	for id := range reserved {
		seen[id] = true
	}
	for _, id := range ids {
		if seen[id] {
			return nil, nil, fmt.Errorf("boost source %s selected more than once", id)
		}
		seen[id] = true
		card, _ := ps.FindHandCard(id)
		if card == nil {
			return nil, nil, fmt.Errorf("boost scroll not found: %s", id)
		}
		if !isSpellScrollCard(card.Card) {
			return nil, nil, fmt.Errorf("card %s is not a spell scroll", id)
		}
		card = spellForm(card, copies)
		if err := e.validateHandSpellScrollForPurpose(card, purpose, mainSpells...); err != nil {
			return nil, nil, fmt.Errorf("boost scroll %s cannot be used for %s: %w", id, purpose, err)
		}
		scrolls = append(scrolls, card)
		for elem, amount := range costPlan.cardPlayCost(e, card) {
			totalCost[elem] += amount
		}
	}
	return scrolls, totalCost, nil
}

func (e *Engine) validateHandSpellScrollForPurpose(card *CardInstance, purpose skillPurpose, mainSpells ...*CardInstance) error {
	if card == nil || card.Card == nil || !isSpellScrollCard(physicalSpellSource(card).Card) {
		return fmt.Errorf("card is not a spell scroll")
	}
	if e.hasEffectiveStatus(card, StatusPetrify) {
		return fmt.Errorf("card is petrified")
	}
	if !canBoostMainSpells(card.Card, purpose, mainSpells) {
		return fmt.Errorf("spell scroll cannot be used for %s", purpose)
	}
	if err := e.validateSpellSupport(card.OwnerID, card); err != nil {
		return err
	}
	return e.validateSkillUsePermissionModifiers(card, purpose)
}

func (e *Engine) moveHandSpellScrollsToGraveyard(ps *PlayerState, cards []*CardInstance, use string) {
	for _, card := range cards {
		if card == nil {
			continue
		}
		_, idx := ps.FindHandCard(card.InstanceID)
		if idx < 0 {
			continue
		}
		e.notifyCardPlayCostPaid(ps, physicalSpellSource(card))
		ps.RemoveFromHand(idx)
		e.addToGraveyard(ps.PlayerID, physicalSpellSource(card))
		e.emit(GameEvent{
			Type:   "use_item",
			Player: -1,
			Data: map[string]any{
				"player":           ps.PlayerID,
				"card":             cardToInfo(card),
				"elements":         ps.Elements,
				"spell_scroll_use": use,
				"defense_scroll":   use == "defense",
				"attack_boost":     use == "attack_boost",
			},
		})
	}
}

func (e *Engine) finishDefenseResolution(playerID int, defenseSkills []*CardInstance, boostSkills []*CardInstance, overexerted int) {
	defenseSkills = e.filterIceSoulSealCancelledBoosts(defenseSkills)
	boostSkills = e.filterIceSoulSealCancelledBoosts(boostSkills)
	spell := e.State.PendingSpell
	if spell.defensePowerBonuses == nil {
		spell.defensePowerBonuses = e.allocateSpellPowerBonuses(playerID, defenseSkills, boostSkills, skillPurposeDefend, skillPurposeDefenseBoost, true)
	}
	totalDefPower := 0
	var powerSources []SpellPowerSource
	for _, source := range append(append([]*CardInstance{}, defenseSkills...), boostSkills...) {
		power := e.defenseSourcePower(playerID, source, defenseSkills)
		totalDefPower += power
		powerSources = append(powerSources, spellPowerSourceForCard(source, power, cardInstanceInSlice(defenseSkills, source)))
	}

	// Determine power from earlier uses, then count all committed sources,
	// including a paid spell later nullified or removed by a counter.
	for i, source := range spell.usedDefenseSpells {
		e.recordSpellUse(playerID, source, i == 0)
	}
	attackPower := e.State.PendingSpell.TotalPower
	e.State.PendingSpell.defensePower = totalDefPower
	targetSeat := e.targetBoard(e.State.PendingSpell.AttackerID, e.State.PendingSpell.Target)

	e.emit(GameEvent{
		Type:   "defense_attempt",
		Player: -1,
		Data: map[string]any{
			"defender":      playerID,
			"target_player": targetSeat,
			"defense_power": totalDefPower,
			"power_sources": powerSources,
			"attack_power":  attackPower,
			"skills_used":   len(defenseSkills) + len(boostSkills),
			"overexerted":   overexerted,
		},
	})

	requiredPower := e.requiredDefensePowerForSpell(e.State.PendingSpell.Skill, attackPower)
	defenseSuccess := totalDefPower >= requiredPower && len(defenseSkills) > 0
	defendData := map[string]any{
		"defender":        playerID,
		"target_player":   targetSeat,
		"attacker":        e.State.PendingSpell.AttackerID,
		"defense_power":   totalDefPower,
		"attack_power":    attackPower,
		"required_power":  requiredPower,
		"defense_success": defenseSuccess,
		"attack_skill":    e.State.PendingSpell.Skill,
		"boost_skills":    e.State.PendingSpell.BoostSkills,
		"defense_skills":  defenseSkills,
		"defense_boosts":  boostSkills,
	}
	suppressed := spellSuppressesOpponentResponses(spell.Skill)
	if e.manualTriggerOrder() {
		var entries []orderedTrigger
		if !suppressed {
			for _, def := range defenseSkills {
				entries = append(entries, e.cardTriggers(TriggerOnDefend, def, nil, defendData)...)
			}
		}
		entries = append(entries, e.cardTriggers(TriggerOnDefend, spell.Skill, nil, defendData)...)
		if !suppressed {
			entries = append(entries, e.fieldTriggers(TriggerOnDefend, playerID, spell.Skill, defendData)...)
		}
		entries = append(entries, e.fieldTriggers(TriggerOnDefend, spell.AttackerID, spell.Skill, defendData)...)
		e.runResolution("defense reactions", func() { e.runTriggerGroup("防御", entries) }, func() {
			if e.State.PendingSpell == spell {
				e.finishDefenseResult(playerID, defenseSuccess)
			}
		})
		return
	}
	if !suppressed {
		for _, defenseSkill := range defenseSkills {
			e.triggerEffects(TriggerOnDefend, defenseSkill, nil, defendData)
		}
	}
	if e.State.PendingSpell != nil && e.State.PendingSpell.Skill != nil {
		e.triggerEffects(TriggerOnDefend, e.State.PendingSpell.Skill, nil, defendData)
	}
	if !suppressed {
		e.triggerFieldEffectsWithData(TriggerOnDefend, playerID, e.State.PendingSpell.Skill, defendData)
	}
	e.triggerFieldEffectsWithData(TriggerOnDefend, e.State.PendingSpell.AttackerID, e.State.PendingSpell.Skill, defendData)

	e.finishDefenseResult(playerID, defenseSuccess)
}

func (e *Engine) finishDefenseResult(playerID int, defenseSuccess bool) {
	if defenseSuccess {
		// Keep the public impact point available even if the pending spell
		// has already cleared on the client. A teammate may have defended.
		spell := e.State.PendingSpell
		if playerID == 0 && (e.relicAvailable("shield") || e.relicAvailable("c_horn")) {
			e.adventure.defended = spell
		}
		e.emit(GameEvent{
			Type:   "defense_success",
			Player: -1,
			Data: map[string]any{
				"defender":      playerID,
				"attacker":      spell.AttackerID,
				"target":        spell.Target,
				"target_player": e.targetBoard(spell.AttackerID, spell.Target),
			},
		})
		if e.promptSpellMissOrCancelledCounters(spell.AttackerID, spell.Skill, spell.Target, spell.BoostSkills, spell.ExtraTargets, "defended") {
			return
		}
		e.removeStoredArchmageStaffSkillAfterUse(e.State.PendingSpell.AttackerID, e.State.PendingSpell.Skill)
		clearFiveRainbowBeamSelection(e.State.PendingSpell.Skill)
	} else {
		// Defense failed, spell hits
		if e.resolveSpellHit(
			e.State.PendingSpell.AttackerID,
			e.State.PendingSpell.Skill,
			e.State.PendingSpell.Target,
			e.State.PendingSpell.BoostSkills,
			e.State.PendingSpell.ExtraTargets,
		) {
			return
		}
		e.removeStoredArchmageStaffSkillAfterUse(e.State.PendingSpell.AttackerID, e.State.PendingSpell.Skill)
		clearFiveRainbowBeamSelection(e.State.PendingSpell.Skill)
	}

	continued := e.completePendingSpell(e.State.PendingSpell)
	if !continued && e.State.PendingAction == nil {
		e.State.Phase = PhaseMain
	}
	e.checkWinCondition()
}

func (e *Engine) requiredDefensePowerForSpell(skill *CardInstance, attackPower int) int {
	required := attackPower
	if b, ok := cardBehavior(skill).(DefenseRequirementBehavior); ok && b.HasActiveDefenseRequirement(skill) {
		required = b.RequiredDefensePower(skill, attackPower)
	}
	return required
}

func (e *Engine) filterIceSoulSealCancelledBoosts(skills []*CardInstance) []*CardInstance {
	if len(skills) == 0 {
		return skills
	}
	filtered := skills[:0]
	for _, skill := range skills {
		if skill == nil || skill.Statuses[iceSoulSealCancelledBoostStatus] <= 0 {
			filtered = append(filtered, skill)
			continue
		}
		delete(skill.Statuses, iceSoulSealCancelledBoostStatus)
	}
	return filtered
}

type defensePowerNullifier interface {
	CanNullifyDefensePower(*CardInstance) bool
}

func (e *Engine) defenseSourcePower(playerID int, source *CardInstance, mains []*CardInstance) int {
	if source == nil || source.Statuses[iceSoulSealCancelledBoostStatus] > 0 || e.State.PendingSpell.dissolvedPower[source.InstanceID] {
		return 0
	}
	purpose := skillPurposeDefenseBoost
	if cardInstanceInSlice(mains, source) {
		purpose = skillPurposeDefend
	}
	var main *CardInstance
	if len(mains) == 1 {
		main = mains[0]
	}
	return e.effectiveSkillPowerForPurposeWithData(playerID, source, main, purpose, map[string]any{"stat": "power"}, e.State.PendingSpell.defensePowerBonuses)
}

func (e *Engine) promptDispelDefenseSpellIfEligible(attackerID, defenderID int, defenseSkills, boostSkills []*CardInstance, overexerted int) bool {
	if len(defenseSkills) != 1 || e.State.PendingSpell == nil {
		return false
	}
	sources := append(append([]*CardInstance{}, defenseSkills...), boostSkills...)
	totalPower := 0
	for _, source := range sources {
		totalPower += e.defenseSourcePower(defenderID, source, defenseSkills)
	}
	dispel, nullify := e.findReadyDispelSkill(attackerID, sources, totalPower > 0)
	if dispel == nil {
		return false
	}
	candidates := make([]map[string]any, 0, len(sources))
	byID := map[string]*CardInstance{}
	spell := e.State.PendingSpell
	required := e.requiredDefensePowerForSpell(spell.Skill, spell.TotalPower)
	for _, source := range sources {
		if source == nil || source.Card == nil || source.Statuses[iceSoulSealCancelledBoostStatus] > 0 {
			continue
		}
		power := e.defenseSourcePower(defenderID, source, defenseSkills)
		isMain := cardInstanceInSlice(defenseSkills, source)
		if nullify && power <= 0 || !nullify && !isDefenseOnlySkill(source.Card) {
			continue
		}
		candidate := candidateInfo(source, "skill", "enemy")
		candidate["power"] = power
		candidate["is_main"] = isMain
		candidate["opens_hit"] = totalPower >= required && (totalPower-power < required || !nullify && isMain)
		candidates = append(candidates, candidate)
		byID[source.InstanceID] = source
	}
	if len(candidates) == 0 {
		return false
	}
	costs := e.skillUseCostOptions(e.State.Players[attackerID], dispel, skillPurposeReaction, nil, 0)
	prompt, effect := "解咒:选择1个防御法术无效", "cancel_defense_spell"
	if nullify {
		prompt, effect = "冰封消解 · 选择一个防御威力来源归零，对方仍可强化", "ice_dissolve"
	}
	e.promptDispelChoice(attackerID, dispel, costs, prompt, candidates, byID, func(source *CardInstance) {
		if source == nil {
			e.finishDefenseResolution(defenderID, defenseSkills, boostSkills, overexerted)
			return
		}
		e.emit(GameEvent{Type: "spell_reaction", Player: -1, Data: map[string]any{
			"player": attackerID, "card": cardToInfo(dispel), "effect": effect, "cancelled": cardToInfo(source),
			"power": totalPower - e.defenseSourcePower(defenderID, source, defenseSkills), "defense_use": true,
		}})
		if nullify {
			spell.dissolvePower(source.InstanceID)
		}
		e.finishSkillReaction(dispel, func() {
			if e.State.PendingSpell != spell {
				return
			}
			if nullify {
				window := &iceBoostWindow{spell: spell, player: defenderID, main: defenseSkills[0], defending: true, defenseBoosts: boostSkills, overexerted: overexerted}
				window.prompt(e)
			} else {
				e.finishDefenseResolution(defenderID, withoutCardInstance(defenseSkills, source), withoutCardInstance(boostSkills, source), overexerted)
			}
		})
	})
	return e.State.PendingAction != nil && e.State.PendingAction.Type == "dispel_defense_spell"
}

func (e *Engine) promptDispelChoice(playerID int, dispel *CardInstance, costs costOptions, prompt string, candidates []map[string]any, byID map[string]*CardInstance, resolve func(*CardInstance)) {
	e.setPendingPayment(playerID, "dispel_defense_spell", prompt, candidates, 0, 1, costs, true, nil,
		func(selected []string, data map[string]any) error {
			if len(selected) == 0 {
				resolve(nil)
				return nil
			}
			source := byID[selected[0]]
			if source == nil {
				return fmt.Errorf("invalid dispel selection")
			}
			if err := e.payAndUseDispel(playerID, dispel, costs, data); err != nil {
				return err
			}
			resolve(source)
			return nil
		})
}

func (e *Engine) promptDispelAttackBoost(spell *SpellCast, boosts []*CardInstance, resume func()) bool {
	if len(boosts) == 0 || spellSuppressesOpponentResponses(spell.Skill) || !e.spellAllowsDefense(spell.AttackerID, spell.Target) {
		return false
	}
	playerID := e.defenseSeat(spell)
	dispel, _ := e.findReadyDispelSkill(playerID, boosts, false)
	if dispel == nil {
		return false
	}
	var candidates []map[string]any
	byID := map[string]*CardInstance{}
	for _, source := range boosts {
		if source == nil || !isDefenseOnlySkill(source.Card) || !cardInstanceInSlice(spell.BoostSkills, source) {
			continue
		}
		candidate := candidateInfo(source, "skill", "enemy")
		candidate["is_main"] = false
		for _, power := range spell.PowerSources {
			if power.InstanceID == source.InstanceID {
				candidate["power"] = power.Power
				break
			}
		}
		candidates = append(candidates, candidate)
		byID[source.InstanceID] = source
	}
	if len(candidates) == 0 {
		return false
	}
	costs := e.skillUseCostOptions(e.State.Players[playerID], dispel, skillPurposeReaction, nil, 0)
	e.promptDispelChoice(playerID, dispel, costs, "解咒:选择1个仅防御强化无效", candidates, byID, func(source *CardInstance) {
		if source == nil {
			resume()
			return
		}
		e.cancelAttackBoost(source)
		e.emit(GameEvent{Type: "spell_reaction", Player: -1, Data: map[string]any{
			"player": playerID, "card": cardToInfo(dispel), "effect": "cancel_defense_spell",
			"cancelled": cardToInfo(source), "power": spell.TotalPower, "attack_boost": true,
		}})
		e.finishSkillReaction(dispel, func() {
			if e.State.PendingSpell == spell {
				resume()
			}
		})
	})
	return true
}

func (e *Engine) findReadyDispelSkill(playerID int, sources []*CardInstance, canNullifyPower bool) (*CardInstance, bool) {
	ps := e.State.Players[playerID]
	for _, skill := range ps.Skills {
		if skill == nil || skill.Card == nil || e.validateReadySkill(skill) != nil {
			continue
		}
		if b, ok := cardBehavior(skill).(defensePowerNullifier); canNullifyPower && ok && b.CanNullifyDefensePower(skill) {
			return skill, true
		}
		if b, ok := cardBehavior(skill).(DefenseSpellCancellationBehavior); ok && b.CanCancelDefenseSpell(skill) {
			for _, source := range sources {
				if source != nil && source.Card != nil && source.Statuses[iceSoulSealCancelledBoostStatus] == 0 && isDefenseOnlySkill(source.Card) {
					return skill, false
				}
			}
		}
	}
	return nil, false
}

func (e *Engine) payAndUseDispel(playerID int, dispel *CardInstance, costs costOptions, data map[string]any) error {
	if dispel == nil {
		return fmt.Errorf("dispel not found")
	}
	if err := e.validateReadySkill(dispel); err != nil {
		return err
	}
	overexertIDs := stringsFromAnySlice(anySliceFromData(data, "overexert_ids"))
	overexertUnits, err := e.collectOverexertUnits(e.State.Players[playerID], overexertIDs)
	if err != nil {
		return err
	}
	cost := costs.defenseCost(e, e.State.Players[playerID], overexertUnits, ActionMessage{Data: data})
	if !e.canPayCostWithOverexertOptions(e.State.Players[playerID], cost, overexertUnits, e.playerHasLightWildcard(e.State.Players[playerID])) {
		return fmt.Errorf("not enough elements")
	}
	if !e.payDefenseCostWithOptions(e.State.Players[playerID], cost, ActionMessage{Data: data}, overexertUnits, e.playerHasLightWildcard(e.State.Players[playerID])) {
		return fmt.Errorf("invalid payment")
	}
	e.destroyFuyeDoomedAfterExert(overexertUnits)
	e.countCard(playerID, dispel, "cast")
	dispel.IsHorizontal = true
	if !e.shouldSkipCooldown(e.State.Players[playerID], dispel) {
		e.ApplyKeywordOnSkillUse(dispel)
	}
	e.applySkillUseCooldownModifiers(e.State.Players[playerID], dispel)
	e.consumeNextSkillUseModifiers(e.State.Players[playerID], dispel)
	e.advanceMasteryForUsedSkills(playerID, dispel)
	return nil
}

func withoutCardInstance(cards []*CardInstance, removed *CardInstance) []*CardInstance {
	result := make([]*CardInstance, 0, len(cards))
	for _, card := range cards {
		if card != nil && removed != nil && card.InstanceID == removed.InstanceID {
			continue
		}
		result = append(result, card)
	}
	return result
}

func (e *Engine) collectOverexertUnits(ps *PlayerState, ids []string) ([]*CardInstance, error) {
	cards := make([]*CardInstance, 0, len(ids))
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			return nil, fmt.Errorf("card %s selected more than once", id)
		}
		seen[id] = true
		card := e.findUnitOnGrid(ps, id)
		if card == nil {
			for _, equipment := range ps.Equipment {
				if equipment != nil && equipment.InstanceID == id {
					card = equipment
					break
				}
			}
		}
		if card == nil || card.Card == nil {
			return nil, fmt.Errorf("overexert card not found: %s", id)
		}
		if !e.canConsumeCard(card) {
			return nil, fmt.Errorf("card cannot be overexerted: %s", id)
		}
		cards = append(cards, card)
	}
	return cards, nil
}
