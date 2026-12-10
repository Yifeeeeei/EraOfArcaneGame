package game

import (
	"eraofarcane/model"
	"fmt"
)

// handleDefend handles the defender's response to a spell
func (e *Engine) handleDefend(playerID int, action ActionMessage) error {
	if err := e.validateDefenseResponder(playerID, action); err != nil {
		return err
	}

	defenseIDsRaw, _ := action.Data["skill_ids"].([]any)
	defenseScrollIDsRaw, _ := action.Data["scroll_ids"].([]any)
	boostIDsRaw, _ := action.Data["boost_ids"].([]any)
	overexertIDsRaw, _ := action.Data["overexert_ids"].([]any)
	if e.isTeamGame() && len(defenseIDsRaw)+len(defenseScrollIDsRaw) > 1 {
		return fmt.Errorf("2v2 防御只能选择一个主防法术")
	}

	ps := e.State.Players[playerID]
	uses := []spellCopyUse{}
	for _, id := range append(stringsFromAnySlice(defenseIDsRaw), stringsFromAnySlice(defenseScrollIDsRaw)...) {
		uses = append(uses, spellCopyUse{id, skillPurposeDefend})
	}
	for _, id := range stringsFromAnySlice(boostIDsRaw) {
		uses = append(uses, spellCopyUse{id, skillPurposeDefenseBoost})
	}
	forms, handled, err := e.prepareSpellCopies(playerID, action, uses, func(a ActionMessage) error { return e.handleDefend(playerID, a) })
	if handled || err != nil {
		return err
	}

	defenseIDs := stringsFromAnySlice(defenseIDsRaw)
	defenseScrollIDs := stringsFromAnySlice(defenseScrollIDsRaw)
	boostIDs := stringsFromAnySlice(boostIDsRaw)
	overexertIDs := stringsFromAnySlice(overexertIDsRaw)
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
	if len(defenseSkills)+len(defenseScrolls) == 0 {
		if len(boostSkills)+len(boostScrolls)+len(overexertUnits) > 0 {
			return fmt.Errorf("defense requires a main spell before boosts or overexertion")
		}
		return e.handleNoDefend(playerID, action)
	}
	costPlan := newActionCostPlan(ps)
	totalCost := make(map[string]int)
	var paymentParts []spellPaymentPart
	for _, defenseSkill := range defenseSkills {
		partCost := costPlan.skillUseCost(e, defenseSkill, skillPurposeDefend, nil)
		paymentParts = append(paymentParts, spellPaymentPart{defenseSkill, partCost})
		totalCost = mergeElementCosts(totalCost, partCost)
	}
	for _, defenseScroll := range defenseScrolls {
		partCost := costPlan.cardPlayCost(e, defenseScroll)
		paymentParts = append(paymentParts, spellPaymentPart{defenseScroll, partCost})
		totalCost = mergeElementCosts(totalCost, partCost)
	}
	for _, boostSkill := range boostSkills {
		partCost := costPlan.skillUseCost(e, boostSkill, skillPurposeDefenseBoost, nil)
		paymentParts = append(paymentParts, spellPaymentPart{boostSkill, partCost})
		totalCost = mergeElementCosts(totalCost, partCost)
	}
	for _, boostScroll := range boostScrolls {
		partCost := costPlan.cardPlayCost(e, boostScroll)
		paymentParts = append(paymentParts, spellPaymentPart{boostScroll, partCost})
		totalCost = mergeElementCosts(totalCost, partCost)
	}
	if !e.canPayCostWithOverexertOptions(ps, totalCost, overexertUnits, e.playerHasLightWildcard(ps)) {
		return fmt.Errorf("not enough elements for defense")
	}
	defensePowerSources := append([]*CardInstance{}, defenseSkills...)
	defensePowerSources = append(defensePowerSources, boostSkills...)
	defensePowerSacrifice, defensePowerSacrificeSource, defensePowerSacrificeBonus, err := e.validateSpellPowerSacrificeForSources(playerID, defensePowerSources, action)
	if err != nil {
		return err
	}
	tapSources := append(append(append([]*CardInstance{}, defensePowerSources...), defenseScrolls...), boostScrolls...)
	tapCosts, handled, err := e.prepareSpellTapCosts(playerID, tapSources, action, func(a ActionMessage) error { return e.handleDefend(playerID, a) })
	if handled || err != nil {
		return err
	}
	reservedSacrificeTargets := append(append([]*CardInstance{}, overexertUnits...), defensePowerSacrifice)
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
					available[model.ElementArcane] += e.availableStrictArcaneWithOverexert(ps, overexertUnits)
					e.retryCopiedSpellPayment(playerID, action, totalCost, available, func(a ActionMessage) error { return e.handleDefend(playerID, a) })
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
						available[model.ElementArcane] += e.availableStrictArcaneWithOverexert(ps, overexertUnits)
						e.retryCopiedSpellPayment(playerID, action, totalCost, available, func(a ActionMessage) error { return e.handleDefend(playerID, a) })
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
		e.commitSpellTapCosts(tapCosts)
		e.recordSpellUsePayments(ps, paymentParts, actualPayment, assignedPayments)
		e.destroyFuyeDoomedAfterExert(overexertUnits)
		if defensePowerSacrifice != nil && defensePowerSacrificeBonus > 0 {
			e.destroyUnitWithCause(defensePowerSacrifice, playerID, DeathCauseSacrifice)
		}
		tapSkills(defenseSkills)
		tapSkills(boostSkills)
		usedSkills := append([]*CardInstance{}, defenseSkills...)
		usedSkills = append(usedSkills, boostSkills...)
		for _, used := range usedSkills {
			e.notifySkillUseCommitted(playerID, used)
		}
		e.State.PendingSpell.usedDefenseSpells = append(append(append([]*CardInstance{}, usedSkills...), defenseScrolls...), boostScrolls...)
		for _, defenseSkill := range defenseSkills {
			e.consumeNextSkillUseModifiersForPurpose(ps, defenseSkill, skillPurposeDefend)
		}
		e.moveHandSpellScrollsToGraveyard(ps, defenseScrolls, "defense")
		for _, boostSkill := range boostSkills {
			e.consumeNextSkillUseModifiersForPurpose(ps, boostSkill, skillPurposeDefenseBoost)
		}
		e.moveHandSpellScrollsToGraveyard(ps, boostScrolls, "defense")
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
		if e.promptDispelDefenseSpellIfEligible(e.State.PendingSpell.AttackerID, playerID, defenseSources, boostSources, len(overexertUnits), defensePowerSacrificeSource, defensePowerSacrificeBonus) {
			return
		}
		e.finishDefenseResolution(playerID, defenseSources, boostSources, len(overexertUnits), defensePowerSacrificeSource, defensePowerSacrificeBonus)
	}
	e.runResolution("defense after payment",
		func() { e.commitSpellSacrifices(playerID, sacrifices) },
		func() {
			e.resolveSpellTapCosts(playerID, tapCosts, func() {
				if e.State.PendingSpell != nil && !e.promptDefenseSpellCastCounters(e.State.PendingSpell.AttackerID, playerID, defenseSources, boostSources, overexertUnits, continueAfterDefenseSpellCounters) {
					continueAfterDefenseSpellCounters()
				}
			})
		},
	)
	return nil
}

