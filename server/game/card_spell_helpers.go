package game

func spellHitAffectedUnitsFromData(ctx *EffectContext) []*CardInstance {
	if ctx == nil {
		return nil
	}
	if ctx.ExtraData != nil {
		if affected, ok := ctx.ExtraData["affected_units"].([]*CardInstance); ok && len(affected) > 0 {
			return affected
		}
	}
	if ctx.Target != nil {
		return []*CardInstance{ctx.Target}
	}
	return nil
}

// Team-wide effects inspect each enemy's own front row. An area may catch a
// hidden unit on that row, but individual selections must skip it.
func (e *Engine) enemyFrontRowUnits(playerID int) []*CardInstance {
	var units []*CardInstance
	for _, seat := range e.enemySeats(playerID) {
		ps := e.State.Players[seat]
		row := e.spellRangeFrontRowAgainst(ps, playerID)
		if row < 0 {
			continue
		}
		for _, col := range ps.Units {
			if unit := col[row]; unit != nil {
				units = append(units, unit)
			}
		}
	}
	return units
}

func (e *Engine) frontRowEnemyCandidates(playerID int) []map[string]any {
	var candidates []map[string]any
	for _, unit := range e.enemyFrontRowUnits(playerID) {
		if !e.hasStealthFromOpponent(playerID, unit) {
			candidates = append(candidates, candidateInfo(unit, "unit", "enemy"))
		}
	}
	return candidates
}

func (e *Engine) selectedFrontRowEnemy(playerID int, id string, candidates []map[string]any) *CardInstance {
	unit := findEnemyCardCandidate(e, playerID, id, candidates)
	if unit == nil || unit.Position == nil || e.hasStealthFromOpponent(playerID, unit) {
		return nil
	}
	if unit.Position.Row != e.spellRangeFrontRowAgainst(e.State.Players[unit.OwnerID], playerID) {
		return nil
	}
	return unit
}

func (e *Engine) enemyUnitsInSpellRange(playerID int) []*CardInstance {
	var units []*CardInstance
	for _, seat := range e.enemySeats(playerID) {
		for col, column := range e.State.Players[seat].Units {
			for row, unit := range column {
				if unit != nil && e.isInSpellRangeOn(playerID, seat, col, row, false) {
					units = append(units, unit)
				}
			}
		}
	}
	return units
}

func (e *Engine) enemyCompanionsInSpellRange(playerID int) []map[string]any {
	if e == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return nil
	}
	return e.enemyUnits(playerID, false, func(unit *CardInstance) bool {
		return unit.Card.IsCompanion() && unit.Position != nil &&
			e.isInSpellRangeOn(playerID, unit.OwnerID, unit.Position.Col, unit.Position.Row, false)
	})
}

func (e *Engine) triggerMagicMothAfterFocusSpellCast(playerID int, skill *CardInstance) {
	if e == nil || skill == nil || skill.Card == nil || !hasCardTag(skill.Card, "聚能") || playerID < 0 || playerID >= len(e.State.Players) {
		return
	}
	ps := e.State.Players[playerID]
	for _, card := range append([]*CardInstance(nil), ps.Deck...) {
		if card == nil || card.Card == nil || card.Card.Number != "1021113" {
			continue
		}
		moth := card
		e.SetPendingAction(playerID, "magic_moth_draw",
			"魔法飞蛾:是否从卡组抽取本卡", []map[string]any{candidateInfo(moth, "deck", "own")}, 0, 1,
			func(selected []string) {
				if len(selected) == 0 {
					return
				}
				for i, current := range ps.Deck {
					if current != moth {
						continue
					}
					ps.Deck = append(ps.Deck[:i], ps.Deck[i+1:]...)
					e.appendCardsToHand(playerID, []*CardInstance{moth})
					e.notifyCardDrawn(playerID, moth)
					e.shuffleDeck(playerID)
					e.emit(GameEvent{Type: "effect_trigger", Player: playerID, Data: map[string]any{
						"effect": "magic_moth_draw",
						"source": cardToInfo(skill),
						"card":   cardToInfo(moth),
					}})
					e.enforceImmediateHandLimitAfterHandGain(playerID)
					return
				}
			})
	}
}

func addSoulMarkerToSpell(skill *CardInstance) {
	if !canReceiveSpellModifier(skill) {
		return
	}
	skill.Statuses[soulMarkerStatus]++
	skill.PowerBonus += 2
}

const coralBellyFirstAttackPower = 3

func (e *Engine) coralBellyReady(card *CardInstance) bool {
	return card != nil && card.Card != nil && card.Card.Number == "4211101" &&
		!e.hasEffectiveStatus(card, StatusPetrify) && card.Statuses[coralBellyFirstSpellAttackUsedStatus] <= 0
}

func (e *Engine) applyCoralBellyFirstSpellAttackBonus(playerID int, skill *CardInstance) {
	if e == nil || skill == nil || !isCombatSpellCard(skill.Card) {
		return
	}
	ps := e.State.Players[playerID]
	if ps == nil {
		return
	}
	for _, card := range e.getAllFieldCards(ps) {
		if !e.coralBellyReady(card) {
			continue
		}
		card.Statuses[coralBellyFirstSpellAttackUsedStatus] = 1
		if !e.acceptsCardEffect(card, skill) {
			continue
		}
		skill.PowerBonus += coralBellyFirstAttackPower
		if skill.masterySource != nil {
			skill.masterySource.PowerBonus += coralBellyFirstAttackPower
		}
		e.emit(GameEvent{Type: "effect_trigger", Player: playerID, Data: map[string]any{
			"source": cardToInfo(card),
			"target": cardToInfo(skill),
			"effect": "first_spell_attack_power_bonus",
			"amount": coralBellyFirstAttackPower,
		}})
		return
	}
}

func selectedSpellTargetFromCandidates(e *Engine, playerID int, skill *CardInstance, instanceID string, candidates []map[string]any) *SpellTarget {
	if e == nil || skill == nil {
		return nil
	}
	return selectedSpellTargetWithPierce(e, playerID, skill, instanceID, candidates, e.skillHasPierce(playerID, skill))
}

func selectedSpellTargetWithPierce(e *Engine, playerID int, skill *CardInstance, instanceID string, candidates []map[string]any, hasPierce bool) *SpellTarget {
	if e == nil || skill == nil || instanceID == "" {
		return nil
	}
	for _, candidate := range candidates {
		id, _ := candidate["instance_id"].(string)
		if id != instanceID {
			continue
		}
		target := SpellTarget{Type: "unit"}
		target.Area, _ = candidate["area"].(SpellArea)
		if origin, ok := candidate["area_origin"].(Position); ok {
			target.AreaOrigin = &origin
		}
		if pos, ok := candidate["position"].(Position); ok {
			target.Position = pos
		} else {
			unit := e.findUnitByInstanceID(instanceID)
			if unit == nil || unit.Position == nil {
				return nil
			}
			target.Position = *unit.Position
		}
		if owner, ok := candidate["target_owner"].(int); ok {
			target.OwnerID = &owner
		} else if e.isTeamGame() {
			if unit := e.findUnitByInstanceID(instanceID); unit != nil {
				owner := unit.OwnerID
				target.OwnerID = &owner
			}
		}
		if err := e.validateSpellTargetWithPierce(playerID, skill, target, hasPierce); err != nil {
			return nil
		}
		return &target
	}
	return nil
}
