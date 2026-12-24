package game

import (
	"strings"

	"eraofarcane/cards"
	"eraofarcane/model"
)

const StatusNextFrontRowRange = "\u4e0b\u4e00\u6b21\u8303\u56f4\u524d\u6392"

type SpellArea string

const (
	SpellAreaSingle      SpellArea = "single"
	SpellAreaSquare      SpellArea = "square"
	SpellAreaAll         SpellArea = "all"
	SpellAreaColumn      SpellArea = "column"
	SpellAreaFrontRow    SpellArea = "front_row"
	SpellAreaSplashCross SpellArea = "splash_cross"
)

type cardTraits struct {
	rush         bool
	pierce       bool
	temporary    bool
	taunt        bool
	stealth      int
	shield       int
	shielding    bool
	cooldown     int
	perTurnLimit int
	overload     int

	needsTarget *bool
	area        SpellArea
	defenseOnly bool
	sorcery     bool
	noBoost     bool
	noBoosted   bool
	noAttack    bool
	noDefend    bool

	statuses     map[string]int
	elementGains map[string]int
}

func truePtr() *bool {
	v := true
	return &v
}

func falsePtr() *bool {
	v := false
	return &v
}

func isSpellScrollCard(card *model.Card) bool {
	if card == nil || !card.IsItem() {
		return false
	}
	if strings.Contains(card.Tag, "法术卷轴") {
		return true
	}
	switch card.Number {
	case "2121003", "2121008", "2121009", "2121011",
		"2221008", "2221009",
		"2321003", "2321009",
		"2421008", "2421009",
		"2521008", "2521009", "2521013",
		"2621008", "2621009",
		"2121105", "2121109", "2121111", "2121112",
		"2221110",
		"2321106",
		"2521111", "2521112":
		return true
	default:
		return false
	}
}

func spellScrollUsesGenericCast(card *model.Card) bool {
	return isSpellScrollCard(card) && (card.Attack >= 0 || card.Power >= 0)
}

func isSpellLikeCard(card *model.Card) bool {
	return card != nil && (card.IsSkill() || isSpellScrollCard(card))
}

// Sorceries share casting machinery but are not targets of effects naming 法术.
func isCombatSpellCard(card *model.Card) bool {
	return isSpellLikeCard(card) && !isSorcerySkill(card)
}

// Use the same eligibility for selecting a spell, previewing its modifiers
// and spending them. A printed power of zero is still a valid spell stat.
func canReceiveSpellModifier(skill *CardInstance) bool {
	return skill != nil && isCombatSpellCard(skill.Card) && !cardImmuneToOtherEffects(skill)
}

func spellSuppressesOpponentResponses(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.Number == "2121111"
}

func providesStrictArcaneOnly(card *CardInstance) bool {
	return card != nil && card.Card != nil && (card.Card.Number == "2021106" || card.Card.Number == "4011102")
}

func canCardBeWeakened(card *model.Card) bool {
	return isSpellLikeCard(card) && card.Power >= 0
}

func canInstanceBeWeakened(card *CardInstance) bool {
	return card != nil && card.Card != nil && canCardBeWeakened(card.Card)
}