func (e *Engine) promptDefenseSpellCastCounters(attackerID int, defenderID int, defenseSources []*CardInstance, boostSources []*CardInstance, overexertUnits []*CardInstance, afterDone func()) bool {
	type defenseSpellSource struct {
		card    *CardInstance
		purpose skillPurpose
	}
	sources := make([]defenseSpellSource, 0, len(defenseSources)+len(boostSources))
	for _, source := range defenseSources {
		if source != nil && source.Card != nil && isSpellLikeCard(source.Card) {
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
			power := e.effectiveSkillPowerForPurpose(defenderID, source.card, source.purpose)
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

func (e *Engine) finishDefenseResolution(playerID int, defenseSkills []*CardInstance, boostSkills []*CardInstance, overexerted int, powerBonusSource *CardInstance, powerBonus int, nullified ...*CardInstance) {
	defenseSkills = e.filterIceSoulSealCancelledBoosts(defenseSkills)
	boostSkills = e.filterIceSoulSealCancelledBoosts(boostSkills)
	spell := e.State.PendingSpell
	if spell.defensePowerBonuses == nil {
		spell.defensePowerBonuses = e.allocateSpellPowerBonuses(playerID, defenseSkills, boostSkills, skillPurposeDefend, skillPurposeDefenseBoost, true)
	}
	totalDefPower := 0
	var powerSources []SpellPowerSource
	for _, source := range append(append([]*CardInstance{}, defenseSkills...), boostSkills...) {
		power := e.defenseSourcePower(playerID, source, defenseSkills, powerBonusSource, powerBonus)
		if len(nullified) > 0 && source == nullified[0] {
			power = 0
		}
		totalDefPower += power
		powerSources = append(powerSources, spellPowerSourceForCard(source, power, cardInstanceInSlice(defenseSkills, source)))
	}

	attackPower := e.State.PendingSpell.TotalPower
	e.State.PendingSpell.defensePower = totalDefPower
	targetSeat := e.spellDefenderID(e.State.PendingSpell.AttackerID, e.State.PendingSpell.Skill, e.State.PendingSpell.Target)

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
	for _, defenseSkill := range defenseSkills {
		e.triggerEffects(TriggerOnDefend, defenseSkill, nil, defendData)
	}
	if e.State.PendingSpell != nil && e.State.PendingSpell.Skill != nil {
		e.triggerEffects(TriggerOnDefend, e.State.PendingSpell.Skill, nil, defendData)
	}
	e.triggerFieldEffectsWithData(TriggerOnDefend, playerID, e.State.PendingSpell.Skill, defendData)
	e.triggerFieldEffectsWithData(TriggerOnDefend, e.State.PendingSpell.AttackerID, e.State.PendingSpell.Skill, defendData)

	if defenseSuccess {
		// Defense successful
		e.emit(GameEvent{
			Type:   "defense_success",
			Player: -1,
			Data:   map[string]any{"defender": playerID},
		})
		e.consumeNextSpellAttackBonuses(e.State.Players[e.State.PendingSpell.AttackerID], e.State.PendingSpell.Skill)
		spell := e.State.PendingSpell
		if e.promptSpellMissOrCancelledCounters(spell.AttackerID, spell.Skill, spell.BoostSkills, spell.ExtraTargets, "defended") {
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

func (e *Engine) defenseSourcePower(playerID int, source *CardInstance, mains []*CardInstance, bonusSource *CardInstance, bonus int) int {
	if source == nil || source.Statuses[iceSoulSealCancelledBoostStatus] > 0 {
		return 0
	}
	purpose := skillPurposeDefenseBoost
	if cardInstanceInSlice(mains, source) {
		purpose = skillPurposeDefend
	}
	power := e.effectiveSkillPowerForPurposeWithData(playerID, source, nil, purpose, map[string]any{"stat": "power"}, e.State.PendingSpell.defensePowerBonuses)
	if source == bonusSource {
		power += max(bonus, 0)
	}
	return max(0, power)
}

func (e *Engine) promptDispelDefenseSpellIfEligible(attackerID, defenderID int, defenseSkills, boostSkills []*CardInstance, overexerted int, bonusSource *CardInstance, bonus int) bool {
	dispel, nullify := e.findReadyDispelSkill(attackerID, defenseSkills)
	if dispel == nil {
		return false
	}
	sources := append(append([]*CardInstance{}, defenseSkills...), boostSkills...)
	candidates := make([]map[string]any, 0, len(sources))
	byID := map[string]*CardInstance{}
	totalPower := 0
	for _, source := range sources {
		totalPower += e.defenseSourcePower(defenderID, source, defenseSkills, bonusSource, bonus)
	}
	spell := e.State.PendingSpell
	required := e.requiredDefensePowerForSpell(spell.Skill, spell.TotalPower)
	for _, source := range sources {
		if source == nil || source.Card == nil || source.Statuses[iceSoulSealCancelledBoostStatus] > 0 {
			continue
		}
		power := e.defenseSourcePower(defenderID, source, defenseSkills, bonusSource, bonus)
		isMain := cardInstanceInSlice(defenseSkills, source)
		if nullify && power <= 0 || !nullify && (!isMain || !isDefenseOnlySkill(source.Card)) {
			continue
		}
		candidate := candidateInfo(source, "skill", "enemy")
		candidate["power"] = power
		candidate["opens_hit"] = totalPower >= required && (totalPower-power < required || !nullify && len(defenseSkills) == 1)
		candidates = append(candidates, candidate)
		byID[source.InstanceID] = source
	}
	if len(candidates) == 0 {
		return false
	}
	cost := e.effectiveSkillUseCost(e.State.Players[attackerID], dispel)
	prompt, effect := "解咒:选择1个防御法术无效", "cancel_defense_spell"
	if nullify {
		prompt, effect = "冰封消解:选择1个防御威力来源并使其威力变为0", "ice_dissolve"
	}
	e.SetPendingActionWithError(attackerID, "dispel_defense_spell", prompt, candidates, 0, 1, cost, true,
		func(selected []string, data map[string]any) error {
			if len(selected) == 0 {
				e.finishDefenseResolution(defenderID, defenseSkills, boostSkills, overexerted, bonusSource, bonus)
				return nil
			}
			source := byID[selected[0]]
			if source == nil {
				return fmt.Errorf("invalid defense spell selection")
			}
			if err := e.payAndUseDispel(attackerID, dispel, cost, data); err != nil {
				return err
			}
			e.emit(GameEvent{Type: "spell_reaction", Player: -1, Data: map[string]any{
				"player": attackerID, "card": cardToInfo(dispel), "effect": effect, "cancelled": cardToInfo(source),
			}})
			if nullify {
				e.finishDefenseResolution(defenderID, defenseSkills, boostSkills, overexerted, bonusSource, bonus, source)
			} else {
				e.finishDefenseResolution(defenderID, withoutCardInstance(defenseSkills, source), boostSkills, overexerted, bonusSource, bonus)
			}
			return nil
		})
	return e.State.PendingAction != nil && e.State.PendingAction.Type == "dispel_defense_spell"
}

func (e *Engine) findReadyDispelSkill(playerID int, mains []*CardInstance) (*CardInstance, bool) {
	ps := e.State.Players[playerID]
	for _, skill := range ps.Skills {
		if skill == nil || skill.Card == nil || e.validateReadySkill(skill) != nil {
			continue
		}
		if b, ok := cardBehavior(skill).(defensePowerNullifier); ok && b.CanNullifyDefensePower(skill) {
			return skill, true
		}
		if b, ok := cardBehavior(skill).(DefenseSpellCancellationBehavior); ok && b.CanCancelDefenseSpell(skill) {
			for _, main := range mains {
				if main != nil && main.Card != nil && isDefenseOnlySkill(main.Card) {
					return skill, false
				}
			}
		}
	}
	return nil, false
}

func (e *Engine) payAndUseDispel(playerID int, dispel *CardInstance, cost map[string]int, data map[string]any) error {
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
	if !e.canPayCostWithOverexertOptions(e.State.Players[playerID], cost, overexertUnits, e.playerHasLightWildcard(e.State.Players[playerID])) {
		return fmt.Errorf("not enough elements")
	}
	if !e.payDefenseCostWithOptions(e.State.Players[playerID], cost, ActionMessage{Data: data}, overexertUnits, e.playerHasLightWildcard(e.State.Players[playerID])) {
		return fmt.Errorf("invalid payment")
	}
	e.destroyFuyeDoomedAfterExert(overexertUnits)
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
