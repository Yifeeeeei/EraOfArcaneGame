package game

import (
	"encoding/json"
	"fmt"

	"eraofarcane/cards"
)

// DecisionObservation is a detached, player-permitted snapshot. Controllers
// receive neither engine pointers nor the other player's hidden zones.
type DecisionObservation struct {
	State                json.RawMessage             `json:"state"`
	Live                 map[string]any              `json:"-"` // replaces State in look-ahead engines
	Cards                map[string]DecisionCard     `json:"cards"`
	IncomingBurn         int                         `json:"incoming_burn,omitempty"`
	OffenseSuppressed    bool                        `json:"offense_suppressed"`
	ResumesMain          bool                        `json:"resumes_main"`
	NextSpellAreas       map[string][]DecisionTarget `json:"next_spell_areas,omitempty"`
	EnemyDefenseLoad     map[string]int              `json:"enemy_defense_load,omitempty"`
	EnemyDefenseStrict   int                         `json:"enemy_defense_strict,omitempty"`
	EnemyDefensePower    *int                        `json:"enemy_defense_power,omitempty"`
	RequiredDefensePower int                         `json:"required_defense_power,omitempty"`
}

type DecisionCard struct {
	CanLearn             bool             `json:"can_learn"`
	CanReplace           bool             `json:"can_replace"`
	CanSummon            bool             `json:"can_summon"`
	CanUseItem           bool             `json:"can_use_item"`
	TerrainPositions     []Position       `json:"terrain_positions,omitempty"`
	DrawnThisTurn        bool             `json:"drawn_this_turn"`
	DiscardAtEnd         bool             `json:"discard_at_end"`
	HasAura              bool             `json:"has_aura"`
	LearnReplacementIDs  []string         `json:"learn_replacement_ids"`
	DevourCandidates     []string         `json:"devour_candidates"`
	CanAttackBoost       bool             `json:"can_attack_boost"`
	AttackBoostPower     int              `json:"attack_boost_power"`
	AttackBoostCost      map[string]int   `json:"attack_boost_cost"`
	Incoming             *DecisionImpact  `json:"incoming,omitempty"`
	ConsumeGain          map[string]int   `json:"consume_gain,omitempty"`
	CanConsume           bool             `json:"can_consume"`
	CanOverexert         bool             `json:"can_overexert"`
	CanPerTurn           bool             `json:"can_per_turn"`
	CanUltimate          bool             `json:"can_ultimate"`
	CanCast              bool             `json:"can_cast"`
	CanCastAfterReset    bool             `json:"can_cast_after_reset"`
	CanCastWithMorePower bool             `json:"can_cast_with_more_power"`
	PowerWithBuff        int              `json:"power_with_buff,omitempty"`
	CanDefend            bool             `json:"can_defend"`
	CanDefenseBoost      bool             `json:"can_defense_boost"`
	CanReact             bool             `json:"can_react"`
	UseCost              map[string]int   `json:"use_cost,omitempty"`
	DefenseCost          map[string]int   `json:"defense_cost,omitempty"`
	DefenseBoostCost     map[string]int   `json:"defense_boost_cost,omitempty"`
	Targets              []DecisionTarget `json:"targets"`
	FriendlyTargets      []DecisionTarget `json:"friendly_targets,omitempty"`
	AttackTargets        []Position       `json:"attack_targets"`
	DirectAttackCost     map[string]int   `json:"direct_attack_cost,omitempty"`
}

type DecisionTarget struct {
	Area            SpellArea        `json:"area,omitempty"`
	AreaOrigin      *Position        `json:"area_origin,omitempty"`
	ExtraTarget     *Position        `json:"extra_target,omitempty"`
	Impacts         []DecisionImpact `json:"impacts"`
	StrongerImpacts []DecisionImpact `json:"stronger_impacts,omitempty"`
	Type            string           `json:"type"`
	Position        Position         `json:"position"`
	InstanceID      string           `json:"instance_id,omitempty"`
	Cost            map[string]int   `json:"cost"`
	Power           int              `json:"power"`
	Damage          int              `json:"damage"`
}

type DecisionImpact struct {
	InstanceID   string `json:"instance_id"`
	Damage       int    `json:"damage"`
	Burn         int    `json:"burn"`
	Stun         int    `json:"stun"`
	Freeze       int    `json:"freeze,omitempty"`
	Petrify      int    `json:"petrify,omitempty"`
	EffectDamage int    `json:"effect_damage,omitempty"`
	LoadLoss     int    `json:"load_loss,omitempty"`
	Destroyed    bool   `json:"destroyed,omitempty"`
}