func traitsForCardNumber(number string) cardTraits {
	t := cardTraits{area: SpellAreaSingle}
	if card, ok := cards.GetPlayableCard(number); ok && card.IsSkill() && card.Power == -1 {
		t.sorcery = true
	}

	switch number {
	case "1021011", "3021001", "3021006", "3021008", "3021009", "3121007", "3121011", "3321012", "3321013", "3421015", "3521011", "3621009":
		t.rush = true
	case "3021105", "3021107", "3021108", "3221104", "3221108", "3321101", "3321105", "3321107":
		t.rush = true
	}
	switch number {
	case "1011001", "1011002", "1111001", "1111003", "1211003", "1321010", "1511003":
		t.taunt = true
	case "1011103", "1021110", "1111103", "1221103", "1221106", "1221108", "1221115", "1321112", "1421104", "1421112", "1521101", "1621110", "1621115":
		t.taunt = true
	}
	switch number {
	case "2121011", "2521008", "3021011", "3121006", "3121010", "3121015", "3201002", "3221011", "3321004", "3321009", "3321013", "3421009", "3421010", "3421012", "3521005", "3621004", "3621011":
		t.pierce = true
	case "2521111", "3121106", "3511102", "3521103":
		t.pierce = true
	}
	switch number {
	case "3021006", "3021008", "3021010", "3021012", "3121007", "3121008", "3221006", "3221007", "3221008", "3221010", "3221015", "3321007", "3321008", "3321012", "3321014", "3421009", "3421013", "3421014", "3521014", "3621010":
		t.cooldown = 1
	case "3021103", "3021108", "3111101", "3121110", "3221104", "3321105", "3421101", "3421107", "3521108":
		t.cooldown = 1
	case "3021004", "3421015", "3521011", "3621015":
		t.cooldown = 2
	case "3011101", "3021105", "3211102", "3221101", "3411101", "3611101":
		t.cooldown = 2
	}
	switch number {
	case "1211003", "2321001":
		t.perTurnLimit = 3
	}

	switch number {
	case "2121008", "2321003", "2421008", "3121005", "3121010", "3221001", "3321006", "3421007", "3421014", "3621011":
		t.area = SpellAreaSquare
	case "2521112", "3221107", "3321102", "3421108", "3521106", "3621111":
		t.area = SpellAreaSquare
	case "3221006", "3421013":
		t.area = SpellAreaAll
	case "2221110", "3011101", "3111101", "3411102":
		t.area = SpellAreaAll
	case "3321011", "3521012":
		t.area = SpellAreaColumn
	case "2121112", "2321112", "3121104":
		t.area = SpellAreaColumn
	case "2521009", "3001001", "3121004", "3521008", "3621003":
		t.area = SpellAreaFrontRow
	case "3511101", "3121107", "3221110", "3321103", "3421102", "3421106":
		t.area = SpellAreaFrontRow
	case "2221009", "2621009", "3201002", "3221005":
		t.area = SpellAreaSplashCross
	case "2121105", "3421107", "3511102", "3621109":
		t.area = SpellAreaSplashCross
	}

	switch number {
	case "2121009", "2521013", "3121012", "3121013", "3201001", "3221004", "3221014", "3321010", "3321015", "3421001", "3421005", "3521003", "3621013", "3621014":
		t.defenseOnly = true
	case "3021102", "3121102", "3121108", "3221103", "3321104", "3521107":
		t.defenseOnly = true
	}
	switch number {
	case "3001001", "3111102":
		t.noBoost = true
		t.noBoosted = true
	case "3421103", "3601101":
		t.noBoost = true
	}
	switch number {
	case "3021010", "3221008", "3321008", "3521109", "3621015":
		t.noAttack = true
	}
	switch number {
	case "3121105", "3601101":
		t.noDefend = true
	}

	switch number {
	case "3021001", "3021004", "3021006", "3021007", "3021010", "3021012", "3221007", "3221010", "3321007", "3321014", "3621012":
		t.needsTarget = falsePtr()
	case "3021103", "3021105", "3021107", "3021108", "3121110", "3211102", "3221101", "3321105", "3321107", "3321111", "3411101", "3421101", "3521108", "3521111", "3611101":
		t.needsTarget = falsePtr()
	case "2121003", "2121008", "2121011", "2221008", "2221009", "2321003", "2321009", "2421008", "2421009", "2521008", "2521009", "2621008", "2621009", "3021005", "3021008", "3021009", "3121003", "3121005", "3121006", "3121010", "3121011", "3221001", "3221005", "3221006", "3221011", "3221012", "3321003", "3321004", "3321006", "3321009", "3321011", "3321013", "3421002", "3421007", "3421009", "3421010", "3421012", "3421013", "3421014", "3521001", "3521004", "3521005", "3521008", "3521011", "3521012", "3621003", "3621004", "3621011":
		t.needsTarget = truePtr()
	case "2121105", "2121109", "2121111", "2121112", "2221110", "2321112", "2521112", "3011101", "3021102", "3111101", "3121101", "3121102", "3121104", "3121105", "3121106", "3121107", "3121108", "3211101", "3221102", "3221103", "3221104", "3221107", "3221108", "3221110", "3321101", "3321102", "3321103", "3321104", "3411102", "3421102", "3421106", "3421107", "3421108", "3501101", "3511102", "3521103", "3521106", "3521107", "3601101", "3621107", "3621109":
		t.needsTarget = truePtr()
	case "3421109":
		t.needsTarget = truePtr()
	}

	switch number {
	case "2321003", "3321003", "3321006", "3421007", "3521004", "3521008":
		t.statuses = map[string]int{StatusStun: 1}
	case "3211101", "3621109":
		t.statuses = map[string]int{StatusStun: 1}
	case "2221003", "2221009", "3221005", "3201002", "3221014":
		t.statuses = map[string]int{StatusFreeze: 1}
	case "3221108":
		t.statuses = map[string]int{StatusFreeze: 1}
	case "3221012":
		t.statuses = map[string]int{StatusFreeze: 2}
	case "3121003":
		t.statuses = map[string]int{StatusBurn: 2}
	case "2121003", "2121008":
		t.statuses = map[string]int{StatusBurn: 1}
	case "2121112":
		t.statuses = map[string]int{StatusBurn: 1}
	case "3121005", "3121010", "3121011", "3121013":
		t.statuses = map[string]int{StatusBurn: 1}
	case "3421002":
		t.statuses = map[string]int{StatusPetrify: 1}
	case "2421005", "3421009":
		t.statuses = map[string]int{StatusPetrify: 2}
	case "3421109":
		t.statuses = map[string]int{StatusPetrify: 3}
	case "2621001", "3621009", "3621014":
		t.statuses = map[string]int{StatusWeaken: 2}
	}

	return t
}

