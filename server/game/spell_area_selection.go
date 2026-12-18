package game

import "fmt"

// A center can be empty before an effect (or a copy) has selected its origin.
// Check all covering squares here. The legacy default may cover no units even
// though another orientation through the same in-range center is legal.
func (e *Engine) occupiedSquares(owner int, skill *CardInstance, target SpellTarget) []SpellTarget {
	var squares []SpellTarget
	for col := 0; col < 2; col++ {
		for row := 0; row < 2; row++ {
			origin := Position{Col: col, Row: row}
			if !squareContains(origin, target.Position) {
				continue
			}
			square := target
			square.AreaOrigin = &origin
			if len(e.spellAffectedUnits(owner, skill, square)) != 0 {
				squares = append(squares, square)
			}
		}
	}
	return squares
}

func squareContains(origin, center Position) bool {
	return origin.Col >= 0 && origin.Col < 2 && origin.Row >= 0 && origin.Row < 2 &&
		center.Col >= origin.Col && center.Col <= origin.Col+1 && center.Row >= origin.Row && center.Row <= origin.Row+1
}

func (e *Engine) canUseEmptyAreaCenter(owner int, skill *CardInstance, target SpellTarget, area SpellArea) bool {
	if area == SpellAreaSquare && target.AreaOrigin == nil {
		return len(e.occupiedSquares(owner, skill, target)) != 0
	}
	return (area == SpellAreaSquare || area == SpellAreaSplashCross) && len(e.spellAffectedUnits(owner, skill, target)) != 0
}

// Effects that cast another spell choose its square before the shared cast
// pipeline commits resources, bonuses, or a new defense window.
func (e *Engine) chooseEffectSpellSquare(playerID int, skill *CardInstance, target SpellTarget, cast func(SpellTarget) error) (bool, error) {
	if choices := e.spellAreaChoices(skill); len(choices) > 1 && target.Area == "" {
		candidates := make([]map[string]any, 0, len(choices))
		labels := map[SpellArea]string{SpellAreaFrontRow: "前排", SpellAreaColumn: "纵列", SpellAreaSquare: "方阵", SpellAreaSplashCross: "溅射"}
		for _, area := range choices {
			candidates = append(candidates, map[string]any{"instance_id": string(area), "name": labels[area], "zone": "choice"})
		}
		e.SetPendingActionWithError(playerID, "spell_area_choice", "选择"+skill.Card.Name+"的范围", candidates, 1, 1, nil, false, func(selected []string, _ map[string]any) error {
			target.Area = SpellArea(firstSelected(selected))
			return cast(target)
		})
		return true, nil
	}
	if err := e.validateSpellAreaSelection(skill, target); err != nil {
		return true, err
	}
	if target.Type != "unit" || e.spellAreaForTarget(skill, target) != SpellAreaSquare || target.AreaOrigin != nil {
		return false, nil
	}
	origins := map[string]Position{}
	candidates := []map[string]any{}
	owner := e.targetBoard(playerID, target)
	for _, square := range e.occupiedSquares(owner, skill, target) {
		col, row := square.AreaOrigin.Col, square.AreaOrigin.Row
		id := fmt.Sprintf("square:%d:%d", col, row)
		origins[id] = *square.AreaOrigin
		candidates = append(candidates, map[string]any{
			"instance_id": id,
			"name":        fmt.Sprintf("%d–%d列 · %d–%d排方阵", col+1, col+2, row+1, row+2),
			"zone":        "area",
			"area_origin": origins[id],
			"owner":       owner,
		})
	}
	if len(candidates) == 1 {
		origin := origins[candidates[0]["instance_id"].(string)]
		target.AreaOrigin = &origin
		return true, cast(target)
	}
	if len(candidates) == 0 {
		return true, fmt.Errorf("所选方阵内至少要有一个单位")
	}
	e.SetPendingActionWithErrorAndContext(playerID, "spell_square_area", "选择"+skill.Card.Name+"的方阵", candidates, 1, 1, nil, false, map[string]any{"source": cardToInfo(skill), "center": target.Position}, func(selected []string, _ map[string]any) error {
		origin, ok := origins[firstSelected(selected)]
		if !ok {
			return fmt.Errorf("invalid square area")
		}
		target.AreaOrigin = &origin
		return cast(target)
	})
	return true, nil
}

func squareAreaOrigin(target SpellTarget) Position {
	if target.AreaOrigin != nil {
		return *target.AreaOrigin
	}
	// Legacy/headless callers retain the previous deterministic default.
	return Position{Col: min(target.Position.Col, 1), Row: min(target.Position.Row, 1)}
}

func (e *Engine) spellAreaSelection(skill *CardInstance, target SpellTarget, action ActionMessage) (SpellTarget, error) {
	var err error
	target, err = e.parseSpellAreaChoice(skill, target, action)
	if err != nil {
		return target, err
	}
	origin, supplied, err := optionalBoardPosition(action.Data, "area_col", "area_row")
	if err != nil {
		return target, err
	}
	if supplied {
		target.AreaOrigin = &origin
	}
	if err := e.validateSpellAreaSelection(skill, target); err != nil {
		return target, err
	}
	return target, nil
}

func (e *Engine) validateSpellAreaSelection(skill *CardInstance, target SpellTarget) error {
	if target.AreaOrigin == nil {
		return nil
	}
	if e.spellAreaForTarget(skill, target) != SpellAreaSquare || target.Type != "unit" || !squareContains(*target.AreaOrigin, target.Position) {
		return fmt.Errorf("square area must contain its selected center")
	}
	return nil
}

func (e *Engine) isAreaCenterInRange(playerID int, skill *CardInstance, target SpellTarget, pierce bool) bool {
	ps, op := e.State.Players[playerID], e.State.Players[e.targetBoard(playerID, target)]
	for _, source := range e.getAllFieldCards(ps) {
		if !e.hasEffectiveStatus(source, StatusPetrify) && cardHasActiveGlobalSpellRange(source) {
			return true
		}
	}
	for _, source := range e.getAllFieldCards(op) {
		if cardHasShielding(source) && !e.hasEffectiveStatus(source, StatusPetrify) {
			pierce = false
		}
	}
	if pierce {
		return true
	}
	unit := op.Units[target.Position.Col][target.Position.Row]
	if unit != nil && (unit.Statuses["引魔"] > 0 || cardHasTaunt(unit)) {
		return true
	}
	front := e.spellRangeFrontRowAgainst(op, playerID)
	return front < 0 || target.Position.Row <= front
}
