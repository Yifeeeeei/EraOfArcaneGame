package game

import (
	"fmt"
	"strconv"
	"strings"

	"eraofarcane/model"
)

type skillPurpose string

const (
	skillPurposeCurrent      skillPurpose = "current"
	skillPurposeAttack       skillPurpose = "attack"
	skillPurposeDefend       skillPurpose = "defend"
	skillPurposeBoost        skillPurpose = "boost"
	skillPurposeAttackBoost  skillPurpose = "attack_boost"
	skillPurposeDefenseBoost skillPurpose = "defense_boost"
	skillPurposeReaction     skillPurpose = "reaction"
)

func isBoostPurpose(purpose skillPurpose) bool {
	return purpose == skillPurposeBoost || purpose == skillPurposeAttackBoost || purpose == skillPurposeDefenseBoost
}

func parsePositiveInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func skillUseCost(card *model.Card) map[string]int {
	if card == nil {
		return map[string]int{}
	}
	return card.ElementsExpense
}

func copyElementCost(cost map[string]int) map[string]int {
	copied := make(map[string]int)
	for elem, amount := range cost {
		if amount > 0 {
			copied[elem] = amount
		}
	}
	return copied
}

func restrictedEquipmentSubtype(card *model.Card) string {
	if card == nil || card.Type != model.CardTypeItem || !strings.Contains(card.Tag, "装备") {
		return ""
	}
	switch {
	case strings.Contains(card.Tag, "武器"):
		return "武器"
	case strings.Contains(card.Tag, "防具"):
		return "防具"
	case strings.Contains(card.Tag, "饰物"):
		return "饰物"
	case strings.Contains(card.Tag, "神器"):
		return "神器"
	default:
		return ""
	}
}

func isEquipmentCard(card *model.Card) bool {
	return card != nil && card.Type == model.CardTypeItem && strings.Contains(card.Tag, "装备")
}

func (e *Engine) effectiveSkillUseCost(ps *PlayerState, skill *CardInstance) map[string]int {
	return e.effectiveSkillUseCostForPurpose(ps, skill, skillPurposeAttack)
}

func (e *Engine) effectiveAttackCost(ps *PlayerState, attacker *CardInstance) map[string]int {
	if e == nil || ps == nil || attacker == nil || attacker.Card == nil {
		return map[string]int{}
	}
	behavior := globalRegistry.GetBehavior(attacker.Card.Number)
	costBehavior, ok := behavior.(AttackCostBehavior)
	if !ok || !costBehavior.HasActiveAttackCost(attacker) {
		return map[string]int{}
	}
	ctx := &EffectContext{
		Engine:     e,
		Source:     attacker,
		PlayerID:   ps.PlayerID,
		OpponentID: e.opponentID(ps.PlayerID),
	}
	return copyElementCost(costBehavior.AttackCost(ctx))
}

func (e *Engine) effectiveSkillUseCostForPurpose(ps *PlayerState, skill *CardInstance, purpose skillPurpose) map[string]int {
	return e.effectiveSkillUseCostForPurposeWithData(ps, skill, purpose, nil)
}

func (e *Engine) effectiveSkillUseCostForPurposeWithData(ps *PlayerState, skill *CardInstance, purpose skillPurpose, extra map[string]any) map[string]int {
	return e.skillUseCostOptions(ps, skill, purpose, extra, 0).choose(e, ps, skill, paymentPurposeUse, ActionMessage{})
}

func (e *Engine) skillUseCostOptions(ps *PlayerState, skill *CardInstance, purpose skillPurpose, extra map[string]any, discount int) costOptions {
	skill = physicalSpellSource(skill)
	if skill == nil || skill.Card == nil {
		return costOptions{{}}
	}
	cost := copyElementCost(skillUseCost(skill.Card))
	if cardImmuneToOtherEffects(skill) {
		return discountedCosts(cost, discount, skill.Card.Category)
	}
	data := map[string]any{"purpose": string(purpose)}
	for key, value := range extra {
		data[key] = value
	}
	ctx := &EffectContext{
		Engine:     e,
		Source:     skill,
		PlayerID:   ps.PlayerID,
		OpponentID: e.opponentID(ps.PlayerID),
		ExtraData:  data,
	}
	for _, fieldCard := range e.ruleSources(ps) {
		if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
			continue
		}
		behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
		if modifier, ok := behavior.(SkillUseCostModifier); ok && modifier.HasActiveSkillUseCostModifier(fieldCard) {
			ctx.Target = fieldCard
			modifier.ModifySkillUseCost(ctx, cost)
		}
	}
	genericStatus := ""
	if b, ok := cardBehavior(skill).(interface{ genericUseDiscountStatus() string }); ok {
		genericStatus = b.genericUseDiscountStatus()
		discount += skill.Statuses[genericStatus]
	}
	for _, elem := range model.AllElements {
		key := "使用费用" + elem + "-"
		for status, amount := range skill.Statuses {
			if amount <= 0 || status == genericStatus || !strings.HasPrefix(status, key) {
				continue
			}
			reduceCost(cost, elem, parsePositiveInt(status[len(key):])*amount)
		}
		extraKey := skillUseExtraCostStatusPrefix + elem
		for status, amount := range skill.Statuses {
			if amount <= 0 || !strings.HasPrefix(status, extraKey) {
				continue
			}
			extra := parsePositiveInt(status[len(extraKey):])
			if extra <= 0 {
				extra = 1
			}
			cost[elem] += extra * amount
		}
		if reduction := e.temporaryNextSkillUseCostMinus(ps, skill, elem); reduction > 0 {
			reduceCost(cost, elem, reduction)
		}
	}
	if skillUseCostWaived(ps, skill, purpose) {
		for elem := range cost {
			delete(cost, elem)
		}
	}
	discount += ctx.genericDiscount + e.temporaryNextSkillUseCostMinus(ps, skill, "")
	return discountedCosts(cost, discount, skill.Card.Category)
}

