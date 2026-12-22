package game

import "fmt"

// Nullification belongs to this battle, not the physical card. A later
// recalculation (e.g. Ice Soul Seal countering a boost) must keep it zero.
func (s *SpellCast) dissolvePower(id string) {
	if s.dissolvedPower == nil {
		s.dissolvedPower = make(map[string]bool)
	}
	s.dissolvedPower[id] = true
}

func (s *SpellCast) keepDissolvedPowerZero() {
	for i, source := range s.PowerSources {
		if s.dissolvedPower[source.InstanceID] {
			s.TotalPower = max(0, s.TotalPower-source.Power)
			s.PowerSources[i].Power = 0
		}
	}
}

// Resolve one additional source at a time. Costs, tap/sacrifice requirements
// and counter windows can change the next set of legal choices.
type iceBoostWindow struct {
	spell         *SpellCast
	player        int
	main          *CardInstance
	defending     bool
	defenseBoosts []*CardInstance
	overexerted   int
	initialPower  int
	added         bool
}

func (w *iceBoostWindow) purpose() skillPurpose {
	if w.defending {
		return skillPurposeDefenseBoost
	}
	return skillPurposeAttackBoost
}

func (w *iceBoostWindow) power(e *Engine) int {
	if !w.defending {
		return w.spell.TotalPower
	}
	mains := []*CardInstance{w.main}
	power := e.defenseSourcePower(w.player, w.main, mains)
	for _, boost := range w.defenseBoosts {
		power += e.defenseSourcePower(w.player, boost, mains)
	}
	return power
}

func (w *iceBoostWindow) contribution(e *Engine, card *CardInstance, bonuses spellPowerBonuses) int {
	data := map[string]any{"stat": "power"}
	if !w.defending {
		data["spell_target"] = w.spell.Target
		data["spell_targets"] = append([]SpellTarget{w.spell.Target}, w.spell.ExtraTargets...)
		if unit := e.spellTargetUnitForCaster(w.player, w.spell.Target); unit != nil {
			data["spell_target_unit"] = unit
		}
	}
	return e.effectiveSkillPowerForPurposeWithData(w.player, card, w.main, w.purpose(), data, bonuses)
}

func (w *iceBoostWindow) prompt(e *Engine) {
	if e.State.PendingSpell != w.spell || !e.liveSeat(w.player) {
		return
	}
	candidates, choices := w.candidates(e)
	if len(candidates) == 0 {
		w.finish(e)
		return
	}
	power := w.power(e)
	required := e.requiredDefensePowerForSpell(w.spell.Skill, w.spell.TotalPower)
	label := fmt.Sprintf("主攻 %s · 当前 %d 威", w.main.Card.Name, power)
	if w.defending {
		label = fmt.Sprintf("主防 %s · 当前 %d 威，需 %d 威", w.main.Card.Name, power, required)
	}
	context := map[string]any{"defending": w.defending, "power": power, "required_power": required, "initial_power": w.initialPower, "main_id": w.main.InstanceID}
	e.SetPendingActionWithErrorAndContext(w.player, "ice_dissolve_boost", label+"。可继续强化，或不选牌结束。", candidates, 0, 1, nil, w.defending, context,
		func(ids []string, data map[string]any) error {
			if e.State.PendingSpell != w.spell || !e.liveSeat(w.player) {
				return fmt.Errorf("本次法术已结束")
			}
			if len(ids) == 0 {
				w.finish(e)
				return nil
			}
			card := choices[ids[0]]
			if card == nil {
				return fmt.Errorf("请选择本次可用的强化法术")
			}
			return w.use(e, card, ActionMessage{Data: data})
		})
}

func (w *iceBoostWindow) finish(e *Engine) {
	if w.defending {
		mains := []*CardInstance{w.main}
		if w.added && e.promptDispelDefenseSpellIfEligible(w.spell.AttackerID, w.player, mains, w.defenseBoosts, w.overexerted) {
			return
		}
		e.finishDefenseResolution(w.player, mains, w.defenseBoosts, w.overexerted)
	} else if w.added && w.spell.defense != nil {
		// Keep delegated defense with the same seat, but invalidate responses
		// drafted for the original power.
		e.setDefenseResponder(w.spell, w.spell.defense.target, w.spell.defense.responder)
	}
}

func (w *iceBoostWindow) costs(e *Engine, card *CardInstance) costOptions {
	ps := e.State.Players[w.player]
	physical := physicalSpellSource(card)
	if physical.Card.IsSkill() {
		if e.findSkill(ps, physical.InstanceID) != physical || e.validateSkillForPurpose(card, w.purpose(), w.main) != nil {
			return nil
		}
		return e.skillUseCostOptions(ps, card, w.purpose(), nil, 0)
	}
	if hand, _ := ps.FindHandCard(physical.InstanceID); hand != physical || e.actionRestricted(RuleUseItem, nil) ||
		e.validateHandSpellScrollForPurpose(card, w.purpose(), w.main) != nil {
		return nil
	}
	return e.cardPlayCostOptions(ps, physical)
}

