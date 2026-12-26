package game

import (
	"eraofarcane/cards"
	"eraofarcane/model"
	"fmt"
	"maps"
	"slices"
	"sort"
)

func cardToInfo(ci *CardInstance) map[string]any {
	if ci == nil {
		return nil
	}
	attack := ci.Card.Attack + ci.AttackBonus
	if (ci.Card.IsCompanion() || ci.Card.IsHero()) && ci.Card.Attack < 0 && ci.AttackBonus > 0 {
		attack = ci.AttackBonus
	}
	info := map[string]any{
		"instance_id":               ci.InstanceID,
		"owner":                     ci.OwnerID,
		"number":                    ci.Card.Number,
		"name":                      ci.Card.Name,
		"type":                      ci.Card.Type,
		"category":                  ci.Card.Category,
		"tag":                       ci.Card.Tag,
		"description":               ci.Card.Description,
		"base_attack":               ci.Card.Attack,
		"base_power":                ci.Card.Power,
		"attack":                    attack,
		"life":                      maxLife(ci),
		"power":                     ci.Card.Power + ci.PowerBonus,
		"duration":                  ci.Card.Duration,
		"elements_cost":             ci.Card.ElementsCost,
		"elements_gain":             effectiveElementsGain(ci),
		"elements_expense":          ci.Card.ElementsExpense,
		"current_life":              ci.CurrentLife,
		"current_attack":            effectiveCurrentAttack(ci),
		"is_horizontal":             ci.IsHorizontal,
		"is_terrain":                cards.IsTerrain(ci.Card.Number),
		"is_companion":              ci.Card.IsCompanion(),
		"is_consumable":             cards.IsConsumable(ci.Card.Number),
		"is_equipment":              cards.IsEquipment(ci.Card.Number),
		"is_spell_scroll":           isSpellScrollCard(ci.Card),
		"equipment_subtype":         restrictedEquipmentSubtype(ci.Card),
		"is_drive":                  hasCardTag(ci.Card, "驱动"),
		"boost_grants_pierce":       ci.Card.Number == "3121015",
		"preparation":               cardPreparationUI(ci),
		"is_weapon":                 cards.IsWeapon(ci.Card.Number),
		"can_attack_from_non_front": cardCanAttackFromNonFront(ci),
		"has_taunt":                 cardHasTaunt(ci),
		"has_global_spell_range":    cardHasActiveGlobalSpellRange(ci),
		"is_counter_trap":           isCounterTrapCard(ci.Card.Number),
		"can_normal_counter_use":    counterAllowsNormalUse(ci),
		"is_set_counter":            ci.IsSetCounter,
		"statuses":                  copyStatuses(ci.Statuses),
		"position":                  ci.Position,
		"output_path":               ci.Card.OutputPath,
		"used_this_turn":            ci.UsedThisTurn,
		"ultimate_used":             ci.UltimateUsed,
		"uses_remaining":            ci.UsesRemaining,
	}
	addCardEffectMetadata(info, ci.Card)
	if len(ci.BoundSkills) > 0 {
		info["bound_skills"] = cardsToInfo(ci.BoundSkills)
	}
	if cardHasShielding(ci) {
		info["has_shielding"] = true
	}
	switch cardBehavior(ci).(type) {
	case Card2121102FireCloudFan:
		info["allow_open_lane_spell"] = true
	case Card3521104Sin:
		if tag := sinPierceTag(ci); tag != "" {
			info["pierce_companion_tag"] = tag
		}
	case Card3601101BloodFeast:
		info["friendly_target_only"] = true
	case Card3221104WaterEscape:
		info["requires_unstealthed_target"] = true
	}
	if len(ci.UnderCards) > 0 {
		info["under_cards"] = cardsToInfo(ci.UnderCards)
	}
	if attached := attachedBehaviorsInfo(ci); len(attached) > 0 {
		info["attached_behaviors"] = attached
	}

	hasPerTurn := cardHasActivePerTurn(ci)
	hasUltimate := cardHasActiveUltimate(ci)
	info["has_per_turn"] = hasPerTurn
	info["has_prayer"] = cardHasActivePrayer(ci)
	info["has_ultimate"] = hasUltimate
	info["per_turn_requires_tap"] = abilityRequiresTap(ci, TriggerPerTurn)
	info["ultimate_requires_tap"] = abilityRequiresTap(ci, TriggerUltimate)
	if b, ok := cardBehavior(ci).(AbilityElementCostBehavior); ok {
		costs := make(map[string]map[string]int)
		if cost := b.AbilityElementCost(TriggerPerTurn); hasPerTurn && len(cost) != 0 {
			costs["per_turn"] = cost
		}
		if cost := b.AbilityElementCost(TriggerUltimate); hasUltimate && len(cost) != 0 {
			costs["ultimate"] = cost
		}
		if len(costs) > 0 {
			info["ability_costs"] = costs
		}
	}
	if cardHasActiveSpellReaction(ci) {
		info["can_react"] = true
	}

	if hasPerTurn {
		info["per_turn_limit"] = perTurnLimit(ci)
		info["per_turn_unlimited"] = cardHasRepeatableActiveAbility(ci)
		info["per_turn_label"] = "回合技"
		behavior := behaviorForNumber(ci.Card.Number)
		if labeler, ok := behavior.(PerTurnLabelBehavior); ok {
			if label := labeler.PerTurnLabel(ci); label != "" {
				info["per_turn_label"] = label
			}
		}
	}
	if requirement := summonDevourRequirement(ci); len(requirement) > 0 {
		info["devour_requirement"] = requirement
	}
	if requirement := summonDevourCardRequirement(ci); requirement.Count > 0 {
		info["devour_card_requirement"] = requirement
	}

	// Mark spell-like skills and spell scrolls.
	if isSpellLikeCard(ci.Card) {
		info["is_defense_only"] = isDefenseOnlySkill(ci.Card)
		sorcery := isSorcerySkill(ci.Card)
		info["is_sorcery"] = sorcery
		if sorcery {
			// Older matches may carry a spell bonus on a skill with no power.
			info["power"] = ci.Card.Power
		}
		info["needs_target"] = skillNeedsTargetInstance(ci)
		if skillTargetsOnlyCompanions(ci) {
			info["companion_target_only"] = true
		}
		info["has_pierce"] = cardHasPierce(ci)
		if friendly, ok := behaviorForNumber(ci.Card.Number).(FriendlySpellTargetBehavior); ok && friendly.HasActiveFriendlySpellTarget(ci) && friendly.AllowsFriendlySpellTarget() {
			info["allows_friendly_target"] = true
		}
		info["can_attack"] = canUseSkillForPurpose(ci.Card, skillPurposeAttack)
		info["can_defend"] = canUseSkillForPurpose(ci.Card, skillPurposeDefend)
		info["can_attack_boost"] = canUseSkillForPurpose(ci.Card, skillPurposeAttackBoost)
		info["can_defense_boost"] = canUseSkillForPurpose(ci.Card, skillPurposeDefenseBoost)
		if element := defenseOnlyBoostElement(ci.Card); element != "" {
			info["defense_only_boost_element"] = element
		}
		info["can_react"] = cardHasActiveSpellReaction(ci)
		info["can_boost"] = info["can_attack_boost"]
		info["can_be_boosted"] = canSkillBeBoosted(ci)
		info["spell_area"] = spellArea(ci)
	}
	if ci.copySource != nil {
		info["copy_source"] = cardToInfo(physicalSpellSource(ci))
	}

	return info
}

