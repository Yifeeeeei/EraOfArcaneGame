package game

import (
	"fmt"
)

func (e *Engine) handleReactSpell(playerID int, action ActionMessage) error {
	if e.State.Phase != PhaseDefenseWindow {
		return fmt.Errorf("not in spell reaction window")
	}
	if e.State.PendingSpell == nil {
		return fmt.Errorf("no pending spell")
	}
	if !e.isEnemy(playerID, e.State.PendingSpell.AttackerID) {
		return fmt.Errorf("attacker cannot react to their own spell this way")
	}
	if !defenseWindowMatches(e.State.PendingSpell, action) {
		return fmt.Errorf("防御窗口已更新")
	}
	if spellSuppressesOpponentResponses(e.State.PendingSpell.Skill) {
		return fmt.Errorf("opponent cannot react to this spell")
	}

	instanceID, _ := action.Data["instance_id"].(string)
	ps := e.State.Players[playerID]
	skill := e.findReactionCard(ps, instanceID)
	if skill == nil {
		return fmt.Errorf("reaction skill not found")
	}
	if err := e.validateSkillForPurpose(skill, skillPurposeReaction); err != nil {
		return err
	}
	costs := costOptions{{}}
	if skill.Card.IsSkill() {
		costs = e.skillUseCostOptions(ps, skill, skillPurposeReaction, nil, 0)
	}
	if err := e.payAndUseSpellReaction(playerID, skill, costs, action); err != nil {
		return err
	}
	behavior := behaviorForNumber(skill.Card.Number).(SpellReactionBehavior)
	if !behavior.HasActiveSpellReaction(skill) {
		return fmt.Errorf("skill cannot react to spells")
	}
	ctx := &EffectContext{
		Engine:     e,
		Source:     skill,
		PlayerID:   playerID,
		OpponentID: e.State.PendingSpell.AttackerID,
		ExtraData: map[string]any{
			"react_player": playerID,
			"spell":        e.State.PendingSpell,
		},
	}
	return behavior.OnSpellReaction(ctx, e.State.PendingSpell)
}

func (e *Engine) payAndUseSpellReaction(playerID int, skill *CardInstance, costs costOptions, action ActionMessage) error {
	ps := e.State.Players[playerID]
	overexertIDsRaw, _ := action.Data["overexert_ids"].([]any)
	overexertIDs := stringsFromAnySlice(overexertIDsRaw)
	overexertUnits, err := e.collectOverexertUnits(ps, overexertIDs)
	if err != nil {
		return err
	}
	cost := costs.defenseCost(e, ps, overexertUnits, action)
	if !e.canPayCostWithOverexertOptions(ps, cost, overexertUnits, e.playerHasLightWildcard(ps)) {
		return fmt.Errorf("not enough elements")
	}
	if !e.payDefenseCostWithOptions(ps, cost, action, overexertUnits, e.playerHasLightWildcard(ps)) {
		return fmt.Errorf("invalid payment")
	}
	e.destroyFuyeDoomedAfterExert(overexertUnits)

	if skill.Card.IsSkill() {
		e.countCard(playerID, skill, "cast")
		skill.IsHorizontal = true
		if !e.shouldSkipCooldown(ps, skill) {
			e.ApplyKeywordOnSkillUse(skill)
		}
		e.applySkillUseCooldownModifiers(ps, skill)
	}
	if skill.Card.IsSkill() {
		e.consumeNextSkillUseModifiers(ps, skill)
	}
	e.advanceMasteryForUsedSkills(playerID, skill)
	return nil
}

func (e *Engine) offerSpellHitReaction(ctx *EffectContext, actionType, prompt string, canResolve func() bool, apply func()) {
	playerID, skill := ctx.PlayerID, ctx.Source
	ps := e.State.Players[playerID]
	prices := func() costOptions { return e.skillUseCostOptions(ps, skill, skillPurposeReaction, nil, 0) }
	costs := prices()
	available := func() bool {
		if !canResolve() || e.findSkill(ps, skill.InstanceID) != skill || e.validateReadySkill(skill) != nil ||
			e.actionRestricted(RuleUseSkill, skill) || skill.Statuses[StatusCannotUseSkillUntilTurn] >= e.turnOrdinal() ||
			e.validateSkillUsePermissionModifiers(skill, skillPurposeReaction) != nil {
			return false
		}
		var payers []*CardInstance
		for _, card := range e.getAllFieldCards(ps) {
			if (card.Position != nil && (card.Card.IsCompanion() || card.Card.IsHero()) || isEquipmentCard(card.Card)) && e.canConsumeCard(card) {
				payers = append(payers, card)
			}
		}
		return e.canPayCostWithOverexertOptions(ps, prices().defenseCost(e, ps, payers, ActionMessage{}), payers, e.playerHasLightWildcard(ps))
	}
	e.queuePendingAction(&PendingAction{
		PlayerID: playerID, Type: actionType, Prompt: prompt,
		Candidates: []map[string]any{candidateInfo(skill, "skill", "own")}, MaxSelect: 1,
		Cost: costs[0], CostOptions: costs.alternatives(), CanOverexert: true,
		Available: available,
		Refresh: func(action *PendingAction) {
			current := prices()
			action.Cost, action.CostOptions = current[0], current.alternatives()
		},
		CallbackErr: func(selected []string, data map[string]any) error {
			if len(selected) == 0 {
				return nil
			}
			currentCost := prices()
			if err := e.payAndUseSpellReaction(playerID, skill, currentCost, ActionMessage{Data: data}); err != nil {
				return err
			}
			apply()
			e.finishSkillReaction(skill, nil)
			return nil
		},
	})
}
