package game

import "fmt"

// handleCastSpell handles casting a spell
func (e *Engine) handleCastSpell(playerID int, action ActionMessage) error {
	return e.castSpellWithScrollCost(playerID, action, nil)
}

// A non-nil scroll cost is supplied only by an effect that casts a scroll itself.
func (e *Engine) castSpellWithScrollCost(playerID int, action ActionMessage, scrollCost map[string]int) error {
	if scrollCost == nil {
		if e.State.Phase != PhaseMain {
			return fmt.Errorf("not in main phase")
		}
		if !e.mayPlay(playerID) {
			return fmt.Errorf("not your turn")
		}
	}
	instanceID, _ := action.Data["instance_id"].(string)
	ps := e.State.Players[playerID]
	skill := e.findSkill(ps, instanceID)
	var handSource *CardInstance
	if skill == nil {
		handSource, _ = ps.FindHandCard(instanceID)
		if handSource != nil {
			_, copies := cardBehavior(handSource).(SpellCopyBehavior)
			if copies || spellScrollUsesGenericCast(handSource.Card) {
				skill = handSource
			}
		}
	}
	if skill == nil {
		return fmt.Errorf("skill not found in skill area or bound skills")
	}
	if handSource != nil && scrollCost == nil && e.actionRestricted(RuleUseItem, nil) {
		return fmt.Errorf("a field rule prevents playing cards")
	}
	isScroll := handSource != nil && spellScrollUsesGenericCast(handSource.Card)
	retry := func(a ActionMessage) error { return e.castSpellWithScrollCost(playerID, a, scrollCost) }
	targetType, _ := action.Data["target_type"].(string)
	if isScroll {
		if !skillNeedsTargetInstance(skill) {
			targetType = "none"
		} else if targetType == "" {
			targetType = "unit"
		}
	}
	targetPos := Position{}
	var err error
	if targetType == "unit" {
		targetPos, err = requiredBoardPosition(action.Data, "target_col", "target_row")
		if err != nil {
			return err
		}
	}
	target := SpellTarget{Type: targetType, Position: targetPos}
	if err := e.setDeclaredTargetSeat(playerID, action.Data, &target); err != nil {
		return err
	}
	extraTargetPos, hasExtraTarget, err := optionalBoardPosition(action.Data, "extra_target_col", "extra_target_row")
	if err != nil {
		return err
	}
	boostIDsRaw, _ := action.Data["boost_ids"].([]any)

	uses := []spellCopyUse{{instanceID, skillPurposeAttack}}
	for _, id := range stringsFromAnySlice(boostIDsRaw) {
		uses = append(uses, spellCopyUse{id, skillPurposeAttackBoost})
	}
	forms, handled, err := e.prepareSpellCopies(playerID, action, uses, &copyAttackCosts{target, scrollCost}, retry)
	if handled || err != nil {
		return err
	}

	skill = spellForm(skill, forms)
	if playerID == 1 && e.adventureBladeTurn() && isCombatSpellCard(skill.Card) {
		return fmt.Errorf("归剑已占用本回合的法术主攻")
	}
	if handled, err := e.chooseCopiedAttackTarget(playerID, skill, action, retry); handled || err != nil {
		return err
	}
	copiedItem := handSource != nil && skill.copySource != nil
	if copiedItem && e.chooseCopiedItemBoosts(playerID, skill, action) {
		return nil
	}

	if e.chooseCastSpellArea(playerID, skill, action, retry) {
		return nil
	}
	if err := e.validateCopiedOrLearnedSpell(skill, handSource, skillPurposeAttack); err != nil {
		return err
	}

	target, err = e.spellAreaSelection(skill, target, action)
	if err != nil {
		return err
	}
	target, err = e.normalizeDeclaredSpellTarget(playerID, skill, target)
	if err != nil {
		return err
	}
	if (target.Type == "" || target.Type == "none") && e.spellAreaForTarget(skill, target) == SpellAreaFrontRow {
		target.Type = "unit"
		if err := e.setDeclaredTargetSeat(playerID, action.Data, &target); err != nil {
			return err
		}
		board := e.targetBoard(playerID, target)
		if !e.liveSeat(board) || e.State.Players[board].GetFrontRow() < 0 {
			return fmt.Errorf("no opposing front row")
		}
		target.Position = Position{Col: 1, Row: e.State.Players[board].GetFrontRow()}
	}
	targetUnit := e.spellTargetUnitForCaster(playerID, target)

	options, err := e.prepareSpellOptions(playerID, skill, target, action)
	if err != nil {
		return err
	}
	oracleGloryBonus := 0
	if isScroll {
		oracleGloryBonus, err = e.validateOracleGlorySupport(playerID, skill, action)
		if err != nil {
			return err
		}
	}
	if len(boostIDsRaw) > 0 && !canSkillBeBoosted(skill) {
		return fmt.Errorf("skill cannot be boosted")
	}
	// Process boost skills (法术强化)
	boostIDs := stringsFromAnySlice(boostIDsRaw)
	boostSkillIDs, boostScrollIDs := e.splitBoostIDs(ps, boostIDs)
	boostSkills, _, err := e.collectSkillUses(ps, boostSkillIDs, skillPurposeAttackBoost, map[string]bool{instanceID: true}, forms, skill)
	if err != nil {
		return err
	}
	usedBoostIDs := mergeSkillIDSet(map[string]bool{instanceID: true}, skillIDSet(boostSkills))
	boostScrolls, _, err := e.collectHandBoostScrollUses(ps, boostScrollIDs, usedBoostIDs, skillPurposeAttackBoost, forms, skill)
	if err != nil {
		return err
	}
	boostSources := append(append([]*CardInstance{}, boostSkills...), boostScrolls...)
	hasPierce := e.spellHasPierceWithBoosts(playerID, skill, boostSources) || options.Pierce
	if err := e.validateSpellTargetWithPierce(playerID, skill, target, hasPierce); err != nil {
		return err
	}
	// Check range before offering a choice. Legacy occupied centers keep their
	// deterministic default, while empty centers require an occupied square.
	if target.AreaOrigin == nil && e.spellAreaForTarget(skill, target) == SpellAreaSquare &&
		(target.Area == SpellAreaSquare || skill.copySource != nil || targetUnit == nil) {
		handled, err := e.chooseEffectSpellSquare(playerID, skill, target, func(chosen SpellTarget) error {
			data := copyActionData(action)
			data["area_col"] = float64(chosen.AreaOrigin.Col)
			data["area_row"] = float64(chosen.AreaOrigin.Row)
			return retry(ActionMessage{Data: data})
		})
		if handled {
			return err
		}
	}
	extraTargets := make([]SpellTarget, 0, 1)
	if hasExtraTarget && (spellOffersExtraTarget(skill) || e.hasNextDriveSpellExtraTarget(ps, skill)) {
		extra := SpellTarget{Type: "unit", Position: extraTargetPos, OwnerID: target.OwnerID}
		if err := e.validateSpellExtraTargetForSkill(playerID, skill, target, extra, hasPierce); err != nil {
			return err
		}
		if extra.Position != target.Position || e.allowsSameSpellExtraTarget(ps, skill) {
			extraTargets = append(extraTargets, extra)
		}
	}
	if options.ExtraTargets != nil {
		additional, err := options.ExtraTargets(hasPierce)
		if err != nil {
			return err
		}
		extraTargets = append(extraTargets, additional...)
	}
	consumeNextExtraTargetModifier := e.hasNextSpellExtraTarget(ps, skill)
	extraTargets = e.expandSpellTargets(playerID, skill, target, extraTargets, boostSources)
	costPlan := newActionCostPlan(ps)
	var mainCosts costOptions
	switch {
	case handSource == nil:
		mainCosts = costPlan.skillUseCostOptions(e, skill, skillPurposeAttack, map[string]any{
			"spell_target":      target,
			"spell_target_unit": targetUnit,
		}, options.Discount)
	case scrollCost != nil:
		mainCosts = costOptions{copyElementCost(scrollCost)}
	default:
		mainCosts = costOptions{costPlan.cardPlayCost(e, handSource)}
	}
	var quotes spellQuotes
	quotes.add(skill, mainCosts, action)
	for _, boostSkill := range boostSkills {
		quotes.add(boostSkill, costPlan.skillUseCostOptions(e, boostSkill, skillPurposeAttackBoost, nil, 0), action)
	}
	for _, boostScroll := range boostScrolls {
		quotes.add(boostScroll, costOptions{costPlan.cardPlayCost(e, boostScroll)}, action)
	}
	quote := quotes.choose(e, ps, action, nil, false)
	paymentParts, totalCost := quote.parts, quote.total
	cost := paymentParts[0].cost
	if err := e.validateOwnCost(playerID, skill, cost, action); err != nil {
		return err
	}
	if !e.canPayCost(ps, totalCost) {
		return fmt.Errorf("not enough elements for boost skills")
	}
	spellSources := append([]*CardInstance{skill}, boostSources...)
	tapCosts, handled, err := e.prepareSpellTapCosts(playerID, spellSources, action, retry)
	if handled || err != nil {
		return err
	}
	var reservedSacrificeTargets []*CardInstance
	for _, tap := range tapCosts {
		reservedSacrificeTargets = append(reservedSacrificeTargets, tap.target)
	}
	sacrifices, handled, err := e.prepareSpellSacrifices(playerID, spellSources, reservedSacrificeTargets, action, retry)
	if handled || err != nil {
		return err
	}

	// Pay costs and set cards horizontal only after all validation succeeds.
	if copiedItem && len(boostSources) > 0 && !boolFromData(action.Data, "copy_payment_done") {
		e.setPendingPayment(playerID, "copied_spell_payment", "确认复制法术及强化的支付", []map[string]any{{"instance_id": "pay", "name": "支付并施放", "zone": "choice"}}, 1, 1, quotes.totals(), false, nil, func(_ []string, choice map[string]any) error {
			data := copyActionData(action)
			data["copy_payment_done"] = true
			data["payment"] = choice["payment"]
			return retry(ActionMessage{Data: data})
		})
		return nil
	}
	actualPayment, _, _ := e.cardPaymentPlanForAction(ps, skill, cost, totalCost, paymentPurposeUse, action)
	if actualPayment == nil && hasCopiedSpellUse(skill, boostSources) {
		available := copyElements(ps.Elements)
		e.retryCopiedSpellPayment(playerID, action, quotes.totals(), available, ps.StrictArcane, retry)
		return nil
	}
	if actualPayment != nil {
		if handled, err := e.prepareUsePaymentAttributions(ps, paymentParts, actualPayment, action, retry); handled || err != nil {
			if err != nil && hasCopiedSpellUse(skill, boostSources) {
				available := copyElements(ps.Elements)
				e.retryCopiedSpellPayment(playerID, action, quotes.totals(), available, ps.StrictArcane, retry)
				return nil
			}
			return err
		}
	}
	assignedPayments, _ := e.constrainedSpellPayments(ps, paymentParts, actualPayment, paymentAttributions(action))
	if !e.payCostForCardAction(ps, skill, cost, totalCost, paymentPurposeUse, action) {
		return fmt.Errorf("invalid payment")
	}
	e.commitSpellTapCosts(tapCosts)
	e.recordSpellUsePayments(ps, paymentParts, actualPayment, assignedPayments)
	if options.Commit != nil {
		options.Commit()
	}
	tracksMainSkillUse := !isScroll || copiedItem
	usedSkills := boostSkills
	if tracksMainSkillUse {
		physicalSpellSource(skill).IsHorizontal = true
		skill.IsHorizontal = true
		usedSkills = append([]*CardInstance{skill}, boostSkills...)
	}
	if handSource != nil {
		e.notifyCardPlayCostPaid(ps, handSource)
		_, idx := ps.FindHandCard(handSource.InstanceID)
		ps.RemoveFromHand(idx)
		e.addToGraveyard(playerID, handSource)
		e.emit(GameEvent{Type: "use_item", Player: -1, Data: map[string]any{"player": playerID, "card": cardToInfo(handSource), "elements": ps.Elements}})
	}
	tapSkills(boostSkills)

	if tracksMainSkillUse {
		e.applyMainSpellKeywords(ps, skill)
		// Main spell effects such as Red Moon reduce the combined cooldown.
		e.applySkillUseCooldownModifiers(ps, skill)
	}
	e.notifySkillUseCommitted(playerID, skill)
	for _, boost := range boostSources {
		e.notifySkillUseCommitted(playerID, boost)
	}
	// A boost's own use effect can establish its cooldown before penalties.
	e.applySkillUseCooldownModifiers(ps, boostSkills...)
	if tracksMainSkillUse {
		e.consumeNextSkillUseModifiers(ps, skill)
	}
	for _, boostSkill := range boostSkills {
		e.consumeNextSkillUseModifiersForPurpose(ps, boostSkill, skillPurposeAttackBoost)
	}
	e.moveHandSpellScrollsToGraveyard(ps, boostScrolls, "attack_boost")
	e.advanceMasteryForUsedSkills(playerID, usedSkills...)

	if options.ResolveInstead != nil {
		e.recordSpellAttack(playerID, skill)
		e.emit(GameEvent{Type: "spell_cast", Player: -1, Data: map[string]any{
			"cast_player": playerID,
			"attacker":    playerID,
			"skill":       cardToInfo(skill),
			"target":      target,
			"power":       0,
			"boost_count": len(boostSkills),
			"is_sorcery":  isSorcerySkill(skill.Card),
		}})
		e.resolveSpellTapCosts(playerID, tapCosts, options.ResolveInstead)
		return nil
	}

	resolveCastAfterTap := func() {
		e.commitSpellSacrifices(playerID, sacrifices)
		e.runResolution("cast after sacrifice", func() {
			e.applyCoralBellyFirstSpellAttackBonus(playerID, skill)
			if oracleGloryBonus > 0 {
				e.addTemporaryModifier(playerID, TemporaryModifier{
					Type:             TempModNextAttackSpellPowerBonus,
					SourceCardNumber: skill.Card.Number,
					SourceName:       skill.Card.Name,
					TargetInstanceID: skill.InstanceID,
					Amount:           oracleGloryBonus,
					RemainingUses:    1,
				})
			}
			powerTargets := append([]SpellTarget{target}, extraTargets...)
			totalPower, powerSources, powerBonuses := e.commitAttackSpellPower(playerID, skill, boostSources, powerTargets...)
			if len(extraTargets) > 0 {
				e.consumeNextDriveSpellExtraTarget(ps, skill)
			} else if consumeNextExtraTargetModifier {
				e.consumeNextSpellExtraTarget(ps, skill)
			}

			// Check if it's a 咒术 (sorcery - unblockable)
			isSorcery := isSorcerySkill(skill.Card)
			e.recordSpellAttack(playerID, skill)
			e.triggerMagicMothAfterFocusSpellCast(playerID, skill)
			spellCastData := map[string]any{
				"cast_player": playerID,
				"attacker":    playerID,
				"purpose":     string(skillPurposeAttack),
				"skill":       cardToInfo(skill),
				"target":      target,
				"power":       totalPower,
				"boost_count": len(boostSources),
				"is_sorcery":  isSorcery,
			}
			if handSource != nil {
				spellCastData["spell_scroll"] = true
			}
			spell := &SpellCast{AttackerID: playerID, Skill: skill, Target: target,
				TotalPower: totalPower, PowerSources: powerSources, BoostSkills: boostSources, ExtraTargets: extraTargets,
				attackPowerBonuses: powerBonuses}
			if !isSorcery {
				spellCastData["affected_positions"] = e.pendingSpellAffectedPositions(spell)
				spellCastData["power_sources"] = powerSources
			}
			e.emit(GameEvent{
				Type:   "spell_cast",
				Player: -1,
				Data:   spellCastData,
			})
			e.triggerEffects(TriggerOnSpellCast, skill, nil, spellCastData)
			e.dispatchPreparedSpell(spell, spellCastData, false)
		})
	}
	continueCast := func() {
		if handSource != nil {
			cancelled := false
			useData := map[string]any{"used_player": playerID, "cancel_item": &cancelled, "spell_scroll": true}
			resolveItem := func() {
				if cancelled {
					e.finishSkillUses(append([]*CardInstance{skill}, boostSources...)...)
				} else if copiedItem {
					e.runResolution("copied item use", func() {
						e.triggerAllFields(TriggerOnUseItem, playerID, handSource, useData)
					}, resolveCastAfterTap)
				} else {
					resolveCastAfterTap()
				}
			}
			if !spellSuppressesOpponentResponses(skill) && e.promptOpponentCounterTrap(playerID, TriggerOnUseItem, handSource, useData, resolveItem) {
				return
			}
			resolveItem()
		} else {
			resolveCastAfterTap()
		}
	}
	e.resolveSpellTapCosts(playerID, tapCosts, continueCast)
	return nil
}