func hasPerTurnAbilityNumber(number string) bool {
	if isPrayerAbilityNumber(number) {
		return false
	}
	switch number {
	case "1121003", "1221014", "1221102", "1321001", "1321013", "1421010",
		"1421012", "2111001", "2121001", "2311002", "4111002":
		return true
	default:
		return false
	}
}

func isPrayerAbilityNumber(number string) bool {
	switch number {
	case "1211001", "1221005", "1221015", "1221106", "1221115", "1321101", "1321112",
		"1411101", "1421009", "1421105", "1421112", "1521001", "1521014", "1611101",
		"2111002", "2321104", "2421011", "3111102", "4011002":
		return true
	default:
		return false
	}
}

func hasUltimateAbilityNumber(number string) bool {
	switch number {
	case "1021012", "1121010", "1221011", "1321005", "1511001", "1521011",
		"1611002", "1621004", "1621012", "2011003", "2021006", "2121007", "2211001", "2321012",
		"2521007", "4311001", "4311003", "4511002", "4611002",
		"4211102", "4311102":
		return true
	default:
		return false
	}
}

func devourRequirementForNumber(number string) map[string]int {
	switch number {
	case "1111001":
		return Card1111001FireDragonBrilliant{}.DevourRequirement()
	case "1321010":
		return Card1321010StormChimera{}.DevourRequirement()
	case "1621003":
		return Card1621003FearDemon{}.DevourRequirement()
	case "1621010":
		return Card1621010DemonLord{}.DevourRequirement()
	default:
		return nil
	}
}

func behaviorForNumber(number string) CardBehavior {
	return globalRegistry.GetBehavior(number)
}

func cardBehavior(card *CardInstance) CardBehavior {
	if card == nil || card.Card == nil {
		return nil
	}
	return behaviorForNumber(card.Card.Number)
}

func cardHasActiveDeathrattle(card *CardInstance) bool {
	if h, ok := cardBehavior(card).(OnDeathBehavior); ok {
		if h.HasActiveDeathrattle(card) {
			return true
		}
	}
	return len(attachedDeathrattles(card)) > 0
}

func cardHasActivePerTurn(card *CardInstance) bool {
	if cardHasActivePrayer(card) {
		return false
	}
	if h, ok := cardBehavior(card).(PerTurnAbility); ok {
		return h.HasActivePerTurn(card)
	}
	return false
}

func cardHasActivePrayer(card *CardInstance) bool {
	if h, ok := cardBehavior(card).(PrayerAbility); ok {
		return h.IsPrayerAbility() && h.HasActivePrayer(card)
	}
	return false
}

func cardHasActiveUltimate(card *CardInstance) bool {
	if h, ok := cardBehavior(card).(UltimateAbility); ok {
		return h.HasActiveUltimate(card)
	}
	return false
}

func cardHasActiveSpellReaction(card *CardInstance) bool {
	if h, ok := cardBehavior(card).(SpellReactionBehavior); ok {
		return h.HasActiveSpellReaction(card)
	}
	return false
}