func (e *Engine) effectiveCardPlayCost(ps *PlayerState, card *CardInstance) map[string]int {
	return e.cardPlayCostOptions(ps, card).choose(e, ps, card, paymentPurposePlay, ActionMessage{})
}

func (e *Engine) cardPlayCostOptions(ps *PlayerState, card *CardInstance) costOptions {
	card = physicalSpellSource(card)
	if card == nil || card.Card == nil {
		return costOptions{{}}
	}
	cost := copyElementCost(card.Card.ElementsCost)
	if cardImmuneToOtherEffects(card) {
		return costOptions{cost}
	}
	if neutral := card.Statuses[StatusEntryCostNeutralAmount]; neutral > 0 {
		cost = map[string]int{model.ElementArcane: neutral}
	}
	ctx := &EffectContext{
		Engine:     e,
		Target:     card,
		PlayerID:   ps.PlayerID,
		OpponentID: e.opponentID(ps.PlayerID),
	}
	for _, player := range e.State.Players {
		if player == nil {
			continue
		}
		for _, fieldCard := range e.getAllFieldCards(player) {
			if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
				continue
			}
			behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
			if modifier, ok := behavior.(GlobalCardPlayCostModifier); ok && modifier.HasActiveGlobalCardPlayCostModifier(fieldCard) {
				ctx.Source = fieldCard
				modifier.ModifyGlobalCardPlayCost(ctx, card, cost)
			}
		}
	}
	for _, fieldCard := range e.ruleSources(ps) {
		if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
			continue
		}
		behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
		if modifier, ok := behavior.(CardPlayCostModifier); ok && modifier.HasActiveCardPlayCostModifier(fieldCard) {
			ctx.Source = fieldCard
			modifier.ModifyCardPlayCost(ctx, card, cost)
		}
	}
	for _, elem := range model.AllElements {
		key := "入场费用" + elem + "-"
		for status, amount := range card.Statuses {
			if amount <= 0 || !strings.HasPrefix(status, key) {
				continue
			}
			reduceCost(cost, elem, parsePositiveInt(status[len(key):])*amount)
		}
		if reduction := e.temporaryNextCardPlayCostMinus(ps, card, elem); reduction > 0 {
			reduceCost(cost, elem, reduction)
		}
	}
	if modifier, ok := globalRegistry.GetBehavior(card.Card.Number).(SelfCardPlayCostModifier); ok && modifier.HasActiveSelfCardPlayCostModifier(card) {
		ctx.Source = card
		modifier.ModifySelfCardPlayCost(ctx, cost)
	}
	if card.Statuses[entryCostZeroStatus] > 0 {
		for elem := range cost {
			cost[elem] = 0
		}
	}
	discount := e.temporaryNextCardPlayCostMinus(ps, card, "") + card.Statuses[statusGenericEntryDiscount]
	return discountedCosts(cost, discount, card.Card.Category)
}

func (e *Engine) effectiveSkillLearnCost(ps *PlayerState, skill *CardInstance) map[string]int {
	costs, _ := e.prepareSkillLearnCost(ps, skill)
	return costs.choose(e, ps, skill, paymentPurposeLearn, ActionMessage{})
}

func (e *Engine) prepareSkillLearnCost(ps *PlayerState, skill *CardInstance) (costOptions, []string) {
	costs := e.cardPlayCostOptions(ps, skill)
	if skill == nil || skill.Card == nil {
		return costs, nil
	}
	var consumed []string
	discount := 0
	preferred := skill.Card.Category
	if modifier := e.nextEarthSkillLearnCostMinus(ps, skill); modifier != nil {
		discount = modifier.Amount
		if discount <= 0 {
			discount = 2
		}
		consumed = append(consumed, modifier.ID)
	}
	if !cardImmuneToOtherEffects(skill) {
		for _, modifier := range ps.TempModifiers {
			if modifier.Type != TempModTaggedSkillLearnCostMinus || modifier.RemainingUses <= 0 ||
				totalElementCost(costs[0])-discount < modifier.MinimumLearnCost || modifier.Amount <= 0 {
				continue
			}
			for _, tag := range modifier.SkillTags {
				if hasCardTag(skill.Card, tag) {
					discount += modifier.Amount
					preferred = modifier.Element
					consumed = append(consumed, modifier.ID)
					break
				}
			}
		}
	}
	return costs.reduce(discount, preferred), consumed
}

