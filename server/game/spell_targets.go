package game

import "slices"

func (e *Engine) spellHitTargetUnit(defenderID int, target SpellTarget, units []*CardInstance) *CardInstance {
	if len(units) > 0 {
		return units[0]
	}
	if target.Type == "hero" {
		return e.State.Players[defenderID].Hero
	}
	return nil
}

// Only explicit extra areas expand. Ordinary extra targets remain single
// even when the main spell has an area of effect.
func (e *Engine) extraHitCells(attacker int, skill *CardInstance, main SpellTarget, extras []SpellTarget) []SpellTarget {
	var cells []SpellTarget
	for _, extra := range e.spellTargetsOnBoard(attacker, main, extras) {
		if extra.Area != SpellAreaSplashCross {
			cells = append(cells, extra)
			continue
		}
		for _, pos := range e.spellAffectedPositions(e.targetBoard(attacker, extra), skill, extra) {
			cell := extra
			cell.Position = pos
			cells = append(cells, cell)
		}
	}
	return cells
}

// Repeated targets of a spell with this rule are distinct hits even away from the center.
func repeatAdditionalTargets(skill *CardInstance) bool {
	if skill == nil || skill.Card == nil {
		return false
	}
	b, ok := cardBehavior(skill).(interface{ RepeatAdditionalTargets() bool })
	return ok && b.RepeatAdditionalTargets()
}

func (e *Engine) spellHitUnits(attackerID, defenderID int, skill *CardInstance, target SpellTarget, extraTargets []SpellTarget) []*CardInstance {
	units := e.spellAffectedUnits(defenderID, skill, target)
	for _, extra := range e.extraHitCells(attackerID, skill, target, extraTargets) {
		unit := e.spellTargetUnitForCaster(attackerID, extra)
		if unit == nil {
			continue
		}
		// Each splash is a separate hit even on an already covered unit.
		if repeatAdditionalTargets(skill) || extra.Area == SpellAreaSplashCross || (target.Type == "unit" && extra.Position == target.Position) || !slices.Contains(units, unit) {
			units = append(units, unit)
		}
	}
	return units
}

// spellAffectedPositions is the shared geometry for legality, damage, terrain
// and the defense preview. Empty positions are part of an area, too.
func (e *Engine) spellAffectedPositions(owner int, skill *CardInstance, target SpellTarget) []Position {
	if target.Type != "unit" || !target.Position.Valid() || !e.liveSeat(owner) {
		return nil
	}
	board := e.State.Players[owner]
	if target.lockedUnit != nil && board.Units[target.Position.Col][target.Position.Row] != target.lockedUnit {
		return nil
	}
	if affected, ok := e.customSpellAffectedUnits(owner, skill, target); ok {
		positions := make([]Position, 0, len(affected))
		for _, unit := range affected {
			if unit != nil && unit.OwnerID == owner && unit.Position != nil && unit.Position.Valid() {
				positions = append(positions, *unit.Position)
			}
		}
		return positions
	}
	positions := make([]Position, 0, 9)
	add := func(col, row int) {
		if validGridPosition(col, row) {
			positions = append(positions, Position{Col: col, Row: row})
		}
	}
	switch e.spellAreaForTarget(skill, target) {
	case SpellAreaSquare:
		origin := squareAreaOrigin(target)
		if !squareContains(origin, target.Position) {
			return nil
		}
		for col := origin.Col; col <= origin.Col+1; col++ {
			for row := origin.Row; row <= origin.Row+1; row++ {
				add(col, row)
			}
		}
	case SpellAreaAll:
		for col := 0; col < 3; col++ {
			for row := 0; row < 3; row++ {
				add(col, row)
			}
		}
	case SpellAreaColumn:
		for row := 0; row < 3; row++ {
			add(target.Position.Col, row)
		}
	case SpellAreaFrontRow:
		if row := board.GetFrontRow(); row >= 0 {
			for col := 0; col < 3; col++ {
				add(col, row)
			}
		}
	case SpellAreaSplashCross:
		col, row := target.Position.Col, target.Position.Row
		add(col, row)
		add(col-1, row)
		add(col+1, row)
		add(col, row-1)
		add(col, row+1)
	default:
		add(target.Position.Col, target.Position.Row)
	}
	return positions
}

func (e *Engine) spellAffectedUnits(owner int, skill *CardInstance, target SpellTarget) []*CardInstance {
	positions := e.spellAffectedPositions(owner, skill, target)
	units := make([]*CardInstance, 0, len(positions))
	for _, pos := range positions {
		if unit := e.State.Players[owner].Units[pos.Col][pos.Row]; unit != nil {
			units = append(units, unit)
		}
	}
	return units
}

func (e *Engine) spellAreaHasTargets(owner int, skill *CardInstance, target SpellTarget) bool {
	for _, pos := range e.spellAffectedPositions(owner, skill, target) {
		if e.State.Players[owner].Units[pos.Col][pos.Row] != nil || (isCombatSpellCard(skill.Card) && e.destructibleTerrainAt(owner, pos) != nil) {
			return true
		}
	}
	return false
}

func (e *Engine) nextAreaOverride(skill *CardInstance) SpellArea {
	if skill == nil || skill.Card == nil || !isCombatSpellCard(skill.Card) || !e.liveSeat(skill.OwnerID) {
		return ""
	}
	mods := e.State.Players[skill.OwnerID].TempModifiers
	for i := len(mods) - 1; i >= 0; i-- {
		m := mods[i]
		if m.AreaOverride != "" && m.RemainingUses > 0 && m.matchesSpellInstance(skill) {
			return m.AreaOverride
		}
	}
	return ""
}

func (e *Engine) effectiveSpellArea(skill *CardInstance) SpellArea {
	if override := e.nextAreaOverride(skill); override != "" {
		return override
	}
	area := spellArea(skill)
	if skill == nil || skill.Card == nil || skill.OwnerID < 0 || skill.OwnerID >= len(e.State.Players) {
		return area
	}
	ps := e.State.Players[skill.OwnerID]
	ctx := &EffectContext{
		Engine:     e,
		Source:     skill,
		PlayerID:   skill.OwnerID,
		OpponentID: e.opponentID(skill.OwnerID),
	}
	for _, fieldCard := range e.spellModifierSources(ps, skill) {
		if fieldCard == nil || fieldCard.Card == nil || e.hasEffectiveStatus(fieldCard, StatusPetrify) {
			continue
		}
		behavior := globalRegistry.GetBehavior(fieldCard.Card.Number)
		if modifier, ok := behavior.(SpellAreaModifier); ok && modifier.HasActiveSpellAreaModifier(fieldCard) {
			ctx.Target = fieldCard
			modifier.ModifySpellArea(ctx, &area)
		}
	}
	return area
}

func (e *Engine) applyGenericSpellEffects(attackerID int, defenderID int, skill *CardInstance, targets []*CardInstance, target SpellTarget, boosts ...*CardInstance) {
	e.applyGenericElementGain(attackerID, skill)
	for _, unit := range targets {
		e.applyExplicitSpellHitStatuses(skill, unit, boosts...)
	}
}