func (w *iceBoostWindow) candidates(e *Engine) ([]map[string]any, map[string]*CardInstance) {
	if !canSkillBeBoosted(w.main) || w.main.Statuses[iceSoulSealCancelledBoostStatus] > 0 {
		return nil, nil
	}
	ps := e.State.Players[w.player]
	used := skillIDSet(w.spell.BoostSkills)
	used[w.main.InstanceID] = true
	// A counter can remove a committed boost from the active list. Its
	// allocated contribution still identifies a card already used here.
	for id := range w.spell.attackPowerBonuses {
		used[id] = true
	}
	for _, card := range w.spell.usedDefenseSpells {
		used[card.InstanceID] = true
	}
	var available []*CardInstance
	if w.defending {
		for _, unit := range e.getAllFieldCards(ps) {
			if !unit.IsSetCounter && (unit.Card.IsHero() || unit.Card.IsCompanion() || isEquipmentCard(unit.Card)) && e.canConsumeCard(unit) {
				available = append(available, unit)
			}
		}
	}
	var candidates []map[string]any
	choices := map[string]*CardInstance{}
	for _, physical := range append(e.ruleSources(ps), ps.Hand...) {
		if physical == nil || used[physical.InstanceID] || !isSpellLikeCard(physical.Card) {
			continue
		}
		forms := []*CardInstance{physical}
		if _, copying := cardBehavior(physical).(SpellCopyBehavior); copying {
			forms = nil
			for _, donor := range e.spellCopies(physical, w.purpose(), w.main) {
				forms = append(forms, e.copiedSpellForm(physical, donor))
			}
		}
		for i, card := range forms {
			costs := w.costs(e, card)
			if len(costs) == 0 || !e.canMeetIceBoostRequirements(w.player, card) {
				continue
			}
			cost := costs.choose(e, ps, card, paymentPurposeUse, ActionMessage{})
			if w.defending {
				cost = costs.defenseCost(e, ps, available, ActionMessage{})
				if !e.canPayCostWithOverexertOptions(ps, cost, available, e.playerHasLightWildcard(ps)) {
					continue
				}
			} else if !e.canPayCostForCardAction(ps, card, cost, cost, paymentPurposeUse, ActionMessage{}) {
				continue
			}
			id, zone := physical.InstanceID, "skill"
			if !physical.Card.IsSkill() {
				zone = "hand"
			}
			candidate := candidateInfo(card, zone, "own")
			if len(forms) > 1 {
				id = fmt.Sprintf("%s:copy:%d", id, i)
				candidate["instance_id"] = id
			}
			if card != physical {
				candidate["name"] = physical.Card.Name + " · " + card.Card.Name
			}
			bonuses := e.allocateSpellPowerBonuses(w.player, nil, []*CardInstance{card}, w.purpose(), w.purpose(), false)
			candidate["power"] = w.contribution(e, e.spellDeclarationPreview(card, w.purpose()), bonuses)
			candidate["is_main"] = false
			costs.project(candidate, "payment_cost", cost)
			candidates = append(candidates, candidate)
			choices[id] = card
		}
	}
	return candidates, choices
}

func (e *Engine) canMeetIceBoostRequirements(player int, card *CardInstance) bool {
	if b, ok := cardBehavior(card).(SpellSupportBehavior); ok && b.HasActiveSpellSupport(card) {
		for _, unit := range e.getAllFieldCards(e.State.Players[player]) {
			if b.SpellSupportPower(e.skillContext(player, card), unit) > 0 {
				return true
			}
		}
		return false
	}
	if b, ok := cardBehavior(card).(SpellTapCostBehavior); ok && b.HasActiveSpellTapCost(card) && !b.OptionalSpellTapCost() {
		for _, unit := range e.getAllFieldCards(e.State.Players[player]) {
			if _, ok := b.SpellTapCostBonus(e.skillContext(player, card), unit); ok {
				return true
			}
		}
		return false
	}
	if b, ok := cardBehavior(card).(SpellSacrificeBehavior); ok {
		for _, unit := range e.getAllFieldCards(e.State.Players[player]) {
			if unit.Card.IsCompanion() && unit.Card.Category == b.SpellSacrificeElement() {
				return true
			}
		}
		return false
	}
	return true
}

