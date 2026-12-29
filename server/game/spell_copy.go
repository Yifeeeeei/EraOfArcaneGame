package game

import (
	"eraofarcane/model"
	"fmt"
)

// Copying changes the spell being resolved, while its physical source still
// owns payment, orientation and zone movement. It never consumes the copied card.
type SpellCopyBehavior interface {
	HasActiveSpellCopy(*CardInstance) bool
	SpellCopies(*EffectContext) []*CardInstance
	AutomaticSpellCopy() bool
}

func (AlwaysActive) HasActiveSpellCopy(*CardInstance) bool { return true }

type spellCopyUse struct {
	id      string
	purpose skillPurpose
}

type copyAttackCosts struct {
	target     SpellTarget
	scrollCost map[string]int
}

func (e *Engine) validateCopiedOrLearnedSpell(spell, handSource *CardInstance, purpose skillPurpose) error {
	if handSource != nil {
		return e.validateHandSpellScrollForPurpose(spell, purpose)
	}
	return e.validateSkillForPurpose(spell, purpose)
}

func physicalSpellSource(card *CardInstance) *CardInstance {
	if card != nil && card.masterySource != nil {
		return card.masterySource
	}
	if card != nil && card.copySource != nil {
		return card.copySource
	}
	return card
}

func spellForm(card *CardInstance, forms map[string]*CardInstance) *CardInstance {
	if card != nil && forms[card.InstanceID] != nil {
		return forms[card.InstanceID]
	}
	return card
}

func (e *Engine) spellCopies(source *CardInstance, purpose skillPurpose, mains ...*CardInstance) []*CardInstance {
	if source == nil || e.hasEffectiveStatus(source, StatusPetrify) {
		return nil
	}
	b, ok := cardBehavior(source).(SpellCopyBehavior)
	if !ok || !b.HasActiveSpellCopy(source) {
		return nil
	}
	var result []*CardInstance
	for _, card := range b.SpellCopies(e.skillContext(source.OwnerID, source)) {
		if card != nil && card.Card != nil && canBoostMainSpells(card.Card, purpose, mains) {
			result = append(result, card)
		}
	}
	return result
}

func (e *Engine) copiedSpellForm(source, base *CardInstance) *CardInstance {
	form := snapshotFieldCard(base)
	form.InstanceID, form.OwnerID = source.InstanceID, source.OwnerID
	form.copySource, form.fieldLife = source, nil
	form.publicCopyDonorID = ""
	if cardInstanceInSlice(e.State.Players[source.OwnerID].Skills[:], base) {
		form.publicCopyDonorID = base.InstanceID
	}
	form.IsHorizontal = source.IsHorizontal
	form.usePayment, form.arcaneOnenessReveal = nil, nil
	return form
}

func copyActionData(action ActionMessage) map[string]any {
	data := map[string]any{}
	for k, v := range action.Data {
		data[k] = v
	}
	return data
}