func (e *Engine) validateSkillLearnPermissionModifiers(playerID int, skill *CardInstance) error {
	if skill == nil || skill.Card == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return nil
	}
	ps := e.State.Players[playerID]
	if e.actionRestricted(RuleLearnSkill, skill) {
		return fmt.Errorf("a field rule prevents learning skills")
	}
	if e.playerCannotLearnElementSkill(ps, skill.Card.Category) {
		return fmt.Errorf("cannot learn %s skills", skill.Card.Category)
	}
	ctx := &EffectContext{
		Engine:     e,
		Target:     skill,
		PlayerID:   playerID,
		OpponentID: e.opponentID(playerID),
	}
	if skillBehavior, ok := behaviorForNumber(skill.Card.Number).(SkillLearnPermissionModifier); ok && skillBehavior.HasActiveSkillLearnPermission(skill) {
		ctx.Source = skill
		if err := skillBehavior.ValidateSkillLearn(ctx, skill); err != nil {
			return err
		}
	}
	for _, fieldCard := range e.ruleSources(ps) {
		if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
			continue
		}
		if fieldCard == skill {
			continue
		}
		behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
		modifier, ok := behavior.(SkillLearnPermissionModifier)
		if !ok || !modifier.HasActiveSkillLearnPermission(fieldCard) {
			continue
		}
		ctx.Source = fieldCard
		if err := modifier.ValidateSkillLearn(ctx, skill); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) playerCannotLearnElementSkill(ps *PlayerState, element string) bool {
	if ps == nil || element == "" {
		return false
	}
	for _, modifier := range ps.TempModifiers {
		if modifier.Type == TempModCannotLearnElementSkill && modifier.Element == element {
			return true
		}
	}
	return false
}

func (e *Engine) notifyCardPlayCostPaid(ps *PlayerState, card *CardInstance) {
	if ps == nil || card == nil || card.Card == nil {
		return
	}
	ctx := &EffectContext{
		Engine:     e,
		Target:     card,
		PlayerID:   ps.PlayerID,
		OpponentID: e.opponentID(ps.PlayerID),
	}
	for _, fieldCard := range e.ruleSources(ps) {
		if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
			continue
		}
		behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
		paid, ok := behavior.(CardPlayCostPaidBehavior)
		if !ok || !paid.HasActiveCardPlayCostPaid(fieldCard) {
			continue
		}
		ctx.Source = fieldCard
		paid.OnCardPlayCostPaid(ctx, card)
	}
	e.consumeNextCardPlayCostModifiers(ps, card)
	e.notifyItemCommitted(ps, card)
}

func mergeElementCosts(costs ...map[string]int) map[string]int {
	merged := make(map[string]int)
	for _, cost := range costs {
		for elem, amount := range cost {
			merged[elem] += amount
		}
	}
	return merged
}

type actionCostPlan struct {
	player PlayerState
}

func isSequentialCostModifier(modifier TemporaryModifier) bool {
	switch modifier.Type {
	case TempModNextSkillCostZero,
		TempModNextSkillUseCostMinus,
		TempModNextItemOrSkillCostMinus,
		TempModNextFireCardPlayCostMinus:
		return true
	default:
		return false
	}
}

func playerWithoutSequentialCostModifiers(ps *PlayerState) *PlayerState {
	if ps == nil {
		return nil
	}
	base := *ps
	base.TempModifiers = make([]TemporaryModifier, 0, len(ps.TempModifiers))
	for _, modifier := range ps.TempModifiers {
		if !isSequentialCostModifier(modifier) {
			base.TempModifiers = append(base.TempModifiers, modifier)
		}
	}
	return &base
}

func (e *Engine) actionBaseSkillUseCost(ps *PlayerState, skill *CardInstance, purpose skillPurpose) map[string]int {
	return e.effectiveSkillUseCostForPurpose(playerWithoutSequentialCostModifiers(ps), skill, purpose)
}

func (e *Engine) actionBaseCardPlayCost(ps *PlayerState, card *CardInstance) map[string]int {
	return e.effectiveCardPlayCost(playerWithoutSequentialCostModifiers(ps), card)
}

func newActionCostPlan(ps *PlayerState) *actionCostPlan {
	plan := &actionCostPlan{}
	if ps == nil {
		return plan
	}
	plan.player = *ps
	plan.player.TempModifiers = append([]TemporaryModifier(nil), ps.TempModifiers...)
	return plan
}

func (p *actionCostPlan) skillUseCostOptions(e *Engine, skill *CardInstance, purpose skillPurpose, extra map[string]any, discount int) costOptions {
	cost := e.skillUseCostOptions(&p.player, skill, purpose, extra, discount)
	p.player.TempModifiers = consumeSkillUseCostModifiers(p.player.TempModifiers, skill, purpose)
	return cost
}

func (p *actionCostPlan) cardPlayCost(e *Engine, card *CardInstance) map[string]int {
	cost := e.effectiveCardPlayCost(&p.player, card)
	p.player.TempModifiers = consumeCardPlayCostModifiers(p.player.TempModifiers, card)
	return cost
}

func stringsFromAnySlice(values []any) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if str, ok := value.(string); ok && str != "" {
			result = append(result, str)
		}
	}
	return result
}

func (e *Engine) collectSkillUses(ps *PlayerState, ids []string, purpose skillPurpose, reserved map[string]bool, copies map[string]*CardInstance, mainSpells ...*CardInstance) ([]*CardInstance, map[string]int, error) {
	skills := make([]*CardInstance, 0, len(ids))
	totalCost := make(map[string]int)
	costPlan := newActionCostPlan(ps)
	seen := make(map[string]bool)
	for id := range reserved {
		seen[id] = true
	}

	for _, id := range ids {
		if seen[id] {
			return nil, nil, fmt.Errorf("skill %s selected more than once", id)
		}
		seen[id] = true

		skill := spellForm(e.findSkill(ps, id), copies)
		if skill == nil {
			return nil, nil, fmt.Errorf("skill not found: %s", id)
		}
		if err := e.validateSkillForPurpose(skill, purpose, mainSpells...); err != nil {
			return nil, nil, fmt.Errorf("skill %s cannot be used for %s: %w", id, purpose, err)
		}

		skills = append(skills, skill)
		for elem, amount := range costPlan.skillUseCostOptions(e, skill, purpose, nil, 0)[0] {
			totalCost[elem] += amount
		}
	}

	return skills, totalCost, nil
}

