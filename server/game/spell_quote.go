package game

import "fmt"

// Quote each role separately. A card's idle state, its next declaration,
// and its already committed contribution are three distinct values.
func (e *Engine) projectSpellQuotes(info map[string]any, ps *PlayerState, card *CardInstance, owner bool) {
	if !isCombatSpellCard(card.Card) {
		return
	}
	attacking := owner && e.State.Phase == PhaseMain && e.mayPlay(ps.PlayerID)
	defending := owner && e.State.Phase == PhaseDefenseWindow && e.State.PendingSpell != nil &&
		e.defenseSeat(e.State.PendingSpell) == ps.PlayerID
	for _, side := range []struct {
		name        string
		main, boost skillPurpose
		active      bool
	}{
		{"attack", skillPurposeAttack, skillPurposeAttackBoost, attacking},
		{"defense", skillPurposeDefend, skillPurposeDefenseBoost, defending},
	} {
		main := e.spellDeclarationPreview(card, side.main)
		boost := e.spellDeclarationPreview(card, side.boost)
		key := "effective_" + side.name
		info[key+"_power"] = e.effectiveSkillPowerForPurposeWithData(ps.PlayerID, main, main, side.main, map[string]any{"stat": "power"})
		info[key+"_boost_power"] = e.effectiveSkillPowerForPurpose(ps.PlayerID, boost, side.boost)
		if !side.active {
			continue
		}
		plan := e.declarationPowerPlan(ps, main, boost, side.main, side.boost)
		if plan != nil {
			info[side.name+"_power_plan"] = plan
		}
		if info["can_"+side.name+"_boost"] == true {
			e.addBoostPowerOverrides(info, ps, boost, plan, side.main, side.boost, key+"_boost_power")
		}
		if attacking {
			e.projectAttackQuote(info, main, boost)
		}
		switch b := cardBehavior(card).(type) {
		case SpellSacrificeBehavior:
			info["pending_stats"] = "待分配献祭"
		case UsePaymentAttributionBehavior:
			if b.NeedsUsePaymentAttribution(card) {
				info["pending_stats"] = "待确定支付元素"
			}
		case interface{ PendingStatChoice() string }:
			info["pending_stats"] = b.PendingStatChoice()
		}
	}
}

// Standalone power quotes include every matching charge. When several sources
// can share a charge, the owner needs its index in temp_modifiers and the
// pre-rounding values to allocate it once, without sending an action.
type spellPowerPlan struct {
	Charges      []int          `json:"charges,omitempty"`
	Main         int            `json:"main"`
	Boost        int            `json:"boost"`
	ByMain       map[string]int `json:"by_main,omitempty"`
	ByTarget     map[string]int `json:"by_target,omitempty"`
	OutsideFront int            `json:"outside_front,omitempty"`
	ScrollDelta  []int          `json:"scroll_delta,omitempty"`
	Scales       [][2]int       `json:"scales,omitempty"`
}

func (e *Engine) declarationPowerPlan(ps *PlayerState, main, boost *CardInstance, mainUse, boostUse skillPurpose) *spellPowerPlan {
	var charges []int
	if !cardImmuneToOtherEffects(boost) {
		for i, m := range ps.TempModifiers {
			if m.RemainingUses > 0 && m.TargetInstanceID == "" && nextPowerBonusApplies(m, boost, boostUse) {
				charges = append(charges, i)
			}
		}
	}
	var targets map[string]int
	scabbard := false
	if mainUse == skillPurposeAttack && canUseSkillForPurpose(main.Card, mainUse) {
		scabbard = ps.PlayerID == 0 && e.relicAvailable("scabbard")
		targets = e.targetPowerOverrides(main)
	}
	aura := e.spellStatBonusesWithData(ps.PlayerID, main, mainUse, map[string]any{"stat": "power"})
	scrollDelta := e.scrollPowerDelta(ps, main, aura.PowerPerHandCard)
	if len(charges) == 0 && cardPreparationUI(main) == "" && !scabbard && len(targets) == 0 && aura.PowerOutsideFront == 0 && len(scrollDelta) == 0 {
		return nil
	}
	plan := &spellPowerPlan{Charges: charges, ByTarget: targets, OutsideFront: aura.PowerOutsideFront, ScrollDelta: scrollDelta}
	for _, scale := range e.spellPowerScales(ps.PlayerID, main) {
		plan.Scales = append(plan.Scales, [2]int{scale.Numerator, scale.Denominator})
	}
	plan.Main = e.quotedPowerBeforeScaling(main, main, mainUse, nil)
	plan.Boost = e.quotedPowerBeforeScaling(boost, nil, boostUse, nil)
	return plan
}

// Scrolls leave the hand before the declaration's power is calculated.
// Only the number selected matters, never their identity or hand order.
func (e *Engine) scrollPowerDelta(ps *PlayerState, card *CardInstance, perHandCard int) []int {
	b, ok := cardBehavior(card).(interface {
		IntrinsicSpellStatModifier
		PowerAfterScrolls(*EffectContext, *SpellStats, int)
	})
	changes := ok && b.HasActiveIntrinsicSpellStatModifier(card) && !e.hasEffectiveStatus(card, StatusPetrify)
	if !changes && perHandCard == 0 {
		return nil
	}
	var deltas []int
	current := e.intrinsicSpellStats(ps.PlayerID, card).PowerBonus
	for _, scroll := range ps.Hand {
		if scroll == nil || !isSpellScrollCard(scroll.Card) {
			continue
		}
		n := len(deltas) + 1
		delta := -n * perHandCard
		if changes {
			stats := SpellStats{PowerBonus: max(card.Card.Power+card.PowerBonus, 0)}
			b.PowerAfterScrolls(e.skillContext(ps.PlayerID, card), &stats, n)
			delta += stats.PowerBonus - current
		}
		deltas = append(deltas, delta)
	}
	return deltas
}

