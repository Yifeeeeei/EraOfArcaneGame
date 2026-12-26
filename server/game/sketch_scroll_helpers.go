package game

import "fmt"

func (e *Engine) sketchScrollSkillCandidates(playerID int) []map[string]any {
	ps := e.State.Players[playerID]
	return e.friendlySkills(playerID, func(skill *CardInstance) bool {
		cost := e.effectiveSkillUseCost(ps, skill)
		return canUseSkillForPurpose(skill.Card, skillPurposeAttack) &&
			!isSorcerySkill(skill.Card) &&
			e.canPayCostForCardAction(ps, skill, cost, cost, paymentPurposeUse, ActionMessage{})
	})
}

func (e *Engine) resolveSketchScrollSkill(playerID int, skillID string) error {
	ps := e.State.Players[playerID]
	skill := e.findSkill(ps, skillID)
	if skill == nil || skill.Card == nil || !canUseSkillForPurpose(skill.Card, skillPurposeAttack) {
		return fmt.Errorf("invalid sketch scroll skill")
	}
	if isSorcerySkill(skill.Card) {
		return fmt.Errorf("sketch scroll cannot copy sorceries")
	}
	cost := e.effectiveSkillUseCost(ps, skill)
	if !e.canPayCostForCardAction(ps, skill, cost, cost, paymentPurposeUse, ActionMessage{}) {
		return fmt.Errorf("not enough elements")
	}
	targets := e.spellTargetCandidates(playerID, skill)
	filtered := targets[:0]
	for _, candidate := range targets {
		id, _ := candidate["instance_id"].(string)
		if candidate["zone"] == "area" {
			if target := selectedSpellTargetFromCandidates(e, playerID, skill, id, targets); target != nil {
				for _, unit := range e.spellAffectedUnits(e.targetBoard(playerID, *target), skill, *target) {
					if !unit.Card.IsHero() {
						filtered = append(filtered, candidate)
						break
					}
				}
			}
			continue
		}
		unit := e.findUnitByInstanceID(id)
		if unit != nil && unit.Card != nil && !unit.Card.IsHero() {
			filtered = append(filtered, candidate)
		}
	}
	targets = filtered
	if skillNeedsTargetInstance(skill) {
		if len(targets) == 0 {
			return nil
		}
		e.SetPendingActionWithError(playerID, "sketch_scroll_target",
			"选择速写卷轴释放目标", targets, 1, 1,
			nil, false, func(selected []string, _ map[string]any) error {
				if len(selected) == 0 {
					return nil
				}
				target := selectedSpellTargetFromCandidates(e, playerID, skill, firstSelected(selected), targets)
				if target == nil {
					return fmt.Errorf("invalid sketch scroll target")
				}
				return e.castSkillFromSketchScroll(playerID, skill, *target)
			})
		return nil
	}
	return e.castSkillFromSketchScroll(playerID, skill, SpellTarget{Type: "none"})
}

func (e *Engine) spellTargetCandidates(playerID int, skill *CardInstance) []map[string]any {
	return e.spellTargetCandidatesInArea(playerID, skill, "", e.skillHasPierce(playerID, skill))
}

func (e *Engine) spellTargetCandidatesInArea(playerID int, skill *CardInstance, declaredArea SpellArea, hasPierce bool) []map[string]any {
	candidates := make([]map[string]any, 0)
	for _, enemy := range e.enemySeats(playerID) {
		ps := e.State.Players[enemy]
		var emptySquares []map[string]any
		var offered [2][2]bool
		for col := 0; col < 3; col++ {
			for row := 0; row < 3; row++ {
				unit := ps.Units[col][row]
				target := SpellTarget{Type: "unit", Position: Position{Col: col, Row: row}, OwnerID: &enemy, Area: declaredArea}
				area := e.spellAreaForTarget(skill, target)
				if unit == nil && area == SpellAreaSingle && e.destructibleTerrainAt(enemy, target.Position) == nil {
					continue
				}
				if err := e.validateSpellTargetWithPierce(playerID, skill, target, hasPierce); err != nil {
					continue
				}
				if unit == nil && area == SpellAreaSquare {
					// Retargeting can go straight to defense, without a second
					// area prompt. Preserve an in-range center for each square.
					for _, square := range e.occupiedSquares(enemy, skill, target) {
						pos := *square.AreaOrigin
						if offered[pos.Col][pos.Row] {
							continue
						}
						offered[pos.Col][pos.Row] = true
						emptySquares = append(emptySquares, map[string]any{
							"instance_id": fmt.Sprintf("square:%d:%d:%d", enemy, pos.Col, pos.Row),
							"name":        fmt.Sprintf("%s · %d–%d列 · %d–%d排方阵", ps.PlayerName, pos.Col+1, pos.Col+2, pos.Row+1, pos.Row+2),
							"zone":        "area", "side": "enemy", "target_owner": enemy,
							"position": target.Position, "area_origin": pos,
						})
					}
					continue
				}
				if unit == nil {
					kind := string(area)
					switch area {
					case SpellAreaSplashCross:
						kind = "splash"
					case SpellAreaSingle:
						kind = "terrain"
					}
					candidates = append(candidates, map[string]any{
						"instance_id": fmt.Sprintf("%s:%d:%d:%d", kind, enemy, col, row),
						"name":        fmt.Sprintf("%s · 第%d列第%d排", ps.PlayerName, col+1, row+1),
						"zone":        "area", "side": "enemy", "target_owner": enemy, "position": target.Position,
					})
					continue
				}
				candidate := candidateInfo(unit, "unit", "enemy")
				candidate["target_owner"] = enemy
				candidates = append(candidates, candidate)
			}
		}
		candidates = append(candidates, emptySquares...)
	}
	if declaredArea != "" {
		for _, candidate := range candidates {
			candidate["area"] = declaredArea
		}
	}
	return candidates
}