func (e *Engine) prepareSpellCopies(playerID int, action ActionMessage, uses []spellCopyUse, attack *copyAttackCosts, retry func(ActionMessage) error) (map[string]*CardInstance, bool, error) {
	forms := map[string]*CardInstance{}
	selected, _ := action.Data["spell_copies"].(map[string]any)
	ps := e.State.Players[playerID]
	// Copy choices cannot change the physical cards' printed use costs.
	copyPresent := false
	sources := make([]*CardInstance, len(uses))
	// Choose a physical card only once. Validate this before a copy choice
	// can suspend the action and leave every answer to that choice invalid.
	seen := make(map[string]bool, len(uses))
	for index, use := range uses {
		if seen[use.id] {
			return nil, false, fmt.Errorf("spell source %s selected more than once", use.id)
		}
		seen[use.id] = true
		source := e.findSkill(ps, use.id)
		if source == nil {
			source, _ = ps.FindHandCard(use.id)
		}
		if source == nil {
			return nil, false, fmt.Errorf("spell source %s not found", use.id)
		}
		sources[index] = source
		if _, ok := cardBehavior(source).(SpellCopyBehavior); ok {
			copyPresent = true
		} else if index == 0 && len(uses) > 1 && !canSkillBeBoosted(source) {
			return nil, false, fmt.Errorf("skill cannot be boosted")
		}
	}
	if !copyPresent {
		return forms, false, nil
	}
	if err := e.preflightCopyCosts(ps, action, uses, sources, attack); err != nil {
		return nil, false, err
	}
	for index, use := range uses {
		source := sources[index]
		b, ok := cardBehavior(source).(SpellCopyBehavior)
		if !ok {
			continue
		}
		if source.Card.IsSkill() {
			if err := e.validateReadySkill(source); err != nil {
				return nil, false, err
			}
		}
		var mains []*CardInstance
		if index > 0 {
			mains = []*CardInstance{spellForm(sources[0], forms)}
		}
		options := e.spellCopies(source, use.purpose, mains...)
		if index == 0 && len(uses) > 1 {
			compatible := options[:0]
			for _, option := range options {
				if e.copySupportsBoosts(option, sources[1:], uses[1].purpose) {
					compatible = append(compatible, option)
				}
			}
			options = compatible
		}
		if len(options) == 0 {
			return nil, false, fmt.Errorf("no eligible spell to copy")
		}
		id, _ := selected[use.id].(string)
		if id == "" && len(options) == 1 && b.AutomaticSpellCopy() {
			id = options[0].InstanceID
		}
		if id == "" {
			candidates := make([]map[string]any, 0, len(options))
			for _, card := range options {
				candidates = append(candidates, candidateInfo(card, "skill", "own"))
			}
			e.SetPendingActionWithError(playerID, "spell_copy_choice", source.Card.Name+":选择本次复制的法术", candidates, 1, 1, nil, false, func(ids []string, _ map[string]any) error {
				data := copyActionData(action)
				choices := map[string]any{}
				for key, value := range selected {
					choices[key] = value
				}
				choices[use.id] = firstSelected(ids)
				data["spell_copies"] = choices
				return retry(ActionMessage{Action: action.Action, Data: data})
			})
			return nil, true, nil
		}
		var base *CardInstance
		for _, candidate := range options {
			if candidate.InstanceID == id {
				base = candidate
				break
			}
		}
		if base == nil {
			return nil, false, fmt.Errorf("invalid copied spell")
		}
		forms[use.id] = e.copiedSpellForm(source, base)
	}
	return forms, false, nil
}

func (e *Engine) copySupportsBoosts(main *CardInstance, boosts []*CardInstance, purpose skillPurpose) bool {
	for _, boost := range boosts {
		if _, copies := cardBehavior(boost).(SpellCopyBehavior); copies {
			if len(e.spellCopies(boost, purpose, main)) == 0 {
				return false
			}
		} else if !canBoostMainSpells(boost.Card, purpose, []*CardInstance{main}) {
			return false
		}
	}
	return true
}

// Mirror the committed payment order. A copied form does not replace the
// physical source's cost, strict payment requirement or scroll discount.
func (e *Engine) preflightCopyCosts(ps *PlayerState, action ActionMessage, uses []spellCopyUse, sources []*CardInstance, attack *copyAttackCosts) error {
	plan := newActionCostPlan(ps)
	var quotes spellQuotes
	var units []*CardInstance
	var extra map[string]any
	if attack != nil {
		extra = map[string]any{"spell_target": attack.target, "spell_target_unit": e.spellTargetUnitForCaster(ps.PlayerID, attack.target)}
	} else {
		overexertIDs, _ := action.Data["overexert_ids"].([]any)
		var err error
		units, err = e.collectOverexertUnits(ps, stringsFromAnySlice(overexertIDs))
		if err != nil {
			return err
		}
	}
	add := func(index int) {
		source := sources[index]
		var costs costOptions
		switch {
		case index == 0 && attack != nil && attack.scrollCost != nil:
			costs = costOptions{copyElementCost(attack.scrollCost)}
		case source.Card.IsSkill():
			var data map[string]any
			if index == 0 {
				data = extra
			}
			costs = plan.skillUseCostOptions(e, source, uses[index].purpose, data, 0)
		default:
			costs = costOptions{plan.cardPlayCost(e, source)}
		}
		quotes.add(source, costs, action)
	}
	add(0)
	for _, skills := range []bool{true, false} {
		for i := 1; i < len(sources); i++ {
			if sources[i].Card.IsSkill() == skills {
				add(i)
			}
		}
	}
	available := e.availableElementsWithOverexert(ps, units)
	strict := e.availableStrictArcaneWithOverexert(ps, units)
	available[model.ElementArcane] += strict
	for _, quote := range quotes {
		if !e.canPayCostWithOverexertOptions(ps, quote.total, units, e.playerHasLightWildcard(ps)) {
			continue
		}
		if _, ok := e.findSpellPayments(ps, quote.parts, available, nil, strict, true); ok {
			return nil
		}
	}
	return fmt.Errorf("not enough eligible elements for copied spell costs")
}

