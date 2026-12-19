package game

import (
	"fmt"
	"slices"
)

// Death handlers retain the departed field object. The graveyard holds a
// separate clean card with the same instance ID.
func (ps *PlayerState) graveyardCard(instanceID string) *CardInstance {
	for _, card := range ps.Graveyard {
		if card != nil && card.InstanceID == instanceID {
			return card
		}
	}
	return nil
}

func revivableCompanion(card *CardInstance) bool {
	return maxLife(card) > 0 && card.Card.IsCompanion()
}

func (e *Engine) reviveCompanionFromGraveyard(playerID int, instanceID string) bool {
	return e.reviveCompanionFromGraveyardWithLife(playerID, instanceID, 0, true)
}

func (e *Engine) reviveCompanionFromGraveyardAtOneLife(playerID int, instanceID string) bool {
	return e.reviveCompanionFromGraveyardWithLife(playerID, instanceID, 1, false)
}

func (e *Engine) reviveCompanionFromGraveyardWithLife(playerID int, instanceID string, life int, payCost bool) bool {
	ps := e.State.Players[playerID]
	if pos := ps.FindEmptyPosition(); pos != nil {
		return e.reviveCompanionFromGraveyardWithLifeAtPosition(playerID, instanceID, life, payCost, *pos)
	}
	// On a full board only a devoured unit can supply a destination.
	card := ps.graveyardCard(instanceID)
	if !revivableCompanion(card) || payCost && !e.canPayCost(ps, card.Card.ElementsCost) {
		return false
	}
	revive := revival{card: card, life: life}
	if payCost {
		revive.cost = card.Card.ElementsCost
	}
	return e.choosePaidEffectEntry(playerID, card, nil, nil, "revive_position", "选择复活位置",
		revive.cost, map[string]any{"reviving_instance_id": instanceID},
		func(pos Position, materials []*CardInstance, data map[string]any) error {
			return e.commitRevival(playerID, revive, pos, materials, data)
		})
}

func (e *Engine) reviveCompanionFromGraveyardWithLifeAtPosition(playerID int, instanceID string, life int, payCost bool, pos Position) bool {
	var cost map[string]int
	if payCost {
		card := e.State.Players[playerID].graveyardCard(instanceID)
		if !revivableCompanion(card) {
			return false
		}
		cost = card.Card.ElementsCost
	}
	return e.reviveCompanionAtPosition(playerID, instanceID, life, pos, cost, nil)
}

// A fixed destination still requires devour, including when the elemental
// cost is waived. No-devour revivals continue to resolve synchronously.
func (e *Engine) reviveCompanionAtPosition(playerID int, instanceID string, life int, pos Position, cost map[string]int, data map[string]any) bool {
	ps := e.State.Players[playerID]
	card := ps.graveyardCard(instanceID)
	if !pos.Valid() || !revivableCompanion(card) || cost != nil && !e.canPayCostForAction(ps, cost, ActionMessage{Data: data}) {
		return false
	}
	revive := revival{card: card, life: life, cost: cost}
	return e.chooseDevourForPosition(playerID, card, pos, func(materials []*CardInstance) error {
		return e.commitRevival(playerID, revive, pos, materials, data)
	})
}

type revival struct {
	card           *CardInstance
	life           int // zero restores full life
	cost           map[string]int
	exileEquipment *CardInstance
}

// The choice helpers validate the destination and materials. Recheck the
// original graveyard visit and any reserved equipment before spending either.
func (e *Engine) commitRevival(playerID int, revive revival, pos Position, materials []*CardInstance, data map[string]any) error {
	ps, card := e.State.Players[playerID], revive.card
	index := slices.Index(ps.Graveyard, card)
	if index < 0 || !revivableCompanion(card) {
		return fmt.Errorf("复活目标已经失效")
	}
	source := revive.exileEquipment
	if source != nil && (!slices.Contains(ps.Equipment[:], source) || slices.Contains(materials, source)) {
		return fmt.Errorf("复活所需的装备已经失效")
	}
	if revive.cost != nil && !e.payCostForAction(ps, revive.cost, ActionMessage{Data: data}) {
		return fmt.Errorf("复活的支付费用无效")
	}
	if source != nil {
		e.removeEquipmentFromGame(playerID, source.InstanceID)
	}
	ps.Graveyard = slices.Delete(ps.Graveyard, index, index+1)
	deaths := e.spendEntryDevour(playerID, materials)
	card.CurrentLife = maxLife(card)
	if revive.life > 0 {
		card.CurrentLife = min(revive.life, card.CurrentLife)
	}
	e.commitCompanionEntry(playerID, card, pos, true, map[string]any{"elements": ps.Elements}, deaths...)
	return nil
}

func (e *Engine) removeEquipmentFromGame(playerID int, instanceID string) bool {
	ps := e.State.Players[playerID]
	for i, card := range ps.Equipment {
		if card == nil || card.InstanceID != instanceID {
			continue
		}
		ps.Equipment[i] = nil
		card = e.leaveBattlefield(card)
		ps.Exile = append(ps.Exile, card)
		e.emit(GameEvent{Type: "card_removed_from_game", Player: playerID, Data: map[string]any{"card": cardToInfo(card)}})
		return true
	}
	return false
}