// A missed attack can waive the cooldown it actually incurred, without
// erasing separate cooldown penalties or refunding a waived cost twice.
func (e *Engine) applyMainSpellKeywords(ps *PlayerState, skill *CardInstance) {
	skill.printedCooldownApplied = 0
	if !e.shouldSkipCooldown(ps, skill) {
		source := physicalSpellSource(skill)
		before := source.Statuses[StatusCooldown]
		e.ApplyKeywordOnSkillUse(source)
		skill.printedCooldownApplied = max(0, source.Statuses[StatusCooldown]-before)
	}
}

func (e *Engine) startFreeSpellCastNoBoost(playerID int, skill *CardInstance, target SpellTarget, extraData map[string]any) error {
	if playerID < 0 || playerID >= len(e.State.Players) || skill == nil || skill.Card == nil {
		return fmt.Errorf("invalid free spell cast")
	}
	ps := e.State.Players[playerID]
	if e.findSkill(ps, skill.InstanceID) != skill {
		return fmt.Errorf("skill not found in skill area or bound skills")
	}
	if err := e.validateSkillForPurpose(skill, skillPurposeAttack); err != nil {
		return err
	}
	target, err := e.normalizeDeclaredSpellTarget(playerID, skill, target)
	if err != nil {
		return err
	}
	if err := e.validateSpellTargetWithPierce(playerID, skill, target, e.skillHasPierce(playerID, skill)); err != nil {
		return err
	}
	if handled, err := e.chooseEffectSpellSquare(playerID, skill, target, func(chosen SpellTarget) error {
		return e.startFreeSpellCastNoBoost(playerID, skill, chosen, extraData)
	}); handled {
		return err
	}

	skill.usePayment = map[string]int{}
	skill.IsHorizontal = true
	e.applyMainSpellKeywords(ps, skill)
	e.applySkillUseCooldownModifiers(ps, skill)
	e.notifySkillUseCommitted(playerID, skill)
	e.advanceMasteryForUsedSkills(playerID, skill)

	e.applyCoralBellyFirstSpellAttackBonus(playerID, skill)
	totalPower, powerSources, powerBonuses := e.commitAttackSpellPower(playerID, skill, nil, target)

	isSorcery := isSorcerySkill(skill.Card)
	e.recordSpellCast(playerID, skill)
	e.triggerMagicMothAfterFocusSpellCast(playerID, skill)
	spellCastData := map[string]any{
		"cast_player": playerID,
		"attacker":    playerID,
		"purpose":     string(skillPurposeAttack),
		"skill":       cardToInfo(skill),
		"target":      target,
		"power":       totalPower,
		"boost_count": 0,
		"is_sorcery":  isSorcery,
		"free_cast":   true,
	}
	for key, value := range extraData {
		spellCastData[key] = value
	}
	spell := &SpellCast{AttackerID: playerID, Skill: skill, Target: target,
		TotalPower: totalPower, PowerSources: powerSources, attackPowerBonuses: powerBonuses}
	if !isSorcery {
		spellCastData["affected_positions"] = e.pendingSpellAffectedPositions(spell)
	}
	e.emit(GameEvent{Type: "spell_cast", Player: -1, Data: spellCastData})
	e.triggerEffects(TriggerOnSpellCast, skill, nil, spellCastData)
	e.dispatchPreparedSpell(spell, spellCastData, false)
	return nil
}