func (w *iceBoostWindow) use(e *Engine, card *CardInstance, action ActionMessage) error {
	ps := e.State.Players[w.player]
	costs := w.costs(e, card)
	if e.State.PendingSpell != w.spell || len(costs) == 0 {
		return fmt.Errorf("该强化法术已不可用")
	}
	ids := stringsFromAnySlice(anySliceFromData(action.Data, "overexert_ids"))
	if len(ids) > 0 && !w.defending {
		return fmt.Errorf("攻击强化不能透支")
	}
	units, err := e.collectOverexertUnits(ps, ids)
	if err != nil {
		return err
	}
	var cost, payment map[string]int
	var ok bool
	if w.defending {
		cost = costs.defenseCost(e, ps, units, action)
		payment, _, ok = e.paymentPlanFromAvailableForAction(ps, e.availableElementsWithOverexert(ps, units), e.availableStrictArcaneWithOverexert(ps, units), cost, action, e.playerHasLightWildcard(ps))
	} else {
		cost = costs.choose(e, ps, card, paymentPurposeUse, action)
		payment, _, ok = e.cardPaymentPlanForAction(ps, card, cost, cost, paymentPurposeUse, action)
	}
	if !ok {
		return fmt.Errorf("强化费用不足或支付无效")
	}
	retry := func(a ActionMessage) error { return w.use(e, card, a) }
	sources := []*CardInstance{card}
	supports, handled, err := e.prepareSpellSupports(w.player, sources, action, retry)
	if handled || err != nil {
		return err
	}
	taps, handled, err := e.prepareSpellTapCosts(w.player, sources, action, retry)
	if handled || err != nil {
		return err
	}
	reserved := append([]*CardInstance{}, units...)
	for _, tap := range taps {
		reserved = append(reserved, tap.target)
	}
	sacrifices, handled, err := e.prepareSpellSacrifices(w.player, sources, reserved, action, retry)
	if handled || err != nil {
		return err
	}
	if w.defending {
		ok = e.payDefenseCostWithOptions(ps, cost, action, units, e.playerHasLightWildcard(ps))
	} else {
		ok = e.payCostForCardAction(ps, card, cost, cost, paymentPurposeUse, action)
	}
	if !ok {
		return fmt.Errorf("强化支付无效")
	}
	w.added = true
	w.overexerted += len(units)
	supports.commit()
	e.commitSpellTapCosts(taps)
	e.recordSpellUsePayments(ps, []spellPaymentPart{{card: card, cost: cost}}, payment)
	e.destroyFuyeDoomedAfterExert(units)
	if physicalSpellSource(card).Card.IsSkill() {
		tapSkills(sources)
		e.notifySkillUseCommitted(w.player, card)
		e.applySkillUseCooldownModifiers(ps, card)
		e.consumeNextSkillUseModifiersForPurpose(ps, card, w.purpose())
		e.advanceMasteryForUsedSkills(w.player, card)
	} else {
		use := "attack_boost"
		if w.defending {
			use = "defense"
		} else {
			e.notifySkillUseCommitted(w.player, card)
		}
		e.moveHandSpellScrollsToGraveyard(ps, sources, use)
	}
	e.runResolution("ice dissolve boost",
		func() { e.commitSpellSacrifices(w.player, sacrifices) },
		func() { e.resolveSpellTapCosts(w.player, taps, func() { w.appendBoost(e, card, units) }) })
	return nil
}

func (w *iceBoostWindow) appendBoost(e *Engine, card *CardInstance, units []*CardInstance) {
	spell := w.spell
	if e.State.PendingSpell != spell {
		return
	}
	sources := []*CardInstance{card}
	bonuses := e.allocateSpellPowerBonuses(w.player, nil, sources, w.purpose(), w.purpose(), true)
	power := w.contribution(e, card, bonuses)
	if w.defending {
		w.defenseBoosts = append(w.defenseBoosts, card)
		spell.usedDefenseSpells = append(spell.usedDefenseSpells, card)
		if spell.defensePowerBonuses == nil {
			spell.defensePowerBonuses = spellPowerBonuses{}
		}
		spell.defensePowerBonuses[card.InstanceID] = bonuses[card.InstanceID]
	} else {
		spell.BoostSkills = append(spell.BoostSkills, card)
		if spell.attackPowerBonuses == nil {
			spell.attackPowerBonuses = spellPowerBonuses{}
		}
		spell.attackPowerBonuses[card.InstanceID] = bonuses[card.InstanceID]
		spell.PowerSources = append(spell.PowerSources, spellPowerSourceForCard(card, power, false))
		spell.TotalPower += power
		e.recordSpellUse(w.player, card, false)
	}
	e.emit(GameEvent{Type: "spell_reaction", Player: -1, Data: map[string]any{
		"player": w.player, "card": cardToInfo(card), "effect": "ice_dissolve_boost", "defense_use": w.defending,
		"power": w.power(e), "boost_power": power,
	}})
	next := func() {
		// Canceled attack boosts have already left BoostSkills. Defense keeps
		// its marker until finishDefenseResolution filters canceled sources.
		if !w.defending && card.Statuses[iceSoulSealCancelledBoostStatus] > 0 {
			delete(card.Statuses, iceSoulSealCancelledBoostStatus)
		}
		w.prompt(e)
	}
	if w.defending {
		if e.promptDefenseSpellCastCounters(w.player, []*CardInstance{w.main}, sources, units, false, next) {
			return
		}
	} else if e.promptAttackBoostSpellCastCounters(w.player, sources, next) {
		return
	}
	next()
}