func cardsToInfo(cards []*CardInstance) []map[string]any {
	result := make([]map[string]any, len(cards))
	for i, c := range cards {
		result[i] = cardToInfo(c)
	}
	return result
}

func effectiveCurrentAttack(card *CardInstance) int {
	if card == nil {
		return 0
	}
	return max(max(card.CurrentAttack, 0)+card.AttackBonus+card.TurnAttackBonus, 0)
}

func (e *Engine) cardToInfo(ci *CardInstance) map[string]any {
	info := cardToInfo(ci)
	if info == nil {
		return nil
	}
	if isCombatSpellCard(ci.Card) && ci.OwnerID >= 0 && ci.OwnerID < len(e.State.Players) {
		if owner := e.State.Players[ci.OwnerID]; owner != nil && e.findSkill(owner, ci.InstanceID) == ci {
			power := e.currentSpellPower(ci)
			info["power"] = power
			e.addCurrentSpellAttack(info, ci, power)
			attackOnly, useBonus := scopedNextPower(owner, ci)
			if useBonus != 0 {
				// Apply the reserved amount before scaling and weakening.
				info["next_use_power"] = e.currentSpellPower(ci, spellPowerBonuses{ci.InstanceID: useBonus})
			}
			if attackOnly {
				info["next_attack_power"] = e.effectiveSkillPowerForPurpose(ci.OwnerID, ci, skillPurposeAttack)
			}
		}
	}
	info["elements_gain"] = e.effectiveElementsGain(ci)
	if providesStrictArcaneOnly(ci) {
		info["strict_arcane_only"] = true
	}
	info["can_attack_from_non_front"] = !e.hasEffectiveStatus(ci, StatusPetrify) && cardCanAttackFromNonFront(ci)
	if len(ci.BoundSkills) > 0 {
		info["bound_skills"] = e.cardsToInfo(ci.BoundSkills)
	}
	if len(ci.UnderCards) > 0 {
		info["under_cards"] = e.cardsToInfo(ci.UnderCards)
	}
	return info
}