func (e *Engine) removeStoredArchmageStaffSkillAfterUse(playerID int, skill *CardInstance) bool {
	if skill == nil || skill.Statuses[archmageStaffStoredSkillStatus] <= 0 {
		return false
	}
	ps := e.State.Players[playerID]
	for _, host := range e.getAllFieldCards(ps) {
		if host == nil {
			continue
		}
		for i, bound := range host.BoundSkills {
			if bound == nil || bound.InstanceID != skill.InstanceID {
				continue
			}
			host.BoundSkills = append(host.BoundSkills[:i], host.BoundSkills[i+1:]...)
			e.emit(GameEvent{Type: "card_removed_from_game", Player: playerID, Data: map[string]any{"card": cardToInfo(skill)}})
			return true
		}
	}
	return false
}

func (e *Engine) nonHeroFieldCardCandidates(playerID int) []map[string]any {
	candidates := make([]map[string]any, 0)
	for ownerID, ps := range e.State.Players {
		side := "enemy"
		if ownerID == playerID {
			side = "own"
		}
		for col := 0; col < 3; col++ {
			for row := 0; row < 3; row++ {
				if unit := ps.Units[col][row]; unit != nil && !unit.Card.IsHero() {
					candidates = append(candidates, candidateInfo(unit, "unit", side))
				}
				if terrain := ps.Terrain[col][row]; terrain != nil {
					candidates = append(candidates, candidateInfo(terrain, "terrain", side))
				}
			}
		}
		for _, skill := range ps.Skills {
			if skill != nil {
				candidates = append(candidates, candidateInfo(skill, "skill", side))
			}
		}
		for _, equipment := range ps.Equipment {
			if equipment != nil {
				candidates = append(candidates, candidateInfo(equipment, "equipment", side))
			}
		}
	}
	return candidates
}

func (e *Engine) removeFieldCardFromGameByID(instanceID string) bool {
	for playerID, ps := range e.State.Players {
		for col := 0; col < 3; col++ {
			for row := 0; row < 3; row++ {
				if unit := ps.Units[col][row]; unit != nil && unit.InstanceID == instanceID && !unit.Card.IsHero() {
					ps.Units[col][row] = nil
					unit = e.leaveBattlefield(unit)
					ps.Exile = append(ps.Exile, unit)
					e.emit(GameEvent{Type: "card_removed_from_game", Player: playerID, Data: map[string]any{"card": cardToInfo(unit)}})
					return true
				}
				if terrain := ps.Terrain[col][row]; terrain != nil && terrain.InstanceID == instanceID {
					ps.Terrain[col][row] = nil
					terrain = e.leaveBattlefield(terrain)
					ps.Exile = append(ps.Exile, terrain)
					e.emit(GameEvent{Type: "card_removed_from_game", Player: playerID, Data: map[string]any{"card": cardToInfo(terrain)}})
					return true
				}
			}
		}
		for i, skill := range ps.Skills {
			if skill != nil && skill.InstanceID == instanceID {
				ps.Skills[i] = nil
				skill = e.leaveBattlefield(skill)
				ps.Exile = append(ps.Exile, skill)
				e.emit(GameEvent{Type: "card_removed_from_game", Player: playerID, Data: map[string]any{"card": cardToInfo(skill)}})
				e.notifyCardStateChanges(CardStateChange{Card: skill, LeftField: true})
				return true
			}
		}
		for i, equipment := range ps.Equipment {
			if equipment != nil && equipment.InstanceID == instanceID {
				ps.Equipment[i] = nil
				equipment = e.leaveBattlefield(equipment)
				ps.Exile = append(ps.Exile, equipment)
				e.emit(GameEvent{Type: "card_removed_from_game", Player: playerID, Data: map[string]any{"card": cardToInfo(equipment)}})
				return true
			}
		}
	}
	return false
}

func (e *Engine) exileCard(playerID int, card *CardInstance) bool {
	if card == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return false
	}
	owner := e.State.Players[playerID]
	wasField := e.isBattlefieldInstance(card)
	for _, ps := range e.State.Players {
		if ps == nil {
			continue
		}
		if removed := e.detachCardFromKnownZones(ps, card.InstanceID); removed != nil {
			if wasField {
				removed = e.leaveBattlefield(removed)
			}
			owner.Exile = append(owner.Exile, removed)
			e.emit(GameEvent{Type: "card_exiled", Player: playerID, Data: map[string]any{"card": cardToInfo(removed)}})
			return true
		}
	}
	return false
}

func (e *Engine) placeCardUnder(host *CardInstance, card *CardInstance) bool {
	if host == nil || card == nil || host.InstanceID == card.InstanceID {
		return false
	}
	wasField := e.isBattlefieldInstance(card)
	for _, ps := range e.State.Players {
		if ps == nil {
			continue
		}
		if removed := e.detachCardFromKnownZones(ps, card.InstanceID); removed != nil {
			if wasField {
				removed = e.leaveBattlefield(removed)
			}
			host.UnderCards = append(host.UnderCards, removed)
			e.emit(GameEvent{Type: "card_placed_under", Player: host.OwnerID, Data: map[string]any{
				"host": cardToInfo(host),
				"card": cardToInfo(removed),
			}})
			return true
		}
	}
	return false
}