func (e *Engine) validateSkillForPurpose(skill *CardInstance, purpose skillPurpose, mainSpells ...*CardInstance) error {
	if physical := physicalSpellSource(skill); physical != skill {
		if err := e.validateReadySkill(physical); err != nil {
			return err
		}
		if e.actionRestricted(RuleUseSkill, physical) {
			return fmt.Errorf("a field rule prevents skill use")
		}
	}
	if e.actionRestricted(RuleUseSkill, skill) {
		return fmt.Errorf("a field rule prevents skill use")
	}
	if skill.Statuses[StatusCannotUseSkillUntilTurn] >= e.turnOrdinal() {
		return fmt.Errorf("skill cannot be used this turn")
	}
	if skill.copySource != nil {
		// The copied card may be horizontal or cooling down; readiness belongs
		// to the physical card paying for this use.
	} else if purpose != skillPurposeReaction || skill.Card.IsSkill() {
		if err := e.validateReadySkill(skill); err != nil {
			return err
		}
	} else if e.hasEffectiveStatus(skill, StatusPetrify) {
		return fmt.Errorf("card is petrified")
	}

	switch purpose {
	case skillPurposeAttack:
		if !canUseSkillForPurpose(skill.Card, skillPurposeAttack) {
			return fmt.Errorf("skill cannot be used to attack")
		}
	case skillPurposeDefend:
		if !canUseSkillForPurpose(skill.Card, skillPurposeDefend) {
			return fmt.Errorf("skill cannot be used to defend")
		}
	case skillPurposeBoost, skillPurposeAttackBoost, skillPurposeDefenseBoost:
		if !canBoostMainSpells(skill.Card, purpose, mainSpells) {
			return fmt.Errorf("skill cannot be used to boost")
		}
	case skillPurposeReaction:
		behavior, ok := behaviorForNumber(skill.Card.Number).(SpellReactionBehavior)
		if !ok || !behavior.HasActiveSpellReaction(skill) {
			return fmt.Errorf("skill cannot react to spells")
		}
		ctx := &EffectContext{
			Engine:     e,
			Source:     skill,
			PlayerID:   skill.OwnerID,
			OpponentID: e.opponentID(skill.OwnerID),
		}
		if !behavior.CanReactToSpell(ctx, e.State.PendingSpell) {
			return fmt.Errorf("skill cannot react to this spell")
		}
	default:
		return fmt.Errorf("unknown skill purpose: %s", purpose)
	}

	if err := e.validateSkillUsePermissionModifiers(skill, purpose); err != nil {
		return err
	}

	return nil
}

func (e *Engine) validateSkillUsePermissionModifiers(skill *CardInstance, purpose skillPurpose) error {
	ps := e.State.Players[skill.OwnerID]
	if purpose == skillPurposeDefend || purpose == skillPurposeDefenseBoost {
		for _, modifier := range ps.TempModifiers {
			if modifier.Type == TempModCannotDefendWithSpells {
				return fmt.Errorf("?????????????")
			}
		}
	}
	ctx := &EffectContext{
		Engine:     e,
		Target:     skill,
		PlayerID:   skill.OwnerID,
		OpponentID: e.opponentID(skill.OwnerID),
	}
	if skillBehavior, ok := behaviorForNumber(skill.Card.Number).(SkillUsePermissionModifier); ok && skillBehavior.HasActiveSkillUsePermissionModifier(skill) {
		ctx.Source = skill
		if err := skillBehavior.ValidateSkillUse(ctx, skill, purpose); err != nil {
			return err
		}
	}
	for _, fieldCard := range e.ruleSources(ps) {
		if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
			continue
		}
		if fieldCard == skill {
			continue
		}
		behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
		modifier, ok := behavior.(SkillUsePermissionModifier)
		if !ok || !modifier.HasActiveSkillUsePermissionModifier(fieldCard) {
			continue
		}
		ctx.Source = fieldCard
		if err := modifier.ValidateSkillUse(ctx, skill, purpose); err != nil {
			return err
		}
	}

	return nil
}

func (e *Engine) validateReadySkill(skill *CardInstance) error {
	if skill.IsHorizontal {
		return fmt.Errorf("skill is horizontal (already used)")
	}
	if skill.Statuses[StatusCooldown] > 0 {
		return fmt.Errorf("skill is on cooldown")
	}
	if e.hasEffectiveStatus(skill, StatusPetrify) {
		return fmt.Errorf("skill is petrified")
	}
	if skill.Statuses[StatusSeal] > 0 {
		return fmt.Errorf("skill is sealed")
	}
	return nil
}

func tapSkills(skills []*CardInstance) {
	for _, skill := range skills {
		physicalSpellSource(skill).IsHorizontal = true
		skill.IsHorizontal = true
	}
}

func (e *Engine) effectiveSpellPower(playerID int, skill *CardInstance, boostSkills []*CardInstance, targets ...SpellTarget) int {
	bonuses := e.allocateSpellPowerBonuses(playerID, []*CardInstance{skill}, boostSkills, skillPurposeAttack, skillPurposeAttackBoost, false)
	power, _ := e.attackSpellPower(playerID, skill, boostSkills, bonuses, targets...)
	return power
}

// Some spells replace damage entirely on a particular target. This applies
// after boosts too, unlike a spell with zero printed attack.
type spellDamageReplacement interface {
	PreventsSpellDamageToTarget(*EffectContext) bool
}