func (e *Engine) addCurrentSpellAttack(info map[string]any, spell *CardInstance, power int) {
	if isDefenseOnlySkill(spell.Card) && spell.Card.Attack < 0 {
		return
	}
	attack := e.currentSpellAttack(spell, power, true)
	info["current_attack"] = attack
	if spell.Card.Attack >= 0 || attack > 0 {
		info["attack"] = attack
	}
}

// The displayed attack previews the next use. A transfer only takes bonuses
// already active on the field, before the source leaves play.
func (e *Engine) currentSpellAttack(spell *CardInstance, power int, includeNextUse bool) int {
	base := max(spell.Card.Attack+spell.spellBonuses().DamageBonus, 0)
	attack := e.spellAttackWithoutTemporaryBonuses(spell.OwnerID, spell, base, nil, skillPurposeCurrent,
		map[string]any{"stat": "damage", "final_power": power})
	return max(attack+e.spellDamageBonus(spell.OwnerID, spell, includeNextUse), 0)
}

func (e *Engine) cardsToInfo(cards []*CardInstance) []map[string]any {
	result := make([]map[string]any, len(cards))
	for i, c := range cards {
		result[i] = e.cardToInfo(c)
	}
	return result
}

func deckSummaryToInfo(deck []*CardInstance) []map[string]any {
	type summary struct {
		card  *model.Card
		count int
	}

	byNumber := map[string]*summary{}
	for _, ci := range deck {
		if ci == nil || ci.Card == nil {
			continue
		}
		number := ci.Card.Number
		entry := byNumber[number]
		if entry == nil {
			entry = &summary{card: ci.Card}
			byNumber[number] = entry
		}
		entry.count++
	}

	numbers := make([]string, 0, len(byNumber))
	for number := range byNumber {
		numbers = append(numbers, number)
	}
	sort.Strings(numbers)

	result := make([]map[string]any, 0, len(numbers))
	for _, number := range numbers {
		entry := byNumber[number]
		card := entry.card
		info := map[string]any{
			"number":           card.Number,
			"name":             card.Name,
			"type":             card.Type,
			"category":         card.Category,
			"tag":              card.Tag,
			"description":      card.Description,
			"attack":           card.Attack,
			"life":             card.Life,
			"power":            card.Power,
			"duration":         card.Duration,
			"elements_cost":    card.ElementsCost,
			"elements_gain":    card.ElementsGain,
			"elements_expense": card.ElementsExpense,
			"output_path":      card.OutputPath,
			"count":            entry.count,
			"is_terrain":       cards.IsTerrain(card.Number),
			"is_consumable":    cards.IsConsumable(card.Number),
			"is_equipment":     cards.IsEquipment(card.Number),
			"is_weapon":        cards.IsWeapon(card.Number),
		}
		addCardEffectMetadata(info, card)
		result = append(result, info)
	}

	return result
}

func addCardEffectMetadata(info map[string]any, card *model.Card) {
	if card == nil {
		return
	}
	if len(card.EffectCategories) > 0 {
		info["effect_categories"] = card.EffectCategories
	}
	if len(card.EffectOptionality) > 0 {
		info["effect_optionality"] = card.EffectOptionality
	}
}

