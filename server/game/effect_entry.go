package game

import (
	"fmt"
	"slices"
	"strings"

	"eraofarcane/model"
)

// An effect may waive the elemental entry cost without waiving devour.
// Keep both the source and the incoming card in place until the last choice.
// A reserved card pays a separate cost (sacrifice, exile) and cannot pay twice.
type effectEntry struct {
	player   int
	card     *CardInstance
	reserved *CardInstance
	center   *Position
	fixed    *Position
}

func (entry effectEntry) accepts(pos Position) bool {
	if !pos.Valid() || entry.fixed != nil && pos != *entry.fixed {
		return false
	}
	return entry.center == nil || abs(pos.Col-entry.center.Col)+abs(pos.Row-entry.center.Row) == 1
}

func (entry effectEntry) canPlace(e *Engine, pos Position, materials []*CardInstance) bool {
	if !entry.accepts(pos) {
		return false
	}
	occupant := e.State.Players[entry.player].Units[pos.Col][pos.Row]
	return occupant == nil || occupant == entry.reserved || slices.Contains(materials, occupant)
}

func (entry effectEntry) hasPosition(e *Engine, materials []*CardInstance) bool {
	for col, cells := range e.State.Players[entry.player].Units {
		for row := range cells {
			if entry.canPlace(e, Position{Col: col, Row: row}, materials) {
				return true
			}
		}
	}
	return false
}

func (entry effectEntry) positions(e *Engine, materials []*CardInstance) []map[string]any {
	ps := e.State.Players[entry.player]
	var result []map[string]any
	for col, cells := range ps.Units {
		for row := range cells {
			pos := Position{Col: col, Row: row}
			if !entry.canPlace(e, pos, materials) {
				continue
			}
			result = append(result, map[string]any{
				"instance_id": positionSelectionID(pos), "name": fmt.Sprintf("位置 (%d,%d)", col, row),
				"zone": "unit_position", "side": "own", "owner": entry.player, "position": pos,
			})
		}
	}
	return result
}

// Every numeric condition is a lower bound. A material can contribute to
// several requirements, but it is always discarded as a whole card.
func (entry effectEntry) options(e *Engine) (choices []map[string]any, needsSpace, ok bool) {
	if !e.liveSeat(entry.player) || entry.card == nil || entry.card.Card == nil || !entry.card.Card.IsCompanion() {
		return nil, false, false
	}
	needsSpace = !entry.hasPosition(e, nil)
	req, count := summonDevourRequirement(entry.card), summonDevourCardRequirement(entry.card)
	if len(req) == 0 && count.Count == 0 {
		return nil, needsSpace, !needsSpace
	}
	total := map[string]int{}
	space := !needsSpace
	for _, target := range e.getAllFieldCards(e.State.Players[entry.player]) {
		if target == entry.reserved {
			continue
		}
		amounts, valid := e.devourContribution(target, entry.card, req, count)
		if !valid {
			continue
		}
		opens := target.Position != nil && entry.accepts(*target.Position)
		if needsSpace && count.Count == 1 && !opens {
			continue
		}
		space = space || opens
		zone := "equipment"
		if target.Card.IsCompanion() {
			zone = "unit"
		} else if target.Card.IsSkill() {
			zone = "skill"
		}
		info := candidateInfo(target, zone, "own")
		info["entry_opens_position"] = opens
		info["devour_contribution"] = amounts
		choices = append(choices, info)
		for key, n := range amounts {
			total[key] += n
		}
	}
	for key, n := range req {
		if total[key] < n {
			return nil, needsSpace, false
		}
	}
	return choices, needsSpace, space && len(choices) >= count.Count
}

func (e *Engine) canEffectEntry(playerID int, card, reserved *CardInstance, center *Position) bool {
	_, _, ok := (effectEntry{player: playerID, card: card, reserved: reserved, center: center}).options(e)
	return ok
}

func (entry effectEntry) chooseMaterials(e *Engine, next func([]*CardInstance) error) bool {
	choices, needsSpace, ok := entry.options(e)
	if !ok {
		return false
	}
	if len(choices) == 0 {
		return next(nil) == nil
	}
	req, count := summonDevourRequirement(entry.card), summonDevourCardRequirement(entry.card)
	minimum, maximum := 1, len(choices)
	var parts []string
	if count.Count > 0 {
		minimum, maximum = count.Count, count.Count
		parts = append(parts, fmt.Sprintf("%d 个%s属性伙伴", count.Count, count.Category))
	}
	for _, key := range append(slices.Clone(model.AllElements), DevourLife) {
		if req[key] > 0 {
			label := key + "负载"
			if key == DevourLife {
				label = "当前生命"
			}
			parts = append(parts, fmt.Sprintf("至少 %d 点%s", req[key], label))
		}
	}
	if needsSpace {
		parts = append(parts, "须腾出合法位置")
	}
	context := map[string]any{"source": cardToInfo(entry.card), "devour_requirement": req, "entry_needs_position": needsSpace}
	prompt := entry.card.Card.Name + " · 入场前吞噬" + strings.Join(parts, "，")
	return e.setPendingActionWithOptions(entry.player, "entry_devour", prompt, choices, minimum, maximum, nil, false,
		nil, nil, func(ids []string, _ map[string]any) error {
			materials, err := e.validateEntryDevour(entry.player, entry.card, ids)
			if err != nil || slices.Contains(materials, entry.reserved) {
				return fmt.Errorf("所选材料不满足吞噬条件")
			}
			if !entry.hasPosition(e, materials) {
				return fmt.Errorf("吞噬后没有合法位置")
			}
			return next(materials)
		}, context, nil) != nil
}

func (e *Engine) chooseEffectEntry(playerID int, card, reserved *CardInstance, center *Position, positionType, prompt string, commit func(Position, []*CardInstance) error) bool {
	return e.choosePaidEffectEntry(playerID, card, reserved, center, positionType, prompt, nil, nil,
		func(pos Position, materials []*CardInstance, _ map[string]any) error { return commit(pos, materials) })
}

func (e *Engine) choosePaidEffectEntry(playerID int, card, reserved *CardInstance, center *Position, positionType, prompt string, cost map[string]int, context map[string]any, commit func(Position, []*CardInstance, map[string]any) error) bool {
	entry := effectEntry{player: playerID, card: card, reserved: reserved, center: center}
	return entry.chooseMaterials(e, func(materials []*CardInstance) error {
		ids := make([]string, len(materials))
		for i, target := range materials {
			ids[i] = target.InstanceID
		}
		e.SetPendingActionWithErrorAndContext(playerID, positionType, prompt, entry.positions(e, materials), 1, 1, cost, false, context,
			func(selected []string, data map[string]any) error {
				pos, ok := positionFromSelectionID(firstSelected(selected))
				if !ok {
					return fmt.Errorf("入场位置不合法")
				}
				verified, err := e.validateEntryDevour(playerID, card, ids)
				if err != nil || !slices.Equal(materials, verified) {
					return fmt.Errorf("吞噬材料已变化")
				}
				if !entry.canPlace(e, pos, verified) {
					return fmt.Errorf("入场位置已被占用")
				}
				return commit(pos, verified, data)
			})
		return nil
	})
}

func (e *Engine) chooseDevourForPosition(playerID int, card *CardInstance, pos Position, commit func([]*CardInstance) error) bool {
	return (effectEntry{player: playerID, card: card, fixed: &pos}).chooseMaterials(e, commit)
}