// ObserveDecision performs only pure rules queries. JSON detaches legacy maps
// while the engine lock is held, before an asynchronous controller uses them.
func (e *Engine) ObserveDecision(player int) (DecisionObservation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.planning.begin()
	defer e.planning.end()
	if e.State == nil || !e.validSeat(player) || e.State.Players[player] == nil {
		return DecisionObservation{}, fmt.Errorf("game not started")
	}
	opponent := e.opponentID(player)
	// Seats 0 and 2 face each other, as do seats 1 and 3. When the
	// paired opponent is defeated, use the remaining enemy board.
	if e.isTeamGame() && e.liveSeat(player^2) {
		opponent = player ^ 2
	}
	state := e.stateForPlayerLocked(player)
	if e.isTeamGame() {
		state["opponent"] = e.playerStateToInfo(e.State.Players[opponent], false)
		delete(state, "players")
	}
	var view []byte
	var err error
	if !e.planning.fast {
		view, err = json.Marshal(state)
	}
	if err != nil {
		return DecisionObservation{}, err
	}
	result := DecisionObservation{State: view, Cards: map[string]DecisionCard{}}
	result.ResumesMain = e.State.Phase == PhaseMain ||
		e.State.Phase == PhaseWaitingAction && e.State.ResumePhase == PhaseMain
	pending := e.State.PendingAction
	considerBuff := pending != nil && pending.PlayerID == player && pending.Type == "permanent_skill_buff_mode"
	ps := e.State.Players[player]
	enemy := e.State.Players[opponent]
	var enemyPayers []*CardInstance
	for _, owner := range e.State.Players {
		for _, modifier := range owner.TempModifiers {
			if modifier.Type == TempModAllSpellDamageZeroUntilEnd {
				result.OffenseSuppressed = true
			}
		}
	}
	if spell := e.State.PendingSpell; spell != nil && e.State.Phase == PhaseDefenseWindow && e.decisionPlayer() == player {
		result.RequiredDefensePower = e.requiredDefensePowerForSpell(spell.Skill, spell.TotalPower)
		protected := e.State.Players[e.targetBoard(spell.AttackerID, spell.Target)].Hero
		if protected != nil && !e.rejectsNegativeStatusApplication(protected, StatusBurn) {
			result.IncomingBurn = max(0, e.decisionSpellHitStatuses(spell.Skill, protected)[StatusBurn])
		}
	}
	field := e.getAllFieldCards(ps)
	sources := append(append(append([]*CardInstance{}, field...), ps.Hand...), ps.SkillPool...)
	for _, host := range field {
		if host != nil {
			sources = append(sources, host.BoundSkills...)
		}
	}
	for _, card := range sources {
		if card == nil || card.Card == nil {
			continue
		}
		onField := e.findFieldCardByInstance(ps, card.InstanceID) == card || e.findSkill(ps, card.InstanceID) == card
		opt := DecisionCard{}
		opt.HasAura = e.decisionHasAura(card)
		opt.CanReplace = onField && card.Card.IsSkill() && cardCanBeReplaced(card)
		if hand, _ := ps.FindHandCard(card.InstanceID); hand != nil {
			opt.CanSummon = card.Card.IsCompanion() && !e.actionRestricted(RuleSummon, nil)
			if card.Card.IsItem() {
				// Plain use_item decisions supply no coordinates.
				if cards.IsTerrain(card.Card.Number) {
					opt.TerrainPositions = e.terrainPlacementPositions(ps)
				} else {
					opt.CanUseItem = !e.actionRestricted(RuleUseItem, nil) && e.validateConsumableItemUse(player, card) == nil
				}
			}
			opt.DrawnThisTurn = ps.DrawnTurn[card.InstanceID] == e.State.TurnNumber
			opt.DiscardAtEnd = ps.DiscardAtTurnEnd[card.InstanceID]
			requirement, cards := summonDevourRequirement(card), summonDevourCardRequirement(card)
			if len(requirement) > 0 || cards.Count > 0 {
				for _, candidate := range field {
					if _, valid := e.devourContribution(candidate, card, requirement, cards); valid {
						opt.DevourCandidates = append(opt.DevourCandidates, candidate.InstanceID)
					}
				}
			}
		}
		for _, skill := range ps.SkillPool {
			if skill != card {
				continue
			}
			opt.CanLearn = e.validateSkillLearnPermissionModifiers(player, card) == nil
			for i := 0; i < skillSlotCapacity(ps); i++ {
				if ps.Skills[i] != nil && cardCanBeReplaced(ps.Skills[i]) && skillAllowedInSlot(ps, card, i) {
					opt.LearnReplacementIDs = append(opt.LearnReplacementIDs, ps.Skills[i].InstanceID)
				}
			}
		}
		if onField {
			opt.CanReact = e.State.Phase == PhaseDefenseWindow && e.decisionPlayer() == player &&
				e.State.PendingSpell != nil && !spellSuppressesOpponentResponses(e.State.PendingSpell.Skill) &&
				e.validateSkillForPurpose(card, skillPurposeReaction) == nil
			opt.CanConsume = e.canConsumeCard(card)
			if opt.CanConsume {
				opt.ConsumeGain, _ = e.elementsGainedFromConsume(player, card, ActionMessage{})
			}
			opt.CanOverexert = e.canConsumeCard(card) && (card.Card.IsHero() || card.Card.IsCompanion() || isEquipmentCard(card.Card)) && totalElementCost(e.effectiveElementsGain(card)) > 0
			active := !e.hasEffectiveStatus(card, StatusPetrify)
			opt.CanPerTurn = active && cardHasActivePerTurn(card) && (cardHasRepeatableActiveAbility(card) || card.UsedThisTurn < perTurnLimit(card)) && e.validateAbility(card, TriggerPerTurn) == nil
			opt.CanUltimate = active && cardHasActiveUltimate(card) && !card.UltimateUsed && e.validateAbility(card, TriggerUltimate) == nil
			if effectiveCurrentAttack(card) > 0 && e.canConsumeCard(card) && !e.actionRestricted(RuleAttack, card) {
				opt.DirectAttackCost = e.effectiveAttackCost(ps, card)
				isEquip := isEquipmentCard(card.Card)
				if isEquip || card.Position != nil && (card.Position.Row == ps.GetFrontRow() || cardCanAttackFromNonFront(card)) {
					for row := 0; row < 3; row++ {
						for col := 0; col < 3; col++ {
							if e.State.Players[opponent].Units[col][row] != nil && e.isInDirectAttackRangeOn(player, opponent, card, isEquip, col, row) {
								opt.AttackTargets = append(opt.AttackTargets, Position{Col: col, Row: row})
							}
						}
					}
				}
			}
		}
		if isSpellLikeCard(card.Card) {
			opt.CanCast = onField && e.validateSkillForPurpose(card, skillPurposeAttack) == nil
			opt.CanDefend = (onField || isSpellScrollCard(card.Card)) && e.validateSkillForPurpose(card, skillPurposeDefend) == nil
			opt.UseCost = e.effectiveSkillUseCostForPurpose(ps, card, skillPurposeAttack)
			opt.DefenseCost = e.effectiveSkillUseCostForPurpose(ps, card, skillPurposeDefend)
			opt.CanAttackBoost = onField && e.validateSkillForPurpose(card, skillPurposeAttackBoost) == nil
			opt.CanDefenseBoost = onField && e.validateSkillForPurpose(card, skillPurposeDefenseBoost) == nil
			opt.DefenseBoostCost = e.effectiveSkillUseCostForPurpose(ps, card, skillPurposeDefenseBoost)
			opt.AttackBoostPower = e.effectiveSkillPowerForPurposeWithData(player, card, nil, skillPurposeAttackBoost, map[string]any{"stat": "power"})
			opt.AttackBoostCost = e.effectiveSkillUseCostForPurpose(ps, card, skillPurposeAttackBoost)
			if onField && isCombatSpellCard(card.Card) {
				query := *card
				if card.IsHorizontal && e.canResetCard(card) {
					query.IsHorizontal = false
					opt.CanCastAfterReset = e.validateSkillForPurpose(&query, skillPurposeAttack) == nil
				}
				if considerBuff {
					query.PowerBonus += 3
					opt.CanCastWithMorePower = e.validateSkillForPurpose(&query, skillPurposeAttack) == nil
					opt.PowerWithBuff = e.effectiveSpellPower(player, &query, nil)
				}
			}
			if isSpellScrollCard(card.Card) {
				opt.CanCast = e.validateSpellSupport(player, card) == nil
				opt.CanUseItem = opt.CanUseItem && opt.CanCast
				opt.CanDefend = e.validateHandSpellScrollForPurpose(card, skillPurposeDefend) == nil
				opt.CanAttackBoost = e.validateHandSpellScrollForPurpose(card, skillPurposeAttackBoost) == nil
				opt.CanDefenseBoost = e.validateHandSpellScrollForPurpose(card, skillPurposeDefenseBoost) == nil
				opt.UseCost = e.effectiveCardPlayCost(ps, card)
				opt.DefenseCost = opt.UseCost
				opt.AttackBoostCost = opt.UseCost
				opt.DefenseBoostCost = opt.UseCost
			}
			if !skillNeedsTargetInstance(card) {
				opt.Targets = append(opt.Targets, DecisionTarget{Type: "none", Cost: opt.UseCost})
			} else {
				opt.Targets = e.decisionSpellTargets(ps, card, opponent, opt.UseCost, considerBuff && onField && isCombatSpellCard(card.Card))
				if onField && e.isOwnTurn(player) && e.planningWantsFriendly(ps) {
					opt.FriendlyTargets = e.decisionSpellTargets(ps, card, player, opt.UseCost, false)
				}
			}
		}
		result.Cards[card.InstanceID] = opt
	}
	for _, unit := range e.getAllFieldCards(enemy) {
		if unit.IsSetCounter {
			continue
		}
		canOverexert := e.canConsumeCard(unit) && (unit.Card.IsHero() || unit.Card.IsCompanion() || isEquipmentCard(unit.Card))
		if canOverexert {
			enemyPayers = append(enemyPayers, unit)
		}
		result.Cards[unit.InstanceID] = DecisionCard{HasAura: e.decisionHasAura(unit), CanOverexert: canOverexert}
	}
	result.EnemyDefenseLoad = e.availableElementsWithOverexert(enemy, enemyPayers)
	result.EnemyDefenseStrict = e.availableStrictArcaneWithOverexert(enemy, enemyPayers)
	if e.isOwnTurn(player) {
		result.EnemyDefensePower = e.decisionDefenseWithOneShotBonuses(enemy, result.EnemyDefenseLoad, result.EnemyDefenseStrict)
	}
	if pending != nil && pending.PlayerID == player && pending.Type == "mind_sea_maze_next_area" {
		result.NextSpellAreas = e.decisionMindSeaAreas(ps, opponent)
	}
	counterWindow := pending != nil && (pending.Type == "counter_trigger" || pending.Type == "frost_heart_sacrifice")
	if spell := e.State.PendingSpell; spell != nil && (e.State.Phase == PhaseDefenseWindow || counterWindow) &&
		e.defenseSeat(spell) == player && e.decisionPlayer() == player {
		target := e.targetBoard(spell.AttackerID, spell.Target)
		affected := e.spellHitUnits(spell.AttackerID, target, spell.Skill, spell.Target, spell.ExtraTargets)
		for _, hit := range e.spellTerrainImpacts(spell.AttackerID, target, spell.Skill, spell.Target, spell.ExtraTargets) {
			id := hit.card.InstanceID
			opt := result.Cards[id]
			opt.Incoming = &DecisionImpact{InstanceID: id, Destroyed: true}
			result.Cards[id] = opt
		}
		for _, impact := range e.decisionIncomingImpacts(spell, target, affected) {
			opt := result.Cards[impact.InstanceID]
			copy := impact
			opt.Incoming = &copy
			result.Cards[impact.InstanceID] = opt
		}
	}
	if e.planning.fast { // the controller runs before the engine moves on
		result.Live = state
		return result, nil
	}
	// No rule-owned map or slice escapes the lock.
	encoded, err := json.Marshal(result)
	if err != nil {
		return DecisionObservation{}, err
	}
	var detached DecisionObservation
	err = json.Unmarshal(encoded, &detached)
	return detached, err
}

// DecisionPayment shares the engine's element matching with clients that plan
// ordinary actions. Strict arcane can satisfy only the wildcard requirement.
func DecisionPayment(available, cost map[string]int, strict int, lightWildcard, lightCostWildcard bool) (map[string]int, bool) {
	for n := min(strict, cost["无"]); n >= 0; n-- {
		remaining := cloneElements(cost)
		remaining["无"] -= n
		payment, ok := calculateElementPaymentWithOptions(available, remaining, lightWildcard, lightCostWildcard)
		if ok {
			payment["无"] += n
			return payment, true
		}
	}
	return nil, false
}