func turnOrderLabel(playerID int, firstPlayer int) string {
	if playerID == firstPlayer {
		return "先手"
	}
	return "后手"
}

func (e *Engine) playerStateToInfo(ps *PlayerState, isOwner bool) map[string]any {
	info := map[string]any{
		"player_id":                      ps.PlayerID,
		"light_wildcard":                 e.playerHasLightWildcard(ps),
		"light_cost_wildcard":            e.playerHasLightCostWildcard(ps),
		"player_name":                    ps.PlayerName,
		"hero":                           e.projectCardForPlayer(ps, ps.Hero, isOwner),
		"elements":                       displayElementPool(ps.Elements),
		"strict_arcane":                  ps.StrictArcane,
		"duplicate_equipment_subtypes":   playerCanEquipDuplicateSubtypes(ps),
		"shield":                         ps.Shield,
		"cannot_gain_shield":             ps.CannotGainShield,
		"next_red_moon_duration":         ps.NextRedMoonDuration,
		"next_red_moon_cooldown":         ps.NextRedMoonCooldown,
		"charge":                         ps.Charge,
		"temp_modifiers":                 append([]TemporaryModifier(nil), ps.TempModifiers...),
		"deck_count":                     len(ps.Deck),
		"graveyard":                      e.cardsToInfo(ps.Graveyard),
		"exile_count":                    len(ps.Exile),
		"discarded_hand_count_this_turn": ps.DiscardedHandCountThisTurn,
	}
	if e.isTeamGame() {
		info["team"] = e.State.Mode.Team(ps.PlayerID)
		info["defeated"] = ps.Defeated
		info["turn_ready"] = ps.TurnReady
		info["hand_count"] = len(ps.Hand)
	}

	// Units grid
	units := [3][3]any{}
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			units[col][row] = e.projectCardForPlayer(ps, ps.Units[col][row], isOwner)
		}
	}
	info["units"] = units

	// Terrain grid
	terrain := [3][3]any{}
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			if card := ps.Terrain[col][row]; card != nil {
				view := e.projectCardForPlayer(ps, card, isOwner)
				view["can_be_destroyed"] = terrainCanBeDestroyed(card)
				terrain[col][row] = view
			}
		}
	}
	info["terrain"] = terrain

	// Skills
	skills := make([]any, skillSlotCapacity(ps))
	for i := range skills {
		skills[i] = e.projectCardForPlayer(ps, ps.Skills[i], isOwner)
	}
	info["skills"] = skills
	info["skill_slot_capacity"] = len(skills)

	// Equipment
	equipment := make([]any, equipmentSlotCapacity(ps))
	for i := range equipment {
		if !isOwner && ps.Equipment[i] != nil && ps.Equipment[i].IsSetCounter {
			equipment[i] = hiddenCounterInfo(ps.Equipment[i])
		} else {
			equipment[i] = e.projectCardForPlayer(ps, ps.Equipment[i], isOwner)
		}
	}
	info["equipment"] = equipment
	info["equipment_slot_capacity"] = len(equipment)

	if isOwner {
		if !e.isTeamGame() && e.tutorial == nil {
			info["manual_trigger_order"] = e.manualOrder[ps.PlayerID]
		}
		if e.State.Phase == PhaseMain && e.mayPlay(ps.PlayerID) {
			costs, options := e.attackTargetCostOverrides(ps)
			if len(costs) > 0 {
				info["attack_target_costs"] = costs
			}
			if len(options) > 0 {
				info["attack_target_cost_options"] = options
			}
		}
		// Show full hand
		info["hand"] = e.cardsToInfoWithEffectiveCosts(ps, ps.Hand, false)
		info["deck_summary"] = deckSummaryToInfo(ps.Deck)
		info["exile"] = e.cardsToInfo(ps.Exile)
		if e.hasForesightOrbActive(ps.PlayerID) {
			info["top_deck_preview"] = e.cardsToInfo(ps.Deck[:min(3, len(ps.Deck))])
		}
		info["skill_pool"] = e.cardsToInfoWithEffectiveCosts(ps, ps.SkillPool, true)
	} else {
		// Only show count
		info["hand_count"] = len(ps.Hand)
		revealed := make([]*CardInstance, 0)
		for _, card := range ps.Hand {
			if ps.RevealedHand[card.InstanceID] {
				revealed = append(revealed, card)
			}
		}
		info["revealed_hand"] = e.cardsToInfo(revealed)
		info["skill_pool_count"] = len(ps.SkillPool)
	}

	return info
}