const transferredBoundSkillStatus = "transferred_bound_skill"

func markTransferredBoundSkill(skill *CardInstance) {
	if skill == nil {
		return
	}
	if skill.Statuses == nil {
		skill.Statuses = make(map[string]int)
	}
	skill.Statuses[transferredBoundSkillStatus] = 1
}

func isTransferredBoundSkill(skill *CardInstance) bool {
	return skill != nil && skill.Statuses != nil && skill.Statuses[transferredBoundSkillStatus] > 0
}

func (e *Engine) exileTransferredBoundSkills(ownerID int, host *CardInstance) {
	if e == nil || host == nil || len(host.BoundSkills) == 0 {
		return
	}
	remaining := make([]*CardInstance, 0, len(host.BoundSkills))
	for _, skill := range host.BoundSkills {
		if skill == nil || !isTransferredBoundSkill(skill) {
			remaining = append(remaining, skill)
			continue
		}
		exileOwner := skill.OwnerID
		if exileOwner < 0 || exileOwner >= len(e.State.Players) || e.State.Players[exileOwner] == nil {
			exileOwner = ownerID
		}
		skill = e.leaveBattlefield(skill)
		e.State.Players[exileOwner].Exile = append(e.State.Players[exileOwner].Exile, skill)
		e.emit(GameEvent{Type: "card_exiled", Player: exileOwner, Data: map[string]any{"card": cardToInfo(skill)}})
	}
	host.BoundSkills = remaining
}

func (e *Engine) detachCardFromKnownZones(ps *PlayerState, instanceID string) *CardInstance {
	if ps == nil || instanceID == "" {
		return nil
	}
	for i, card := range ps.Hand {
		if card != nil && card.InstanceID == instanceID {
			ps.Hand = append(ps.Hand[:i], ps.Hand[i+1:]...)
			if ps.RevealedHand != nil {
				delete(ps.RevealedHand, instanceID)
			}
			return card
		}
	}
	for i, card := range ps.Deck {
		if card != nil && card.InstanceID == instanceID {
			ps.Deck = append(ps.Deck[:i], ps.Deck[i+1:]...)
			return card
		}
	}
	for i, card := range ps.SkillPool {
		if card != nil && card.InstanceID == instanceID {
			ps.SkillPool = append(ps.SkillPool[:i], ps.SkillPool[i+1:]...)
			return card
		}
	}
	for i, card := range ps.Graveyard {
		if card != nil && card.InstanceID == instanceID {
			ps.Graveyard = append(ps.Graveyard[:i], ps.Graveyard[i+1:]...)
			return card
		}
	}
	for i, card := range ps.Exile {
		if card != nil && card.InstanceID == instanceID {
			ps.Exile = append(ps.Exile[:i], ps.Exile[i+1:]...)
			return card
		}
	}
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			if unit := ps.Units[col][row]; unit != nil && unit.InstanceID == instanceID && !unit.Card.IsHero() {
				ps.Units[col][row] = nil
				return unit
			}
			if terrain := ps.Terrain[col][row]; terrain != nil && terrain.InstanceID == instanceID {
				ps.Terrain[col][row] = nil
				return terrain
			}
		}
	}
	for i, card := range ps.Skills {
		if card != nil && card.InstanceID == instanceID {
			ps.Skills[i] = nil
			return card
		}
	}
	for i, card := range ps.Equipment {
		if card != nil && card.InstanceID == instanceID {
			ps.Equipment[i] = nil
			return card
		}
	}
	for _, host := range e.getAllFieldCards(ps) {
		if host == nil {
			continue
		}
		for i, under := range host.UnderCards {
			if under != nil && under.InstanceID == instanceID {
				host.UnderCards = append(host.UnderCards[:i], host.UnderCards[i+1:]...)
				return under
			}
		}
		for i, bound := range host.BoundSkills {
			if bound != nil && bound.InstanceID == instanceID {
				host.BoundSkills = append(host.BoundSkills[:i], host.BoundSkills[i+1:]...)
				return bound
			}
		}
	}
	return nil
}

func (e *Engine) releaseUnderCardsToGraveyard(ownerID int, host *CardInstance) {
	if host == nil || len(host.UnderCards) == 0 || ownerID < 0 || ownerID >= len(e.State.Players) {
		return
	}
	for _, card := range host.UnderCards {
		if card == nil {
			continue
		}
		graveyardOwner := card.OwnerID
		if graveyardOwner < 0 || graveyardOwner >= len(e.State.Players) || e.State.Players[graveyardOwner] == nil {
			graveyardOwner = ownerID
		}
		e.addToGraveyard(graveyardOwner, card)
		e.emit(GameEvent{Type: "discard", Player: graveyardOwner, Data: map[string]any{
			"card":   cardToInfo(card),
			"reason": "under_card_released",
		}})
	}
	host.UnderCards = nil
}