func replacesSpellDamage(ctx *EffectContext) bool {
	b, ok := cardBehavior(ctx.Source).(spellDamageReplacement)
	return ok && b.PreventsSpellDamageToTarget(ctx)
}

// spellHitAttack is the attack before target-side damage prevention or hit triggers.
func (e *Engine) spellHitAttack(attackerID, defenderID int, skill *CardInstance, target SpellTarget, boosts, units []*CardInstance) int {
	ctx := &EffectContext{Engine: e, Source: skill, PlayerID: attackerID, OpponentID: defenderID,
		Target: e.spellHitTargetUnit(defenderID, target, units), ExtraData: map[string]any{"target": target}}
	if replacesSpellDamage(ctx) {
		return 0
	}
	baseAttack := max(skill.Card.Attack+skill.spellBonuses().DamageBonus, 0)
	if override, ok := globalRegistry.SpellDamage(skill.Card.Number, ctx); ok {
		baseAttack = max(override, 0)
	}
	return e.effectiveSpellDamage(attackerID, skill, baseAttack, boosts, units)
}

func (e *Engine) effectiveSpellDamage(playerID int, skill *CardInstance, baseDamage int, boostSkills []*CardInstance, affectedUnitGroups ...[]*CardInstance) int {
	extra := map[string]any{"stat": "damage"}
	if e.State.PendingSpell != nil && e.State.PendingSpell.Skill == skill {
		extra["final_power"] = e.State.PendingSpell.TotalPower
		extra["spell_target"] = e.State.PendingSpell.Target
	} else {
		extra["final_power"] = e.effectiveSpellPower(playerID, skill, boostSkills)
	}
	if len(affectedUnitGroups) > 0 {
		extra["affected_units"] = affectedUnitGroups[0]
	}
	return e.spellAttackWithModifiers(playerID, skill, baseDamage, boostSkills, skillPurposeAttack, extra)
}

func (e *Engine) spellAttackWithModifiers(playerID int, skill *CardInstance, baseAttack int, boosts []*CardInstance, purpose skillPurpose, extra map[string]any) int {
	return max(e.spellAttackBeforeClamp(playerID, skill, baseAttack, boosts, purpose, extra), 0)
}

func (e *Engine) spellAttackBeforeClamp(playerID int, skill *CardInstance, baseAttack int, boosts []*CardInstance, purpose skillPurpose, extra map[string]any) int {
	return e.spellAttackWithoutTemporaryBonuses(playerID, skill, baseAttack, boosts, purpose, extra) + e.temporarySpellDamageBonus(playerID, skill)
}

func (e *Engine) spellAttackWithoutTemporaryBonuses(playerID int, skill *CardInstance, baseAttack int, boosts []*CardInstance, purpose skillPurpose, extra map[string]any) int {
	damage := baseAttack + e.genericSpellBonus(playerID, skill, "攻")
	damage += e.skillContributionStatsWithData(playerID, skill, skill, purpose, extra).DamageBonus
	for _, boostSkill := range boosts {
		damage += e.skillContributionStatsWithData(playerID, boostSkill, skill, skillPurposeAttackBoost, extra).BoostDamageBonus
	}
	damage += e.spellStatBonusesWithData(playerID, skill, purpose, extra).DamageBonus
	return damage
}

func (e *Engine) attackSpellPower(playerID int, skill *CardInstance, boosts []*CardInstance, bonuses spellPowerBonuses, targets ...SpellTarget) (int, []SpellPowerSource) {
	extra := map[string]any{"stat": "power"}
	if len(targets) > 0 {
		extra["spell_target"] = targets[0]
		extra["spell_targets"] = targets
		if unit := e.spellTargetUnitForCaster(playerID, targets[0]); unit != nil {
			extra["spell_target_unit"] = unit
		}
	}
	mainPower := e.effectiveSkillPowerForPurposeWithData(playerID, skill, skill, skillPurposeAttack, extra, bonuses)
	total := mainPower
	sources := []SpellPowerSource{spellPowerSourceForCard(skill, mainPower, true)}
	for _, boost := range boosts {
		power := e.effectiveSkillPowerForPurposeWithData(playerID, boost, skill, skillPurposeAttackBoost, extra, bonuses)
		total += power
		sources = append(sources, spellPowerSourceForCard(boost, power, false))
	}
	return total, sources
}

func spellPowerSourceForCard(card *CardInstance, power int, isMain bool) SpellPowerSource {
	source := SpellPowerSource{Power: power, IsMain: isMain}
	if card != nil {
		source.InstanceID = card.InstanceID
		if card.Card != nil {
			source.CardNumber = card.Card.Number
			source.CardName = card.Card.Name
		}
	}
	return source
}

func (e *Engine) skillContributionStats(playerID int, skill *CardInstance, target *CardInstance, purpose skillPurpose) SpellStats {
	return e.skillContributionStatsWithData(playerID, skill, target, purpose, nil)
}

func (e *Engine) skillContributionStatsWithData(playerID int, skill *CardInstance, target *CardInstance, purpose skillPurpose, extra map[string]any) SpellStats {
	stats := e.intrinsicSpellStats(playerID, skill)
	behavior := globalRegistry.GetBehavior(skill.Card.Number)
	if modifier, ok := behavior.(SkillContributionModifier); ok && modifier.HasActiveSkillContributionModifier(skill) {
		data := map[string]any{"purpose": string(purpose)}
		for key, value := range extra {
			data[key] = value
		}
		ctx := &EffectContext{
			Engine:     e,
			Source:     skill,
			Target:     target,
			PlayerID:   playerID,
			OpponentID: e.opponentID(playerID),
			ExtraData:  data,
		}
		modifier.ModifySkillContribution(ctx, &stats)
	}
	stats.PowerBonus = max(stats.PowerBonus, 0)
	return stats
}

