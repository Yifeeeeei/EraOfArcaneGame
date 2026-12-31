package game

import (
	"fmt"
	"slices"

	"eraofarcane/model"
)

const DevourLife = "血"

func addSkillToPool(ctx *EffectContext, cardNumber string) {
	card := getCardDB()[cardNumber]
	if card == nil {
		return
	}
	skill := ctx.Engine.newCardInstance(card, ctx.PlayerID, ctx.Engine.State.TurnNumber)
	ctx.Engine.State.Players[ctx.PlayerID].SkillPool = append(ctx.Engine.State.Players[ctx.PlayerID].SkillPool, skill)
	ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
		"source": cardToInfo(ctx.Source),
		"effect": "bind_skill",
		"card":   cardToInfo(skill),
	}})
}

// Return the displaced instance so effects that explicitly exile it can preserve its identity.
func replaceSkillInPool(ctx *EffectContext, oldCardNumber, newCardNumber string) *CardInstance {
	if ctx == nil || ctx.Engine == nil {
		return nil
	}
	card := getCardDB()[newCardNumber]
	if card == nil {
		return nil
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	for i, oldSkill := range ps.SkillPool {
		if oldSkill == nil || oldSkill.Card == nil || oldSkill.Card.Number != oldCardNumber {
			continue
		}
		newSkill := ctx.Engine.newCardInstance(card, ctx.PlayerID, ctx.Engine.State.TurnNumber)
		ps.SkillPool[i] = newSkill
		ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
			"source":   cardToInfo(ctx.Source),
			"effect":   "replace_skill_pool",
			"replaced": cardToInfo(oldSkill),
			"card":     cardToInfo(newSkill),
		}})
		return oldSkill
	}
	return nil
}

func bindSkillToHost(ctx *EffectContext, cardNumber string) {
	if ctx == nil || ctx.Source == nil {
		return
	}
	card := getCardDB()[cardNumber]
	if card == nil {
		return
	}
	skill := ctx.Engine.newCardInstance(card, ctx.PlayerID, ctx.Engine.State.TurnNumber)
	skill.SlotIndex = -1
	skill.IsHorizontal = true
	ctx.Source.BoundSkills = append(ctx.Source.BoundSkills, skill)
	ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
		"source": cardToInfo(ctx.Source),
		"effect": "bind_skill",
		"card":   cardToInfo(skill),
	}})
}

func devourFriendlyCompanion(ctx *EffectContext, cost map[string]int, prompt string) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if !ctx.Engine.canPayCost(ps, cost) {
		return nil
	}
	candidates := ctx.Engine.friendlyUnits(ctx.PlayerID, false, func(card *CardInstance) bool {
		return card != ctx.Source && card.Card.IsCompanion()
	})
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.payCostForAction(ps, cost, ActionMessage{})
	ctx.Engine.SetPendingAction(ctx.PlayerID, "devour_companion", prompt, candidates, 1, 1,
		func(selected []string) {
			if len(selected) == 0 {
				return
			}
			target := ctx.Engine.findFieldCardByInstance(ps, selected[0])
			if target != nil && target != ctx.Source && target.Card.IsCompanion() {
				ctx.Engine.destroyUnitWithCause(target, ctx.PlayerID, DeathCauseDevour)
			}
		})
	return nil
}

func summonDevourRequirement(card *CardInstance) map[string]int {
	if card == nil || card.Card == nil {
		return nil
	}
	behavior := GetEffectRegistry().GetBehavior(card.Card.Number)
	devour, ok := behavior.(SummonDevourRequirementBehavior)
	if !ok || !devour.HasActiveDevourRequirement(card) {
		return nil
	}
	return devour.DevourRequirement()
}