func displayElementPool(pool map[string]int) map[string]int {
	copied := make(map[string]int, len(pool))
	for element, amount := range pool {
		copied[element] = amount
	}
	return copied
}

// Publish only the target-dependent part of an owner's attack cost. The
// payment workspace still applies one-shot modifiers in declaration order.
func (e *Engine) attackTargetCostOverrides(ps *PlayerState) (map[string]map[string]map[string]int, map[string]map[string][]map[string]int) {
	sources := e.ruleSources(ps)
	hasCostModifier := false
	for _, source := range sources {
		if modifier, ok := cardBehavior(source).(SkillUseCostModifier); ok &&
			!e.hasEffectiveStatus(source, StatusPetrify) && modifier.HasActiveSkillUseCostModifier(source) {
			hasCostModifier = true
			break
		}
	}
	if !hasCostModifier {
		return nil, nil
	}

	basePlayer := playerWithoutSequentialCostModifiers(ps)
	result := map[string]map[string]map[string]int{}
	options := map[string]map[string][]map[string]int{}
	for _, skill := range sources {
		if !skill.Card.IsSkill() || !skillNeedsTargetInstance(skill) ||
			e.validateSkillForPurpose(skill, skillPurposeAttack) != nil {
			continue
		}
		base := e.skillUseCostOptions(basePlayer, skill, skillPurposeAttack, nil, 0)
		for owner, targetPlayer := range e.State.Players {
			for col, column := range targetPlayer.Units {
				for row, unit := range column {
					if unit == nil {
						continue
					}
					target := SpellTarget{Type: "unit", Position: Position{Col: col, Row: row}, OwnerID: &owner}
					// A selected boost may give the primary spell pierce.
					if e.validateSpellTargetWithPierce(ps.PlayerID, skill, target, true) != nil {
						continue
					}
					data := map[string]any{"spell_target": target, "spell_target_unit": unit}
					costs := e.skillUseCostOptions(basePlayer, skill, skillPurposeAttack, data, 0)
					cost := costs.choose(e, basePlayer, skill, paymentPurposeUse, ActionMessage{})
					if slices.EqualFunc(base, costs, maps.Equal[map[string]int, map[string]int]) {
						continue
					}
					if result[skill.InstanceID] == nil {
						result[skill.InstanceID] = map[string]map[string]int{}
					}
					key := fmt.Sprintf("%d:%d:%d", owner, col, row)
					result[skill.InstanceID][key] = cost
					if len(costs) > 1 {
						if options[skill.InstanceID] == nil {
							options[skill.InstanceID] = map[string][]map[string]int{}
						}
						options[skill.InstanceID][key] = costs.alternatives()
					}
				}
			}
		}
	}
	return result, options
}

func (e *Engine) cardsToInfoWithEffectiveCosts(ps *PlayerState, cards []*CardInstance, learn bool) []map[string]any {
	result := make([]map[string]any, len(cards))
	for i, c := range cards {
		info := e.projectCardForPlayer(ps, c, !learn)
		if c != nil && c.Card != nil {
			if learn {
				costs, _ := e.prepareSkillLearnCost(ps, c)
				costs.project(info, "effective_learn_cost", costs.choose(e, ps, c, paymentPurposeLearn, ActionMessage{}))
			} else {
				costs := e.cardPlayCostOptions(ps, c)
				costs.project(info, "effective_elements_cost", costs.choose(e, ps, c, paymentPurposePlay, ActionMessage{}))
				base := e.cardPlayCostOptions(playerWithoutSequentialCostModifiers(ps), c)
				base.project(info, "action_base_play_cost", base[0])
			}
		}
		result[i] = info
	}
	return result
}

func (e *Engine) cardToInfoForPlayer(ps *PlayerState, card *CardInstance) map[string]any {
	return e.projectCardForPlayer(ps, card, false)
}

// A conditional aura can opt out of the board glow. This describes only
// the public state of the source, not a prediction about a future target.
// Implementations must not mutate the game or inspect hidden card faces.
type boardAuraIndicator interface {
	BoardAuraActive(*EffectContext) bool
}