func cardHasRush(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if h, ok := behaviorForNumber(card.Card.Number).(RushBehavior); ok && h.HasActiveRush(card) {
		return h.HasRush()
	}
	return traitsForCardNumber(card.Card.Number).rush
}

func cardHasPierce(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if h, ok := behaviorForNumber(card.Card.Number).(PierceBehavior); ok && h.HasActivePierce(card) {
		return h.HasPierce()
	}
	return traitsForCardNumber(card.Card.Number).pierce
}

func cardIsTemporary(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if h, ok := behaviorForNumber(card.Card.Number).(TemporaryBehavior); ok && h.HasActiveTemporary(card) {
		return h.IsTemporary()
	}
	return traitsForCardNumber(card.Card.Number).temporary
}

func cardHasTaunt(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if h, ok := behaviorForNumber(card.Card.Number).(TauntBehavior); ok && h.HasActiveTaunt(card) {
		return h.HasTaunt()
	}
	return traitsForCardNumber(card.Card.Number).taunt
}

func cardHasActiveGlobalSpellRange(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if h, ok := behaviorForNumber(card.Card.Number).(GlobalSpellRangeBehavior); ok && h.HasActiveGlobalSpellRange(card) {
		return h.HasGlobalSpellRange()
	}
	return false
}

func cardCanAttackFromNonFront(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if h, ok := behaviorForNumber(card.Card.Number).(AttackPositionBehavior); ok && h.HasActiveAttackPosition(card) {
		return h.CanAttackFromNonFront()
	}
	return false
}

func cardStealthLayers(card *CardInstance) int {
	if card == nil || card.Card == nil {
		return 0
	}
	if h, ok := behaviorForNumber(card.Card.Number).(StealthBehavior); ok && h.HasActiveStealth(card) {
		return h.StealthLayers()
	}
	return traitsForCardNumber(card.Card.Number).stealth
}

func cardShieldLayers(card *CardInstance) int {
	if card == nil || card.Card == nil {
		return 0
	}
	if h, ok := behaviorForNumber(card.Card.Number).(ShieldBehavior); ok && h.HasActiveShield(card) {
		return h.ShieldLayers()
	}
	return traitsForCardNumber(card.Card.Number).shield
}

func cardHasShielding(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if h, ok := behaviorForNumber(card.Card.Number).(ShieldingBehavior); ok && h.HasActiveShielding(card) {
		return h.HasShielding()
	}
	return traitsForCardNumber(card.Card.Number).shielding
}

func skillCooldown(skill *CardInstance) int {
	if skill == nil || skill.Card == nil {
		return 0
	}
	if h, ok := behaviorForNumber(skill.Card.Number).(CooldownBehavior); ok && h.HasActiveCooldown(skill) {
		return h.Cooldown()
	}
	return traitsForCardNumber(skill.Card.Number).cooldown
}

func perTurnLimit(card *CardInstance) int {
	if card == nil || card.Card == nil {
		return 1
	}
	if h, ok := behaviorForNumber(card.Card.Number).(PerTurnLimitBehavior); ok && h.HasActivePerTurnLimit(card) {
		if n := h.PerTurnLimit(); n > 0 {
			return n
		}
	}
	if n := traitsForCardNumber(card.Card.Number).perTurnLimit; n > 0 {
		return n
	}
	return 1
}

func spellArea(skill *CardInstance) SpellArea {
	if skill == nil || skill.Card == nil {
		return SpellAreaSingle
	}
	if h, ok := behaviorForNumber(skill.Card.Number).(SpellAreaBehavior); ok && h.HasActiveSpellArea(skill) {
		if area := h.SpellArea(); area != "" {
			return area
		}
	}
	if skill.Statuses["下一次范围前排"] > 0 {
		return SpellAreaFrontRow
	}
	return traitsForCardNumber(skill.Card.Number).area
}

func cardRevealsOnDraw(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	reveal, ok := behaviorForNumber(card.Card.Number).(DrawRevealBehavior)
	return ok && reveal.HasActiveDrawReveal(card) && reveal.RevealsOnDraw()
}