func (e *Engine) intrinsicSpellStats(playerID int, skill *CardInstance) SpellStats {
	stats := SpellStats{PowerBonus: max(skill.Card.Power+skill.spellBonuses().PowerBonus, 0)}
	if modifier, ok := cardBehavior(skill).(IntrinsicSpellStatModifier); ok &&
		modifier.HasActiveIntrinsicSpellStatModifier(skill) && !e.hasEffectiveStatus(skill, StatusPetrify) {
		modifier.ModifyIntrinsicSpellStats(e.skillContext(playerID, skill), &stats)
	}
	return stats
}

// currentSpellPower reads a spell on the field before any use is declared.
func (e *Engine) currentSpellPower(skill *CardInstance, allocated ...spellPowerBonuses) int {
	power := max(e.intrinsicSpellStats(skill.OwnerID, skill).PowerBonus, 0)
	return e.applySpellPowerModifiers(skill.OwnerID, skill, power, skillPurposeCurrent, map[string]any{"stat": "power"}, allocated...)
}

func (e *Engine) effectiveSkillPowerForPurposeWithData(playerID int, skill *CardInstance, target *CardInstance, purpose skillPurpose, extra map[string]any, allocated ...spellPowerBonuses) int {
	if skill == nil || skill.Card == nil {
		return 0
	}
	power := e.skillContributionStatsWithData(playerID, skill, target, purpose, extra).PowerBonus
	return e.applySpellPowerModifiers(playerID, skill, power, purpose, extra, allocated...)
}

func (e *Engine) applySpellPowerModifiers(playerID int, skill *CardInstance, power int, purpose skillPurpose, extra map[string]any, allocated ...spellPowerBonuses) int {
	if !isCombatSpellCard(skill.Card) {
		return 0
	}
	power = e.spellPowerBeforeScaling(playerID, skill, power, purpose, extra, allocated...)
	for _, scale := range e.spellPowerScales(playerID, skill) {
		power = (power*scale.Numerator + scale.Denominator - 1) / scale.Denominator
	}
	if weak := skill.Statuses[StatusWeaken]; weak > 0 && e.hasEffectiveStatus(skill, StatusWeaken) {
		power -= weak
	}
	return max(power, 0)
}

func (e *Engine) spellPowerBeforeScaling(playerID int, skill *CardInstance, power int, purpose skillPurpose, extra map[string]any, allocated ...spellPowerBonuses) int {
	power += e.spellStatBonusesWithData(playerID, skill, purpose, extra).PowerBonus
	power += e.genericSpellBonus(playerID, skill, "威")
	power += e.temporarySpellPowerBonusForPurpose(playerID, skill, purpose, allocated...)
	return power
}

func (e *Engine) spellTargetUnit(defenderID int, target SpellTarget) *CardInstance {
	if target.Type != "unit" || !target.Position.Valid() {
		return nil
	}
	return e.State.Players[defenderID].Units[target.Position.Col][target.Position.Row]
}

func (e *Engine) spellTargetUnitForCaster(playerID int, target SpellTarget) *CardInstance {
	if target.Type != "unit" || !target.Position.Valid() {
		return nil
	}
	targetOwnerID := e.targetBoard(playerID, target)
	if targetOwnerID < 0 || targetOwnerID >= len(e.State.Players) {
		return nil
	}
	return e.State.Players[targetOwnerID].Units[target.Position.Col][target.Position.Row]
}

func (e *Engine) spellStatBonuses(playerID int, skill *CardInstance, purpose skillPurpose) SpellStats {
	return e.spellStatBonusesWithData(playerID, skill, purpose, nil)
}

func (e *Engine) spellStatBonusesWithData(playerID int, skill *CardInstance, purpose skillPurpose, extra map[string]any) SpellStats {
	stats := SpellStats{}
	if !canReceiveSpellModifier(skill) {
		return stats
	}
	ps := e.State.Players[playerID]
	data := map[string]any{"purpose": string(purpose)}
	for key, value := range extra {
		data[key] = value
	}
	if _, ok := data["cast_player"]; !ok {
		data["cast_player"] = playerID
	}
	ctx := &EffectContext{
		Engine:     e,
		Target:     skill,
		PlayerID:   playerID,
		OpponentID: e.opponentID(playerID),
		ExtraData:  data,
	}
	for _, fieldCard := range e.spellModifierSources(ps, skill) {
		if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
			continue
		}
		behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
		modifier, ok := behavior.(SpellStatModifier)
		if !ok || !modifier.HasActiveSpellStatModifier(fieldCard) {
			continue
		}
		ctx.Source = fieldCard
		modifier.ModifySpellStats(ctx, &stats)
	}
	for _, ally := range e.teamSeats(playerID) {
		if ally == playerID {
			continue
		}
		allyCtx := *ctx
		allyCtx.PlayerID = ally
		for _, source := range e.ruleSources(e.State.Players[ally]) {
			if b, ok := cardBehavior(source).(AllySpellStatModifier); ok && b.HasActiveSpellStatModifier(source) && !e.hasEffectiveStatus(source, StatusPetrify) {
				allyCtx.Source = source
				b.ModifyAllySpellStats(&allyCtx, &stats)
			}
		}
	}
	for _, enemy := range e.enemySeats(playerID) {
		enemyCtx := &EffectContext{Engine: e, Target: skill, PlayerID: enemy, OpponentID: playerID, ExtraData: data}
		for _, source := range e.ruleSources(e.State.Players[enemy]) {
			if modifier, ok := cardBehavior(source).(EnemySpellStatModifier); ok && modifier.HasActiveEnemySpellStatModifier(source) && !e.hasEffectiveStatus(source, StatusPetrify) {
				enemyCtx.Source = source
				modifier.ModifyEnemySpellStats(enemyCtx, &stats)
			}
		}
	}
	opponentID := e.opponentID(playerID)
	if target, ok := data["spell_target"].(SpellTarget); ok && e.isTeamGame() {
		if owner := e.targetBoard(playerID, target); e.isEnemy(playerID, owner) {
			opponentID = owner
		}
	}
	opponent := e.State.Players[opponentID]
	for _, owner := range []*PlayerState{ps, opponent} {
		for _, modifier := range owner.TempModifiers {
			if modifier.Type == TempModAllSpellDamageZeroUntilEnd && data["stat"] == "damage" {
				if modifier.TargetInstanceID != "" && (skill == nil || modifier.TargetInstanceID != skill.InstanceID) {
					continue
				}
				stats.DamageBonus -= 99
			}
		}
	}
	return stats
}