func (e *Engine) castSkillFromSketchScroll(playerID int, skill *CardInstance, target SpellTarget) error {
	if handled, err := e.chooseEffectSpellSquare(playerID, skill, target, func(chosen SpellTarget) error {
		return e.castSkillFromSketchScroll(playerID, skill, chosen)
	}); handled {
		return err
	}
	ps := e.State.Players[playerID]
	costs := e.skillUseCostOptions(ps, skill, skillPurposeAttack, nil, 0)
	if len(costs) > 1 {
		e.setPendingPayment(playerID, "sketch_scroll_payment", "选择速写卷轴所释放法术的支付元素",
			[]map[string]any{{"instance_id": skill.InstanceID, "name": skill.Card.Name, "zone": "skill"}}, 1, 1, costs, false, nil,
			func(_ []string, data map[string]any) error {
				action := ActionMessage{Data: data}
				return e.payAndCastSketchSpell(playerID, skill, target, costs.choose(e, ps, skill, paymentPurposeUse, action), action)
			})
		return nil
	}
	return e.payAndCastSketchSpell(playerID, skill, target, costs[0], ActionMessage{})
}

func (e *Engine) payAndCastSketchSpell(playerID int, skill *CardInstance, target SpellTarget, cost map[string]int, action ActionMessage) error {
	ps := e.State.Players[playerID]
	if !e.payCostForCardAction(ps, skill, cost, cost, paymentPurposeUse, action) {
		return fmt.Errorf("not enough elements")
	}
	e.applySkillUseCooldownModifiers(ps, skill)
	e.consumeNextSkillUseModifiers(ps, skill)
	// Sketch Scroll casts without consuming the skill, so it gains no use mastery.
	e.notifySkillUseCommitted(playerID, skill)
	e.applyCoralBellyFirstSpellAttackBonus(playerID, skill)
	totalPower, powerSources, powerBonuses := e.commitAttackSpellPower(playerID, skill, nil, target)
	isSorcery := isSorcerySkill(skill.Card)
	spellCastData := map[string]any{
		"cast_player": playerID,
		"attacker":    playerID,
		"skill":       cardToInfo(skill),
		"target":      target,
		"power":       totalPower,
		"boost_count": 0,
		"is_sorcery":  isSorcery,
		"via":         "sketch_scroll",
	}
	e.recordSpellAttack(playerID, skill)
	e.emit(GameEvent{Type: "spell_cast", Player: -1, Data: spellCastData})
	e.triggerEffects(TriggerOnSpellCast, skill, nil, spellCastData)
	if isSorcery {
		resolveSorcery := func() {
			e.resolveSpellHit(playerID, skill, target, nil, nil)
		}
		if e.triggerSpellCastFieldEffectsWithContinuation(playerID, skill, spellCastData, resolveSorcery) {
			return nil
		}
		resolveSorcery()
		return nil
	}
	e.State.PendingSpell = &SpellCast{
		AttackerID:         playerID,
		Skill:              skill,
		Target:             target,
		TotalPower:         totalPower,
		PowerSources:       powerSources,
		attackPowerBonuses: powerBonuses,
		BoostSkills:        nil,
	}
	e.capturePriorSpellCasts(e.State.PendingSpell)
	openDefenseWindow := func() {
		if e.State.PendingSpell == nil {
			return
		}
		e.openDefenseWindow()
	}
	if e.triggerSpellCastFieldEffectsWithContinuation(playerID, skill, spellCastData, openDefenseWindow) {
		e.State.ResumePhase = PhaseDefenseWindow
		return nil
	}
	openDefenseWindow()
	return nil
}