func skillNeedsTargetInstance(skill *CardInstance) bool {
	if skill == nil || skill.Card == nil || !isSpellLikeCard(skill.Card) {
		return false
	}
	if h, ok := behaviorForNumber(skill.Card.Number).(SpellTargetingBehavior); ok && h.HasActiveSpellTargeting(skill) {
		return h.NeedsSpellTarget()
	}
	t := traitsForCardNumber(skill.Card.Number)
	if t.needsTarget != nil {
		return *t.needsTarget
	}
	return max(skill.Card.Attack, 0) > 0 || max(skill.Card.Power, 0) > 0
}

func skillNeedsTargetCard(card *model.Card) bool {
	if card == nil || !isSpellLikeCard(card) {
		return false
	}
	return skillNeedsTargetInstance(&CardInstance{Card: card})
}

func skillTargetsOnlyCompanions(skill *CardInstance) bool {
	behavior, ok := cardBehavior(skill).(CompanionOnlySpellTargetBehavior)
	return ok && behavior.HasCompanionOnlySpellTarget(skill)
}

func canUseSkillForPurpose(card *model.Card, purpose skillPurpose) bool {
	if card == nil || !isSpellLikeCard(card) {
		return false
	}
	instance := &CardInstance{Card: card}
	if h, ok := behaviorForNumber(card.Number).(SkillUsabilityBehavior); ok && h.HasActiveSkillUsability(instance) {
		return h.CanUseForSkillPurpose(purpose)
	}
	traits := traitsForCardNumber(card.Number)
	if h, ok := behaviorForNumber(card.Number).(DefenseOnlySkillBehavior); ok && h.HasActiveDefenseOnlySkill(instance) {
		traits.defenseOnly = h.IsDefenseOnlySkill()
	}
	return staticCanUseSkillForPurpose(card, traits, purpose)
}

type DefenseOnlyBoostElementBehavior interface {
	DefenseOnlyBoostElement() string
}

func defenseOnlyBoostElement(card *model.Card) string {
	if card != nil {
		if b, ok := behaviorForNumber(card.Number).(DefenseOnlyBoostElementBehavior); ok {
			return b.DefenseOnlyBoostElement()
		}
	}
	return ""
}

func canBoostMainSpells(boost *model.Card, purpose skillPurpose, mainSpells []*CardInstance) bool {
	for _, main := range mainSpells {
		if !canSkillBeBoosted(main) {
			return false
		}
		if element := defenseOnlyBoostElement(main.Card); element != "" {
			if boost.Category != element || !isDefenseOnlySkill(boost) {
				return false
			}
			purpose = skillPurposeDefenseBoost
		}
	}
	return canUseSkillForPurpose(boost, purpose)
}

func staticCanUseSkillForPurpose(card *model.Card, t cardTraits, purpose skillPurpose) bool {
	if t.sorcery {
		return purpose == skillPurposeAttack && !t.noAttack
	}
	switch purpose {
	case skillPurposeAttack:
		return !t.defenseOnly && !t.noAttack
	case skillPurposeDefend:
		return !t.noDefend && card.Power >= 0
	case skillPurposeBoost, skillPurposeAttackBoost:
		return !t.defenseOnly && !t.noBoost && card.Power >= 0
	case skillPurposeDefenseBoost:
		return !t.noBoost && card.Power >= 0
	default:
		return false
	}
}

func canSkillBeBoosted(skill *CardInstance) bool {
	if skill == nil || skill.Card == nil || !(skill.Card.IsSkill() || spellScrollUsesGenericCast(skill.Card)) {
		return false
	}
	return !isSorcerySkill(skill.Card) && !traitsForCardNumber(skill.Card.Number).noBoosted
}

func isDefenseOnlySkill(card *model.Card) bool {
	if card == nil || !isSpellLikeCard(card) {
		return false
	}
	instance := &CardInstance{Card: card}
	if h, ok := behaviorForNumber(card.Number).(DefenseOnlySkillBehavior); ok && h.HasActiveDefenseOnlySkill(instance) {
		return h.IsDefenseOnlySkill()
	}
	return traitsForCardNumber(card.Number).defenseOnly
}

func isSorcerySkill(card *model.Card) bool {
	if card == nil || !isSpellLikeCard(card) {
		return false
	}
	instance := &CardInstance{Card: card}
	if h, ok := behaviorForNumber(card.Number).(SorcerySkillBehavior); ok && h.HasActiveSorcerySkill(instance) {
		return h.IsSorcerySkill()
	}
	return traitsForCardNumber(card.Number).sorcery
}