func (e *Engine) projectCardForPlayer(ps *PlayerState, card *CardInstance, isOwner bool) map[string]any {
	info := e.cardToInfo(card)
	if ps == nil || card == nil || card.Card == nil {
		return info
	}
	if aura, ok := cardBehavior(card).(boardAuraIndicator); ok && !card.IsSetCounter && e.cardStillOnField(card) {
		ctx := &EffectContext{Engine: e, Source: card, Target: card, PlayerID: ps.PlayerID}
		if !aura.BoardAuraActive(ctx) {
			info["aura_inactive"] = true
		}
	}
	if isOwner && card.OwnerID == ps.PlayerID && e.State.Phase == PhaseMain && e.cardStillOnField(card) {
		for _, ability := range []struct {
			key     string
			trigger EffectTrigger
		}{{"per_turn", TriggerPerTurn}, {"ultimate", TriggerUltimate}} {
			if info["has_"+ability.key] != true {
				continue
			}
			if err := e.validateAbility(card, ability.trigger); err != nil {
				info[ability.key+"_blocked"] = err.Error()
			}
		}
		if _, ok := cardBehavior(card).(stagedAbility); ok {
			info["staged_ability"] = true
		}
	}
	if b, ok := cardBehavior(card).(PaymentConstraintBehavior); ok {
		purpose := paymentPurposePlay
		if card.Card.IsSkill() {
			purpose = paymentPurposeLearn
		}
		if mode := b.PaymentConstraint(card, purpose, nil).StrictCost; mode != "" {
			info["strict_cost"] = mode
		}
	}
	if b, ok := cardBehavior(card).(interface{ ReactionLabel() string }); ok && isOwner {
		info["reaction_label"] = b.ReactionLabel()
	}
	info["allows_stealth_target"] = e.spellAllowsStealthTarget(card)
	info["has_stealth"] = e.hasActiveStealth(card)
	// Keep raw stacks visible: an aura can suspend a status without removing
	// it. Presentation and action hints need to know which stacks apply now.
	var suppressed []string
	for _, status := range negativeStatuses {
		if card.Statuses[status] > 0 && !e.hasEffectiveStatus(card, status) {
			suppressed = append(suppressed, status)
		}
	}
	if len(suppressed) > 0 {
		info["suppressed_statuses"] = suppressed
	}
	if isEquipmentCard(card.Card) || isCounterTrapCard(card.Card.Number) {
		replacements := []string{}
		for _, old := range ps.Equipment {
			if old == nil {
				continue
			}
			if _, _, err := prepareEquipmentPlacement(ps, card, old.InstanceID); err == nil {
				replacements = append(replacements, old.InstanceID)
			}
		}
		_, _, err := prepareEquipmentPlacement(ps, card, "")
		info["can_place_without_replacement"] = err == nil
		info["equipment_replacement_ids"] = replacements
	}
	if validator, ok := behaviorForNumber(card.Card.Number).(ItemUseValidationBehavior); ok {
		if err := validator.ValidateItemUse(&EffectContext{Engine: e, Source: card, PlayerID: ps.PlayerID, OpponentID: e.opponentID(ps.PlayerID)}); err != nil {
			info["unavailable_reason"] = err.Error()
		}
	}
	if isSpellLikeCard(card.Card) {
		if isSpellScrollCard(card.Card) {
			// Hand scrolls can have a live use contribution (e.g. prior water spells).
			power := e.effectiveSkillPowerForPurpose(ps.PlayerID, card, skillPurposeCurrent)
			info["power"] = power
			e.addCurrentSpellAttack(info, card, power)
		}
		info["requires_extra_target"] = spellOffersExtraTarget(card)
		if b, ok := cardBehavior(card).(interface{ ExtraSplashLimit(*CardInstance) int }); ok {
			info["extra_splash_limit"] = b.ExtraSplashLimit(card)
		}
		info["extra_target_can_repeat"] = e.allowsSameSpellExtraTarget(ps, card)
		// Preserve the printed action when a temporary effect prevents casting.
		if isOwner && info["can_attack"] == true {
			info["supports_attack"] = true
		}
		if info["can_attack"] == true && e.validateSkillUsePermissionModifiers(card, skillPurposeAttack) != nil {
			info["can_attack"] = false
		}
		if e.validateSkillUsePermissionModifiers(card, skillPurposeDefend) != nil {
			info["can_defend"] = false
		}
		if e.validateSkillUsePermissionModifiers(card, skillPurposeDefenseBoost) != nil {
			info["can_defense_boost"] = false
		}
		if err := e.validateSpellSupport(ps.PlayerID, card); err != nil {
			info["unavailable_reason"] = err.Error()
			info["can_attack"], info["can_defend"] = false, false
			info["can_attack_boost"], info["can_defense_boost"], info["can_boost"] = false, false, false
		}
		info["extra_target_ignore_range"] = e.extraTargetIgnoresRange(ps.PlayerID, card)
		info["has_pierce"] = e.skillHasPierce(ps.PlayerID, card)
		info["spell_area"] = e.effectiveSpellArea(card)
		info["spell_area_choices"] = e.spellAreaChoices(card)
		e.projectSpellQuotes(info, ps, card, isOwner)
		base := playerWithoutSequentialCostModifiers(ps)
		for _, field := range []struct {
			name    string
			purpose skillPurpose
		}{
			{"action_base_attack_cost", skillPurposeAttack},
			{"action_base_attack_boost_cost", skillPurposeAttackBoost},
			{"action_base_defense_cost", skillPurposeDefend},
			{"action_base_defense_boost_cost", skillPurposeDefenseBoost},
			{"action_base_reaction_cost", skillPurposeReaction},
		} {
			costs := e.skillUseCostOptions(base, card, field.purpose, nil, 0)
			costs.project(info, field.name, costs[0])
		}
	}
	if _, ok := cardBehavior(card).(SpellCopyBehavior); ok {
		info["copies_spell"] = true
		info["needs_target"] = false
		for _, use := range []struct {
			key     string
			purpose skillPurpose
		}{{"can_attack", skillPurposeAttack}, {"can_defend", skillPurposeDefend}, {"can_attack_boost", skillPurposeAttackBoost}, {"can_defense_boost", skillPurposeDefenseBoost}} {
			info[use.key] = len(e.spellCopies(card, use.purpose)) > 0
		}
		info["can_boost"] = info["can_attack_boost"]
		info["can_be_boosted"] = true
	}
	if len(card.BoundSkills) > 0 {
		boundSkills := make([]map[string]any, len(card.BoundSkills))
		for i, bound := range card.BoundSkills {
			boundSkills[i] = e.projectCardForPlayer(ps, bound, isOwner)
			if b, ok := cardBehavior(bound).(interface {
				projectBoundPreparation(*Engine, *CardInstance, *CardInstance, map[string]any)
			}); ok {
				b.projectBoundPreparation(e, card, bound, boundSkills[i])
			}
		}
		info["bound_skills"] = boundSkills
	}
	if len(card.UnderCards) > 0 {
		underCards := make([]map[string]any, len(card.UnderCards))
		for i, under := range card.UnderCards {
			underCards[i] = e.cardToInfoForPlayer(ps, under)
		}
		info["under_cards"] = underCards
	}
	return info
}

func (e *Engine) effectiveSkillPowerForPurpose(playerID int, skill *CardInstance, purpose skillPurpose) int {
	if skill == nil || skill.Card == nil {
		return 0
	}
	return e.effectiveSkillPowerForPurposeWithData(playerID, skill, nil, purpose, map[string]any{"stat": "power"})
}

func (e *Engine) refreshPendingSpellPowerForModifiedSkill(playerID int, skill *CardInstance) {
	if e == nil || e.State.PendingSpell == nil || skill == nil {
		return
	}
	spell := e.State.PendingSpell
	if spell.AttackerID != playerID {
		return
	}
	if spell.Skill != skill && spell.Skill.masterySource != skill {
		foundBoost := false
		for _, boost := range spell.BoostSkills {
			if boost == skill || boost.masterySource == skill {
				foundBoost = true
				break
			}
		}
		if !foundBoost {
			return
		}
	}
	powerTargets := append([]SpellTarget{spell.Target}, spell.ExtraTargets...)
	spell.TotalPower, spell.PowerSources = e.attackSpellPower(playerID, spell.Skill, spell.BoostSkills, spell.attackPowerBonuses, powerTargets...)
	spell.keepDissolvedPowerZero()
}