func skillIDSet(skills []*CardInstance) map[string]bool {
	ids := make(map[string]bool, len(skills))
	for _, skill := range skills {
		if skill != nil {
			ids[skill.InstanceID] = true
		}
	}
	return ids
}

func (e *Engine) validateSpellTarget(playerID int, skill *CardInstance, target SpellTarget) error {
	return e.validateSpellTargetWithPierce(playerID, skill, target, e.skillHasPierce(playerID, skill))
}

// Bind legacy shortcuts before quoting costs, validating the target or
// opening a defense window. An explicit owner always wins over inference.
func (e *Engine) normalizeDeclaredSpellTarget(playerID int, skill *CardInstance, target SpellTarget) (SpellTarget, error) {
	if target.Type != "hero" && (target.Type != "unit" || target.OwnerID != nil || e.isTeamGame() || !target.Position.Valid()) {
		return target, nil
	}
	friendly, ok := cardBehavior(skill).(FriendlySpellTargetBehavior)
	allowed := ok && friendly.HasActiveFriendlySpellTarget(skill) && friendly.AllowsFriendlySpellTarget()
	if target.Type == "hero" {
		if !allowed || (target.OwnerID != nil && *target.OwnerID != playerID) || e.spellAreaForTarget(skill, target) != SpellAreaSingle {
			return target, fmt.Errorf("hero shortcut requires a friendly single-target spell")
		}
		ps := e.State.Players[playerID]
		hero := ps.Hero
		if hero == nil || hero.Card == nil || !hero.Card.IsHero() || hero.OwnerID != playerID || hero.CurrentLife <= 0 ||
			hero.Position == nil || !hero.Position.Valid() || ps.Units[hero.Position.Col][hero.Position.Row] != hero {
			return target, fmt.Errorf("hero is not on the battlefield")
		}
		target.Type, target.Position, target.OwnerID = "unit", *hero.Position, &playerID
		return target, nil
	}
	if allowed && e.spellAreaForTarget(skill, target) == SpellAreaSingle {
		owner := e.opponentID(playerID)
		col, row := target.Position.Col, target.Position.Row
		if e.liveSeat(owner) && e.State.Players[owner].Units[col][row] == nil && e.State.Players[playerID].Units[col][row] != nil {
			owner = playerID
		}
		target.OwnerID = &owner
	}
	return target, nil
}

func (e *Engine) validateSpellTargetWithPierce(playerID int, skill *CardInstance, target SpellTarget, hasPierce bool) error {
	target, err := e.normalizeDeclaredSpellTarget(playerID, skill, target)
	if err != nil {
		return err
	}
	if err := e.validateSpellAreaSelection(skill, target); err != nil {
		return err
	}
	if !skillNeedsTargetInstance(skill) {
		if target.Type == "" || target.Type == "none" {
			return nil
		}
	}
	if target.Type != "unit" {
		return fmt.Errorf("unsupported spell target type: %s", target.Type)
	}
	if !target.Position.Valid() {
		return fmt.Errorf("invalid target position")
	}

	targetOwnerID := e.targetBoard(playerID, target)
	if !e.liveSeat(targetOwnerID) {
		return fmt.Errorf("invalid spell target owner")
	}
	area := e.spellAreaForTarget(skill, target)
	board := e.State.Players[targetOwnerID]
	unit := board.Units[target.Position.Col][target.Position.Row]
	friendly := e.sameTeam(playerID, targetOwnerID)
	if friendly && e.isTeamGame() && targetOwnerID != playerID {
		permission, ok := cardBehavior(skill).(FriendlySpellTargetBehavior)
		if !ok || !permission.HasActiveFriendlySpellTarget(skill) || !permission.AllowsFriendlySpellTarget() {
			return fmt.Errorf("此法术不能选择友方目标")
		}
	}

	if area == SpellAreaSingle {
		if unit == nil {
			if !isCombatSpellCard(skill.Card) || e.destructibleTerrainAt(targetOwnerID, target.Position) == nil {
				return fmt.Errorf("no unit or destructible terrain at target position")
			}
		}
	} else if area == SpellAreaFrontRow {
		if friendly || target.Position.Row != board.GetFrontRow() {
			return fmt.Errorf("front-row spell target must be in the opposing front row")
		}
	} else if area == SpellAreaSquare && target.AreaOrigin == nil {
		if len(e.occupiedSquares(targetOwnerID, skill, target)) == 0 {
			return fmt.Errorf("no targets in any square containing that center")
		}
	} else if !e.spellAreaHasTargets(targetOwnerID, skill, target) {
		return fmt.Errorf("no unit or destructible terrain in spell area")
	}
	if err := e.validateCardSpecificSpellTarget(playerID, skill, target, unit); err != nil {
		return err
	}
	if friendly || area == SpellAreaFrontRow {
		return nil
	}
	// Unit selection checks stealth before any grant, even pierce and
	// unrestricted range. An area selects the cell, including a hidden one.
	if area == SpellAreaSingle && e.hasStealthFromOpponent(playerID, unit) {
		if e.spellAllowsStealthTarget(skill) {
			return nil
		}
		return fmt.Errorf("single-target spell cannot select a stealthed enemy")
	}
	if target.ignoreRange || e.spellTargetGrants(playerID, skill, target).IgnoreRange {
		return nil
	}
	hasPierce = hasPierce || sinMatchesTargetTag(skill, unit)
	if !e.isPositionInSpellRangeOn(playerID, targetOwnerID, target.Position.Col, target.Position.Row, hasPierce) {
		return fmt.Errorf("target is not in spell range")
	}
	return nil
}