func isConsumableCardInstance(card *CardInstance) bool {
	return card != nil && card.Card != nil && cards.IsConsumable(card.Card.Number)
}

func isEquipmentItem(card *CardInstance) bool {
	return card != nil && card.Card != nil && cards.IsEquipment(card.Card.Number)
}

func isRuneOrScroll(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	return cards.IsConsumable(card.Card.Number) && !cards.IsEquipment(card.Card.Number) &&
		(strings.Contains(card.Card.Tag, "卷轴") || strings.Contains(card.Card.Tag, "符文"))
}

func ruleInfoForCard(card *model.Card) map[string]any {
	if card == nil {
		return map[string]any{}
	}
	t := traitsForCardNumber(card.Number)
	info := map[string]any{
		"is_terrain":    cards.IsTerrain(card.Number),
		"is_consumable": cards.IsConsumable(card.Number),
		"is_equipment":  cards.IsEquipment(card.Number),
		"is_weapon":     cards.IsWeapon(card.Number),
		"has_per_turn":  hasPerTurnAbilityNumber(card.Number),
		"has_prayer":    isPrayerAbilityNumber(card.Number),
		"has_ultimate":  hasUltimateAbilityNumber(card.Number),
	}
	if requirement := devourRequirementForNumber(card.Number); len(requirement) > 0 {
		info["devour_requirement"] = requirement
	}
	if card.Number == "1621108" {
		info["devour_card_requirement"] = Card1621108DemonChild{}.DevourCardRequirement()
	}
	if isSpellLikeCard(card) {
		needsTarget := max(card.Attack, 0) > 0 || max(card.Power, 0) > 0
		if t.needsTarget != nil {
			needsTarget = *t.needsTarget
		}
		info["is_defense_only"] = t.defenseOnly
		info["is_sorcery"] = t.sorcery
		info["needs_target"] = needsTarget
		info["has_pierce"] = t.pierce
		info["can_attack"] = staticCanUseSkillForPurpose(card, t, skillPurposeAttack)
		info["can_defend"] = staticCanUseSkillForPurpose(card, t, skillPurposeDefend)
		info["can_attack_boost"] = staticCanUseSkillForPurpose(card, t, skillPurposeAttackBoost)
		info["can_defense_boost"] = staticCanUseSkillForPurpose(card, t, skillPurposeDefenseBoost)
		info["can_boost"] = info["can_attack_boost"]
		info["can_be_boosted"] = !t.sorcery && !t.noBoosted
		info["spell_area"] = t.area
		info["can_react"] = hasSpellReactionNumber(card.Number)
	}
	return info
}

func CardRuleInfo(card *model.Card) map[string]any {
	return ruleInfoForCard(card)
}

func isBeastPlantOrSpirit(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if hasAnyTag(card.Card.Tag, "野兽", "植物", "精灵") {
		return true
	}
	switch card.Card.Number {
	case "1021007", "1021008", "1121001", "1121004", "1121006", "1121009", "1121014",
		"1221001", "1221006", "1221007", "1221014", "1311001", "1321001", "1321002",
		"1321003", "1321008", "1321011", "1321015", "1401001", "1401002", "1411002",
		"1421003", "1421006", "1421007", "1421008", "1421009", "1421010", "1421011",
		"1421012", "1421013", "1501001", "1521002", "1521005", "1521006", "1521007",
		"1521008", "1621001":
		return true
	default:
		return false
	}
}

func hasAnyTag(tag string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(tag, needle) {
			return true
		}
	}
	return false
}

func isConstructOrDemon(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	switch card.Card.Number {
	case "1011002", "1021009", "1121002", "1121005", "1121007", "1121008", "1221004",
		"1221008", "1321004", "1321009", "1421004", "1421005", "1521004", "1611001",
		"1621002", "1621003", "1621005", "1621006", "1621007", "1621010", "1621011",
		"1621013", "1621014":
		return true
	default:
		return false
	}
}

func isShadowConstructOrDemon(card *CardInstance) bool {
	if card == nil || card.Card == nil || !card.Card.IsCompanion() {
		return false
	}
	if hasAnyTag(card.Card.Tag, "恶魔") {
		return true
	}
	return card.Card.Category == model.ElementShadow && hasAnyTag(card.Card.Tag, "造物")
}