func summonDevourCardRequirement(card *CardInstance) DevourCardRequirement {
	if card == nil || card.Card == nil {
		return DevourCardRequirement{}
	}
	behavior := GetEffectRegistry().GetBehavior(card.Card.Number)
	devour, ok := behavior.(SummonDevourCardRequirementBehavior)
	if !ok || !devour.HasActiveDevourCardRequirement(card) {
		return DevourCardRequirement{}
	}
	return devour.DevourCardRequirement()
}

func cardSatisfiesDevourRequirement(card *CardInstance, requirement map[string]int) bool {
	if len(requirement) == 0 {
		return true
	}
	gain := effectiveElementsGain(card)
	for elem, amount := range requirement {
		if gain[elem] < amount {
			return false
		}
	}
	return true
}

func cardSatisfiesDevourCardRequirement(card *CardInstance, requirement DevourCardRequirement) bool {
	if requirement.Count <= 0 {
		return true
	}
	if card == nil || card.Card == nil {
		return false
	}
	if requirement.CompanionOnly && !card.Card.IsCompanion() {
		return false
	}
	if requirement.Category != "" && card.Card.Category != requirement.Category {
		return false
	}
	return true
}

func searchDeckToHandByPredicate(ctx *EffectContext, actionType string, prompt string, predicate func(*CardInstance) bool) {
	searchDeckToHandByPredicateWithResult(ctx, actionType, prompt, predicate, nil)
}

func searchDeckToHandByPredicateWithResult(ctx *EffectContext, actionType string, prompt string, predicate func(*CardInstance) bool, afterSearch func(*CardInstance)) {
	candidates := ctx.Engine.friendlyDeckCards(ctx.PlayerID, predicate)
	if len(candidates) == 0 {
		return
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, actionType, prompt, candidates, 1, 1,
		func(selected []string) {
			if len(selected) > 0 {
				ctx.Engine.searchDeckCardToHandThen(ctx.PlayerID, selected[0], afterSearch, ctx.Source)
			}
		})
}

func summonCardFreeFromHandOrDeck(ctx *EffectContext, instanceID string) *CardInstance {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	pos := ps.FindEmptyPosition()
	if pos == nil || instanceID == "" {
		return nil
	}
	return summonCardFreeFromHandOrDeckAtPosition(ctx, instanceID, *pos)
}

func summonCardFreeFromHandOrDeckAtPosition(ctx *EffectContext, instanceID string, pos Position) *CardInstance {
	if !pos.Valid() || instanceID == "" {
		return nil
	}
	e := ctx.Engine
	ps := e.State.Players[ctx.PlayerID]
	card, _ := ps.FindHandCard(instanceID)
	fromDeck := card == nil
	if fromDeck {
		for _, candidate := range ps.Deck {
			if candidate != nil && candidate.InstanceID == instanceID {
				card = candidate
				break
			}
		}
	}
	if card == nil || !card.Card.IsCompanion() {
		return nil
	}
	var summoned *CardInstance
	e.chooseDevourForPosition(ctx.PlayerID, card, pos, func(materials []*CardInstance) error {
		if fromDeck {
			i := slices.Index(ps.Deck, card)
			if i < 0 {
				return fmt.Errorf("所选伙伴已离开卡组")
			}
			ps.Deck = slices.Delete(ps.Deck, i, i+1)
			e.shuffleDeck(ctx.PlayerID)
		} else if e.removeFriendlyHandCard(ctx.PlayerID, instanceID) == nil {
			return fmt.Errorf("所选伙伴已离开手牌")
		}
		deaths := e.spendEntryDevour(ctx.PlayerID, materials)
		e.enterCompanion(ctx.PlayerID, card, pos, true, !fromDeck, nil, deaths...)
		summoned = card
		return nil
	})
	return summoned
}

func isWaterCompanion(card *CardInstance) bool {
	return card.Card.IsCompanion() && card.Card.Category == model.ElementWater
}

func isWaterCard(card *CardInstance) bool {
	return card.Card.Category == model.ElementWater
}

func totalCost(cost map[string]int) int {
	total := 0
	for _, amount := range cost {
		total += amount
	}
	return total
}