func (e *Engine) validateCardSpecificSpellTarget(playerID int, skill *CardInstance, target SpellTarget, targetUnit *CardInstance) error {
	if skill == nil || skill.Card == nil {
		return nil
	}
	if skillTargetsOnlyCompanions(skill) && (targetUnit == nil || !targetUnit.Card.IsCompanion()) {
		return fmt.Errorf("%s只能选择伙伴", skill.Card.Name)
	}
	validator, ok := behaviorForNumber(skill.Card.Number).(SpellTargetValidationBehavior)
	if !ok || !validator.HasActiveSpellTargeting(skill) {
		return nil
	}
	return validator.ValidateSpellTarget(&EffectContext{
		Engine:     e,
		Source:     skill,
		Target:     targetUnit,
		PlayerID:   playerID,
		OpponentID: e.opponentID(playerID),
	}, target, targetUnit)
}

func (e *Engine) spellAllowsStealthTarget(skill *CardInstance) bool {
	if skill == nil || skill.Card == nil {
		return false
	}
	behavior, ok := behaviorForNumber(skill.Card.Number).(StealthSpellTargetBehavior)
	return ok && behavior.HasActiveSpellTargeting(skill) && behavior.AllowsStealthSpellTarget()
}

func (e *Engine) validateSpellExtraTarget(playerID int, target SpellTarget) error {
	if target.Type != "unit" {
		return fmt.Errorf("unsupported spell target type: %s", target.Type)
	}
	if !target.Position.Valid() {
		return fmt.Errorf("invalid target position")
	}
	owner := e.targetBoard(playerID, target)
	if !e.liveSeat(owner) || !e.isEnemy(playerID, owner) || e.State.Players[owner].Units[target.Position.Col][target.Position.Row] == nil {
		return fmt.Errorf("no enemy unit at extra target position")
	}
	return nil
}

func (e *Engine) validateSpellExtraTargetForSkill(playerID int, skill *CardInstance, mainTarget SpellTarget, extra SpellTarget, hasPierce bool) error {
	// Additional individually selected targets never inherit an area center's
	// ability to select hidden units or empty cells around a legal target.
	extra.Area = SpellAreaSingle
	extra.ignoreRange = e.extraTargetIgnoresRange(playerID, skill)
	if e.isTeamGame() {
		owner := e.targetBoard(playerID, mainTarget)
		if extra.OwnerID != nil && *extra.OwnerID != owner {
			return fmt.Errorf("追加目标必须位于同一棋盘")
		}
		extra.OwnerID = &owner
	}
	if err := e.validateSpellExtraTarget(playerID, extra); err != nil {
		return err
	}
	if extra.Type == mainTarget.Type && extra.Position == mainTarget.Position && !e.allowsSameSpellExtraTarget(e.State.Players[playerID], skill) {
		return fmt.Errorf("extra target cannot be the same as the main target")
	}
	return e.validateSpellTargetWithPierce(playerID, skill, extra, hasPierce)
}

func (e *Engine) allowsSameSpellExtraTarget(ps *PlayerState, skill *CardInstance) bool {
	if ps == nil || skill == nil || skill.Card == nil {
		return false
	}
	if repeatAdditionalTargets(skill) {
		return true
	}
	if e.spellTargetGrants(ps.PlayerID, skill, SpellTarget{}).AllowSameExtraTarget {
		return true
	}
	for _, modifier := range ps.TempModifiers {
		if modifier.Type != TempModNextSpellExtraTarget || modifier.RemainingUses == 0 {
			continue
		}
		if (modifier.TargetInstanceID == "" || modifier.TargetInstanceID == skill.InstanceID) && modifier.AllowSameTarget {
			return true
		}
	}
	return false
}

func (e *Engine) spellHasPierceWithBoosts(playerID int, skill *CardInstance, boostSkills []*CardInstance) bool {
	if e.skillHasPierce(playerID, skill) {
		return true
	}
	for _, boostSkill := range boostSkills {
		if e.skillContributionStats(playerID, boostSkill, skill, skillPurposeAttackBoost).Pierce {
			return true
		}
	}
	return false
}

func (e *Engine) skillHasPierce(playerID int, skill *CardInstance) bool {
	return (skill != nil && skill.Statuses[permanentPierceStatus] > 0) || cardHasPierce(skill) || e.spellTargetGrants(playerID, skill, SpellTarget{}).Pierce
}