func (e *Engine) chooseCopiedAttackTarget(playerID int, spell *CardInstance, action ActionMessage, retry func(ActionMessage) error) (bool, error) {
	if spell.copySource == nil || !skillNeedsTargetInstance(spell) || action.Data["target_type"] == "unit" {
		return false, nil
	}
	candidates := e.spellTargetCandidates(playerID, spell)
	if len(candidates) == 0 {
		return false, fmt.Errorf("copied spell has no legal target")
	}
	e.SetPendingActionWithError(playerID, "copied_spell_target", "选择复制法术「"+spell.Card.Name+"」的目标", candidates, 1, 1, nil, false, func(ids []string, _ map[string]any) error {
		target := selectedSpellTargetFromCandidates(e, playerID, spell, firstSelected(ids), candidates)
		if target == nil {
			return fmt.Errorf("invalid copied spell target")
		}
		data := copyActionData(action)
		data["target_type"], data["target_col"], data["target_row"] = target.Type, float64(target.Position.Col), float64(target.Position.Row)
		if target.AreaOrigin != nil {
			data["area_col"], data["area_row"] = float64(target.AreaOrigin.Col), float64(target.AreaOrigin.Row)
		}
		if target.OwnerID != nil {
			data["target_owner"] = *target.OwnerID
		}
		return retry(ActionMessage{Action: action.Action, Data: data})
	})
	return true, nil
}

func (e *Engine) chooseCopiedItemBoosts(playerID int, spell *CardInstance, action ActionMessage) bool {
	if _, supplied := action.Data["boost_ids"]; supplied || !canSkillBeBoosted(spell) {
		return false
	}
	ps := e.State.Players[playerID]
	candidates := []map[string]any{}
	for _, card := range e.ruleSources(ps) {
		if card == nil || card.InstanceID == spell.InstanceID || !card.Card.IsSkill() {
			continue
		}
		if e.validateSkillForPurpose(card, skillPurposeAttackBoost, spell) == nil || len(e.spellCopies(card, skillPurposeAttackBoost, spell)) > 0 {
			candidates = append(candidates, candidateInfo(card, "skill", "own"))
		}
	}
	for _, card := range ps.Hand {
		if card.InstanceID == spell.InstanceID || !isSpellScrollCard(card.Card) {
			continue
		}
		if e.validateHandSpellScrollForPurpose(card, skillPurposeAttackBoost, spell) == nil || len(e.spellCopies(card, skillPurposeAttackBoost, spell)) > 0 {
			candidates = append(candidates, candidateInfo(card, "hand", "own"))
		}
	}
	if len(candidates) == 0 {
		return false
	}
	e.SetPendingActionWithError(playerID, "copied_spell_boosts", "为复制的法术选择强化，也可跳过", candidates, 0, len(candidates), nil, false, func(ids []string, _ map[string]any) error {
		data := copyActionData(action)
		values := []any{}
		for _, id := range ids {
			values = append(values, id)
		}
		data["boost_ids"] = values
		delete(data, "payment")
		return e.handleCastSpell(playerID, ActionMessage{Data: data})
	})
	return true
}

func hasCopiedSpellUse(skill *CardInstance, boosts []*CardInstance) bool {
	if skill != nil && skill.copySource != nil {
		return true
	}
	for _, boost := range boosts {
		if boost.copySource != nil {
			return true
		}
	}
	return false
}

func (e *Engine) retryCopiedSpellPayment(playerID int, action ActionMessage, costs costOptions, available map[string]int, strictArcane int, retry func(ActionMessage) error) {
	available[model.ElementArcane] += strictArcane
	e.setPendingPayment(playerID, "copied_spell_payment", "实际支付不满足卡牌约束，请重新选择元素", []map[string]any{{"instance_id": "pay", "name": "重新支付", "zone": "choice"}}, 1, 1, costs, false, map[string]any{"payment_available": available, "payment_strict_arcane": strictArcane}, func(_ []string, choice map[string]any) error {
		data := copyActionData(action)
		data["payment"] = choice["payment"]
		data["copy_payment_done"] = true
		return retry(ActionMessage{Action: action.Action, Data: data})
	})
}
