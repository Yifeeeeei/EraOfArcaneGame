package game

import (
	"eraofarcane/cards"
	"fmt"
)

func (e *Engine) validateTerrainAction(playerID int) error {
	if e.State.Phase != PhaseMain {
		return fmt.Errorf("not in main phase")
	}
	if !e.mayPlay(playerID) {
		return fmt.Errorf("not your turn")
	}
	if e.actionRestricted(RulePlaceTerrain, nil) {
		return fmt.Errorf("a field rule prevents playing cards")
	}
	return nil
}

func (e *Engine) terrainPlacementPositions(ps *PlayerState) []Position {
	if e.validateTerrainAction(ps.PlayerID) != nil {
		return nil
	}
	var positions []Position
	for col := range ps.Terrain {
		for row, existing := range ps.Terrain[col] {
			if existing == nil {
				positions = append(positions, Position{Col: col, Row: row})
			}
		}
	}
	return positions
}

// handlePlaceTerrain handles placing a terrain card (地形牌) on the battlefield
func (e *Engine) handlePlaceTerrain(playerID int, action ActionMessage) error {
	if err := e.validateTerrainAction(playerID); err != nil {
		return err
	}
	instanceID, _ := action.Data["instance_id"].(string)
	pos, err := requiredBoardPosition(action.Data, "col", "row")
	if err != nil {
		return err
	}
	col := pos.Col
	row := pos.Row

	ps := e.State.Players[playerID]

	// Find card in hand
	card, handIdx := ps.FindHandCard(instanceID)
	if card == nil {
		return fmt.Errorf("card not found in hand")
	}

	// Must be an item with terrain keyword
	if !card.Card.IsItem() {
		return fmt.Errorf("card is not an item")
	}
	if !cards.IsTerrain(card.Card.Number) {
		return fmt.Errorf("card is not a terrain")
	}

	if ps.Terrain[col][row] != nil {
		return fmt.Errorf("position already has terrain")
	}

	// Check cost
	cost := e.effectiveCardPlayCost(ps, card)
	if !e.canPayCost(ps, cost) {
		return fmt.Errorf("not enough elements")
	}

	// Pay cost and place
	if !e.payCostForAction(ps, cost, action) {
		return fmt.Errorf("invalid payment")
	}
	e.notifyCardPlayCostPaid(ps, card)
	ps.RemoveFromHand(handIdx)
	card.Position = &Position{Col: col, Row: row}
	card.EnterTurn = e.State.TurnNumber
	ps.Terrain[col][row] = card

	e.emit(GameEvent{
		Type:   "place_terrain",
		Player: -1,
		Data: map[string]any{
			"player":   playerID,
			"card":     cardToInfo(card),
			"position": pos,
			"elements": ps.Elements,
		},
	})

	// Trigger 入场 (on enter) effects for the terrain
	e.notifyCardEntered(playerID, card, map[string]any{"entered_player": playerID, "terrain": true}, TriggerOnEnter)

	e.checkWinCondition()
	return nil
}

// StatusDestructible marks a terrain in the terrain grid, never the unit
// sharing its cell. Being destructible is independent of any unit's statuses.
const StatusDestructible = "可摧毁"

// These are the explicit terrain keywords in the expansion catalog. As with
// other traits, they do not add any of the cards to the playable card pool.
func terrainCanBeDestroyed(card *CardInstance) bool {
	if card == nil || card.Card == nil {
		return false
	}
	if card.Statuses[StatusDestructible] > 0 {
		return true
	}
	if !card.Card.IsTerrain() {
		return false
	}
	switch card.Card.Number {
	case "2011201", "2011202", "2021307", "2021308", "2121209",
		"2221201", "2221204", "2221205", "2221212", "2311202", "2321207",
		"2401201", "2401202", "2421210", "2521201", "2521304", "2621208", "2621308":
		return true
	}
	return card.Card.HasTag(StatusDestructible)
}

func (e *Engine) destructibleTerrainAt(owner int, pos Position) *CardInstance {
	if !e.liveSeat(owner) || !pos.Valid() {
		return nil
	}
	card := e.State.Players[owner].Terrain[pos.Col][pos.Row]
	if !terrainCanBeDestroyed(card) {
		return nil
	}
	return card
}

// Capture the field instances at impact. A replacement put into the same
// cell by a triggered effect is not part of this hit.
type terrainImpact struct {
	board int
	pos   Position
	card  *CardInstance
}

func (e *Engine) spellTerrainImpacts(attacker, defender int, skill *CardInstance, target SpellTarget, extras []SpellTarget) []terrainImpact {
	if target.Type != "unit" || !isCombatSpellCard(skill.Card) {
		return nil
	}
	var impacts []terrainImpact
	add := func(board int, pos Position) {
		card := e.destructibleTerrainAt(board, pos)
		if card == nil {
			return
		}
		for _, hit := range impacts {
			if hit.card == card {
				return
			}
		}
		impacts = append(impacts, terrainImpact{board, pos, card})
	}
	for _, pos := range e.spellAffectedPositions(defender, skill, target) {
		add(defender, pos)
	}
	for _, extra := range e.extraHitCells(attacker, skill, target, extras) {
		if extra.Type == "unit" {
			add(e.targetBoard(attacker, extra), extra.Position)
		}
	}
	return impacts
}

func (e *Engine) destroyHitTerrain(impact terrainImpact) {
	card, pos := impact.card, impact.pos
	board := e.State.Players[impact.board]
	if board.Terrain[pos.Col][pos.Row] != card {
		return
	}
	board.Terrain[pos.Col][pos.Row] = nil
	e.addToGraveyard(card.OwnerID, e.leaveBattlefield(card))
	e.emit(GameEvent{Type: "terrain_destroyed", Player: -1, Data: map[string]any{
		"player": card.OwnerID, "owner_id": impact.board, "position": pos, "card": cardToInfo(card),
	}})
	e.queueDeathTriggersWithData(card, card.OwnerID, map[string]any{"cause": "spell_hit"})
}