func (e *Engine) quotedPowerBeforeScaling(card, main *CardInstance, role skillPurpose, target *CardInstance) int {
	extra := map[string]any{"stat": "power"}
	if target != nil {
		extra["spell_target_unit"] = target
	}
	base := e.skillContributionStatsWithData(card.OwnerID, card, main, role, extra).PowerBonus
	return e.spellPowerBeforeScaling(card.OwnerID, card, base, role, extra)
}

// Only public board units are considered. A later boost can grant pierce,
// so leave final target eligibility to the usual selection rules.
func (e *Engine) targetPowerOverrides(main *CardInstance) map[string]int {
	modifier, ok := cardBehavior(main).(SkillContributionModifier)
	if !ok || !modifier.HasActiveSkillContributionModifier(main) || !skillNeedsTargetInstance(main) {
		return nil
	}
	base := e.quotedPowerBeforeScaling(main, main, skillPurposeAttack, nil)
	var targets map[string]int
	for seat, ps := range e.State.Players {
		for col, column := range ps.Units {
			for row, unit := range column {
				if unit == nil {
					continue
				}
				if raw := e.quotedPowerBeforeScaling(main, main, skillPurposeAttack, unit); raw != base {
					if targets == nil {
						targets = make(map[string]int)
					}
					targets[fmt.Sprintf("%d:%d:%d", seat, col, row)] = raw
				}
			}
		}
	}
	return targets
}

// Only the owner may receive these keys: main spells include private hand scrolls.
func (e *Engine) addBoostPowerOverrides(info map[string]any, ps *PlayerState, boost *CardInstance, plan *spellPowerPlan, mainUse, boostUse skillPurpose, key string) {
	modifier, ok := cardBehavior(boost).(SkillContributionModifier)
	if !ok || !modifier.HasActiveSkillContributionModifier(boost) {
		return
	}
	var overrides map[string]int
	consider := func(main *CardInstance) {
		if main.InstanceID == boost.InstanceID || !canBoostMainSpells(boost.Card, boostUse, []*CardInstance{main}) {
			return
		}
		if plan != nil {
			if raw := e.quotedPowerBeforeScaling(boost, main, boostUse, nil); raw != plan.Boost {
				if plan.ByMain == nil {
					plan.ByMain = make(map[string]int)
				}
				plan.ByMain[main.InstanceID] = raw
			}
		}
		power := e.effectiveSkillPowerForPurposeWithData(ps.PlayerID, boost, main, boostUse, map[string]any{"stat": "power"})
		if power != info[key] {
			if overrides == nil {
				overrides = make(map[string]int)
			}
			overrides[main.InstanceID] = power
		}
	}
	for _, main := range e.ruleSources(ps) {
		if main.Card.IsSkill() && e.validateSkillForPurpose(main, mainUse) == nil {
			consider(main)
		}
	}
	for _, main := range ps.Hand {
		if mainUse == skillPurposeAttack && !spellScrollUsesGenericCast(main.Card) {
			continue
		}
		if e.validateHandSpellScrollForPurpose(main, mainUse) == nil {
			consider(main)
		}
	}
	if len(overrides) > 0 {
		info[key+"_by_main"] = overrides
	}
}

// Attack is clamped after the boost contribution and any power threshold.
// Keeping the signed value here avoids undoing a debuff at zero attack.
func (e *Engine) projectAttackQuote(info map[string]any, main, boost *CardInstance) {
	player := main.OwnerID
	if info["can_attack_boost"] == true {
		bonus := e.skillContributionStatsWithData(player, boost, nil, skillPurposeAttackBoost, map[string]any{"stat": "damage"}).BoostDamageBonus
		if bonus != 0 {
			info["boost_attack_bonus"] = bonus
		}
	}
	if info["can_attack"] != true {
		return
	}
	ctx := map[string]any{"stat": "damage", "final_power": 0}
	base := max(0, main.Card.Attack+main.AttackBonus)
	attack := func() int {
		return e.spellAttackBeforeClamp(player, main, base, nil, skillPurposeAttack, ctx)
	}
	info["attack_before_boosts"] = attack()
	if b, ok := cardBehavior(main).(interface{ AttackPowerStep() int }); ok {
		info["attack_power_step"] = b.AttackPowerStep()
	}
	if e.effectiveSpellArea(main) == SpellAreaFrontRow {
		values := map[int]int{}
		for _, seat := range e.enemySeats(player) {
			ctx["affected_units"] = e.spellAffectedUnits(seat, main, SpellTarget{Type: "unit"})
			values[seat] = attack()
		}
		if len(values) == 1 {
			for _, value := range values {
				info["attack_before_boosts"] = value
			}
		} else {
			info["attack_by_board"] = values
		}
	}
	if _, ok := cardBehavior(main).(spellDamageReplacement); ok {
		var noDamage []string
		for seat, ps := range e.State.Players {
			for col, column := range ps.Units {
				for row, unit := range column {
					if unit != nil && replacesSpellDamage(&EffectContext{Engine: e, Source: main, PlayerID: player, OpponentID: seat, Target: unit}) {
						noDamage = append(noDamage, fmt.Sprintf("%d:%d:%d", seat, col, row))
					}
				}
			}
		}
		info["non_damaging_targets"] = noDamage
	}
}