func (e *Engine) promptAttackBoostSpellCastCounters(attackerID int, boostSkills []*CardInstance, afterDone func()) bool {
	spell := e.State.PendingSpell
	if len(boostSkills) == 0 || spell == nil {
		return false
	}
	boostCounters := func(boost *CardInstance, data map[string]any) []*CardInstance {
		if spellSuppressesOpponentResponses(spell.Skill) {
			return nil
		}
		return e.enemyCounterTraps(attackerID, TriggerOnSpellCast, boost, data)
	}
	var promptNext func(int, bool)
	promptNext = func(index int, continuing bool) {
		for index < len(boostSkills) {
			if e.State.PendingSpell != spell {
				return
			}
			boost := boostSkills[index]
			index++
			if boost == nil || boost.Card == nil || boost.Statuses[iceSoulSealCancelledBoostStatus] > 0 {
				continue
			}
			cancelled := false
			power := 0
			for _, source := range spell.PowerSources {
				if source.InstanceID == boost.InstanceID {
					power = source.Power
					break
				}
			}
			data := map[string]any{
				"cast_player":  attackerID,
				"attacker":     attackerID,
				"skill":        cardToInfo(boost),
				"power":        power,
				"purpose":      string(skillPurposeAttackBoost),
				"is_sorcery":   isSorcerySkill(boost.Card),
				"boost_use":    true,
				"attack_boost": true,
				"cancel_boost": &cancelled,
			}
			continueAfterFieldEffects := func() {
				counters := boostCounters(boost, data)
				if e.promptCounterTrapQueue(counters, TriggerOnSpellCast, boost, data, func() {
					promptNext(index, true)
				}) {
					return
				}
				promptNext(index, true)
			}
			if e.triggerSpellUseFieldEffectsWithContinuation(attackerID, boost, data, continueAfterFieldEffects) {
				return
			}
			counters := boostCounters(boost, data)
			if e.promptCounterTrapQueue(counters, TriggerOnSpellCast, boost, data, func() {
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

func (e *Engine) shouldResolveSorceryHit(skill *CardInstance) bool {
	if skill == nil || skill.Card == nil {
		return false
	}
	if b, ok := cardBehavior(skill).(SorceryHitPolicyBehavior); ok && b.HasActiveSorceryHitPolicy(skill) {
		return b.ResolvesSorceryHit(skill)
	}
	return true
}
