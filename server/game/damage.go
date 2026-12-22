package game

import "fmt"

// Some auras protect the unit while still letting the player's shield absorb
// eligible attacks. Other prevention effects retain their normal priority.
type ShieldFirstDamagePrevention interface {
	FieldDamagePreventionBehavior
	AbsorbsWithPlayerShield() bool
}

// dealDamage deals damage to a card instance
func (e *Engine) dealDamage(target *CardInstance, amount int, ownerID int) {
	e.ApplyDamage(DamageRequest{Target: target, Amount: amount})
}

func (e *Engine) fieldDamagePreventionSource(target *CardInstance, ownerID int, damageData map[string]any) *CardInstance {
	if target == nil || ownerID < 0 || ownerID >= len(e.State.Players) {
		return nil
	}
	ps := e.State.Players[ownerID]
	for _, source := range e.getAllFieldCards(ps) {
		if source == nil || source.Card == nil || source == target {
			continue
		}
		behavior, ok := globalRegistry.GetBehavior(source.Card.Number).(FieldDamagePreventionBehavior)
		if !ok || !behavior.HasActiveFieldDamagePrevention(source) {
			continue
		}
		ctx := &EffectContext{
			Engine:     e,
			Source:     source,
			Target:     target,
			PlayerID:   ownerID,
			OpponentID: e.opponentID(ownerID),
			ExtraData:  damageData,
		}
		if behavior.PreventsFieldDamage(ctx) {
			return source
		}
	}
	return nil
}

// IncomingDamageHero may respond to an enemy hit before shield or immunity.
// An area hit opens one window per affected player, then applies its shared
// shield and deals all remaining damage in the same resolution step.
type IncomingDamageHero interface {
	HasActiveIncomingDamage(*CardInstance) bool
	OnIncomingDamage(*EffectContext, int)
}

func (e *Engine) withIncomingDamageWindow(targets []*CardInstance, amount int, data map[string]any, apply func()) {
	attacker := intFromData(data, "attacker", -1)
	var steps []func()
	offered := make([]bool, len(e.State.Players))
	for _, target := range targets {
		if target == nil || !e.isEnemy(attacker, target.OwnerID) || !e.liveSeat(target.OwnerID) || offered[target.OwnerID] {
			continue
		}
		owner := target.OwnerID
		offered[owner] = true
		hero := e.State.Players[owner].Hero
		if hero == nil || hero.Card == nil || hero.CurrentLife <= 0 {
			continue
		}
		h, ok := cardBehavior(hero).(IncomingDamageHero)
		if !ok || !h.HasActiveIncomingDamage(hero) || e.hasEffectiveStatus(hero, StatusPetrify) {
			continue
		}
		// A previous hit's prevention choice may remove this recipient while
		// damage waits. Track the field visit, not its cell, reusable ID or HP:
		// a unit pending simultaneous death still occupies its grid.
		if len(targets) == 1 {
			visit, commit := fieldVisit(target), apply
			apply = func() {
				if target.fieldLife == visit && e.unitInOwnerGrid(target, owner) {
					commit()
				}
			}
		}
		// Allocated effects submit one request per recipient in the same
		// callback. Join the open choice so declining covers the whole batch.
		if p := e.State.PendingAction; len(targets) == 1 && p != nil && p.PlayerID == owner && p.incomingDamage != nil {
			first := p.incomingDamage
			source, _ := data["source_card"].(*CardInstance)
			if first.Target != target && first.SourcePlayer == attacker && first.Source == source && first.Kind == data["damage_source"] {
				e.continueAfterPendingAction(apply)
				return
			}
		}
		steps = append(steps, func() {
			// Another damage event may have offered this same ultimate first.
			if !h.HasActiveIncomingDamage(hero) || e.hasEffectiveStatus(hero, StatusPetrify) {
				return
			}
			before := e.effectSource
			e.effectSource = fieldVisit(hero)
			defer func() { e.effectSource = before }()
			ctx := &EffectContext{Engine: e, Source: hero, PlayerID: owner, OpponentID: attacker, Target: target, ExtraData: data}
			h.OnIncomingDamage(ctx, amount)
			if p := e.State.PendingAction; p != nil {
				event := damageEventFromContext(ctx)
				event.Amount = amount
				p.incomingDamage = &event
			}
		})
	}
	if len(steps) == 0 {
		apply()
		return
	}
	e.runResolution("incoming damage", append(steps, apply)...)
}

func (e *Engine) resolveDamage(target *CardInstance, amount int, ownerID int, extraData map[string]any) {
	if target == nil || target.Card == nil || amount <= 0 {
		return
	}
	e.withIncomingDamageWindow([]*CardInstance{target}, amount, extraData, func() {
		e.reduceAndCommitDamage(target, amount, ownerID, extraData)
	})
}

func (e *Engine) reduceAndCommitDamage(target *CardInstance, amount int, ownerID int, extraData map[string]any) {
	if target == nil || target.Card == nil || amount <= 0 {
		return
	}
	damageData := map[string]any{
		"damage": amount,
	}
	for key, value := range extraData {
		damageData[key] = value
	}
	if e.temporaryDamageAndNegativeImmunityActive(target) || target.Statuses[scatterAwayUntilPlayerStartStatus] > 0 ||
		(damageData["damage_source"] == "spell" && e.companionSpellDamageImmune(target)) {
		e.emit(GameEvent{
			Type:   "damage_prevented",
			Player: -1,
			Data: map[string]any{
				"target": cardToInfo(target),
				"amount": amount,
				"reason": "temporary_immunity",
			},
		})
		return
	}
	if behavior, ok := globalRegistry.GetBehavior(target.Card.Number).(DamagePreventionBehavior); ok && behavior.HasActiveDamagePrevention(target) {
		ctx := &EffectContext{
			Engine:     e,
			Source:     target,
			Target:     target,
			PlayerID:   ownerID,
			OpponentID: e.opponentID(ownerID),
			ExtraData:  damageData,
		}
		if behavior.PreventsDamage(ctx) {
			e.emit(GameEvent{
				Type:   "damage_prevented",
				Player: -1,
				Data: map[string]any{
					"target": cardToInfo(target),
					"amount": amount,
				},
			})
			return
		}
	}
	if source := e.fieldDamagePreventionSource(target, ownerID, damageData); source != nil {
		// The aura was active at impact. Breaking the shield does not expose
		// this hit's overflow. Only the remainder is prevented by the aura.
		if aura, ok := cardBehavior(source).(ShieldFirstDamagePrevention); ok && aura.AbsorbsWithPlayerShield() {
			amount = e.applyPlayerShieldDamage(target, amount, damageData)
			if amount <= 0 {
				return
			}
		}
		e.emit(GameEvent{
			Type:   "damage_prevented",
			Player: -1,
			Data: map[string]any{
				"source": cardToInfo(source),
				"target": cardToInfo(target),
				"amount": amount,
				"reason": "field_prevention",
			},
		})
		return
	}

	amount = e.adjustedDamage(damageEventFromContext(&EffectContext{Source: target, Target: target, ExtraData: damageData}))
	damageData["damage"] = amount
	if amount <= 0 {
		return
	}

	if target.Statuses[sturdyScrollShieldStatus] > 0 && target.Statuses[sturdyScrollShieldUntilStatus] >= e.State.TurnNumber {
		prevented := min(amount, target.Statuses[sturdyScrollShieldStatus])
		target.Statuses[sturdyScrollShieldStatus] -= prevented
		if target.Statuses[sturdyScrollShieldStatus] <= 0 {
			delete(target.Statuses, sturdyScrollShieldStatus)
			delete(target.Statuses, sturdyScrollShieldUntilStatus)
		}
		amount -= prevented
		e.emit(GameEvent{
			Type:   "damage_prevented",
			Player: -1,
			Data: map[string]any{
				"target": cardToInfo(target),
				"amount": prevented,
				"reason": "sturdy_scroll",
			},
		})
		if amount <= 0 {
			return
		}
	}

	amount = e.applyPlayerShieldDamage(target, amount, damageData)
	if amount <= 0 {
		return
	}
	modifierPlan := e.planDamageModifiers(target, amount, ownerID, damageData)
	amount = modifierPlan.Amount
	modifierPlan.commit()
	if amount <= 0 {
		return
	}
	protected := e.lightShelterActive(target)
	if (protected || target.Statuses["防止致命"] > 0 && target.Statuses[lightShelterUntilStatus] == 0) && target.CurrentLife-amount <= 0 {
		if !protected {
			target.Statuses["防止致命"]--
			if target.Statuses["防止致命"] <= 0 {
				delete(target.Statuses, "防止致命")
			}
		}
		e.emit(GameEvent{
			Type:   "damage_prevented",
			Player: -1,
			Data: map[string]any{
				"target": cardToInfo(target),
				"amount": damageData["damage"],
				"reason": "prevent_lethal",
			},
		})
		return
	}

	damageData["damage"] = amount
	commit := func() { e.commitDamage(target, amount, ownerID, damageData, extraData) }
	continueAfterCounters := func() {
		if !e.promptLethalSacrificePrevention(target, amount, ownerID, damageData, commit) {
			commit()
		}
	}
	if !e.promptDamagePreventionCounters(target, amount, ownerID, damageData, continueAfterCounters) {
		continueAfterCounters()
	}
}

func (e *Engine) commitDamage(target *CardInstance, amount int, ownerID int, damageData, extraData map[string]any) {
	// Snapshot before any observer runs. A later trigger can see a healed,
	// removed or revived target. Overkill is damage but not extra life lost.
	lifeLost := min(amount, max(0, target.CurrentLife))
	target.CurrentLife -= amount
	target.DamageTakenThisTurn += amount
	if ownerID >= 0 && ownerID < len(e.State.Players) {
		e.State.Players[ownerID].friendlyUnitDamageThisTurn += amount
	}
	if target.Card != nil && target.Card.IsHero() && ownerID >= 0 && ownerID < len(e.State.Players) {
		e.State.Players[ownerID].HeroDamageTakenThisTurn += amount
	}
	if actualDamage, ok := damageData["actual_damage_by_instance"].(map[string]int); ok && target.InstanceID != "" {
		actualDamage[target.InstanceID] += amount
	}
	if actualFriendlyDamage, ok := damageData["actual_friendly_damage_by_instance"].(map[string]int); ok && target.InstanceID != "" {
		if attacker, ok := damageData["attacker"].(int); ok && attacker == ownerID {
			actualFriendlyDamage[target.InstanceID] += amount
		}
	}
	if target.Card != nil && target.Card.IsCompanion() && ownerID >= 0 && ownerID < len(e.State.Players) {
		e.State.Players[ownerID].FriendlyUnitDamagedThisTurn = true
	}

	e.emit(GameEvent{
		Type:   "damage",
		Player: -1,
		Data: map[string]any{
			"target":    cardToInfo(target),
			"amount":    amount,
			"remaining": target.CurrentLife,
		},
	})

	damageData["damage"] = amount
	damageData["life_lost"] = lifeLost
	damageData["damage_taken_this_turn"] = target.DamageTakenThisTurn

	// Trigger 受伤 effects
	fieldDamageData := map[string]any{
		"damaged_player": ownerID,
		"damage":         amount,
		"life_lost":      lifeLost,
	}
	for key, value := range extraData {
		fieldDamageData[key] = value
	}
	e.triggerWithFields(TriggerOnDamaged, ownerID, target, nil, damageData, fieldDamageData)
	for _, ally := range e.teamSeats(ownerID) {
		e.triggerHiddenFriendlyDamaged(ally, target, fieldDamageData)
	}
	e.promptPainScreamWeakenAfterFriendlyDamage(ownerID, target, amount)

	if target.CurrentLife <= 0 {
		if attacker, ok := damageData["attacker"].(int); ok {
			target.Statuses["lethal_source_player"] = attacker + 1
		} else {
			delete(target.Statuses, "lethal_source_player")
		}
		e.queueDeathWithData(target, ownerID, extraData)
		if e.resolutionDepth == 0 && !e.resolvingDeaths {
			e.resolvePendingDeaths()
		}
	}
}

func (e *Engine) promptLethalSacrificePrevention(target *CardInstance, amount int, ownerID int, damageData map[string]any, afterDecline func()) bool {
	if e == nil || target == nil || amount <= 0 || target.CurrentLife-amount > 0 {
		return false
	}
	ps := e.State.Players[ownerID]
	if ps == nil {
		return false
	}
	candidates := make([]map[string]any, 0)
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			unit := ps.Units[col][row]
			if unit == nil || unit == target || !e.canPreventLethalBySacrifice(unit, target, amount, damageData) {
				continue
			}
			candidates = append(candidates, candidateInfo(unit, "unit", "own"))
		}
	}
	if len(candidates) == 0 {
		return false
	}
	prompt := fmt.Sprintf("是否献祭1个伙伴，防止%s受到的%d点伤害", target.Card.Name, amount)
	context := map[string]any{"target_id": target.InstanceID}
	e.SetPendingActionWithErrorAndContext(ownerID, "prevent_lethal_sacrifice", prompt, candidates, 0, 1, nil, false, context, func(selected []string, _ map[string]any) error {
		dolphin := selectedUnitFromCandidates(e, selected, candidates)
		if dolphin == nil || dolphin.OwnerID != ownerID || dolphin == target || !e.canPreventLethalBySacrifice(dolphin, target, amount, damageData) {
			afterDecline()
			return nil
		}
		e.destroyUnitWithCause(dolphin, ownerID, DeathCauseSacrifice)
		e.emit(GameEvent{
			Type:   "damage_prevented",
			Player: -1,
			Data: map[string]any{
				"source": cardToInfo(dolphin),
				"target": cardToInfo(target),
				"amount": amount,
				"reason": "sacrifice_prevention",
			},
		})
		return nil
	})
	return true
}

func (e *Engine) promptDamagePreventionCounters(target *CardInstance, amount int, ownerID int, damageData map[string]any, afterDecline func()) bool {
	if e == nil || target == nil || amount <= 0 || target.CurrentLife-amount > 0 {
		return false
	}
	if ownerID < 0 || ownerID >= len(e.State.Players) {
		return false
	}
	prevented := false
	counterData := map[string]any{
		"damaged_player": ownerID,
		"damage":         amount,
		"prevent_damage": &prevented,
	}
	for key, value := range damageData {
		counterData[key] = value
	}
	if e.promptCounterTrapQueue(e.eligibleCounterTraps(ownerID, TriggerBeforeDamage, target, counterData), TriggerBeforeDamage, target, counterData, func() {
		if prevented {
			return
		}
		afterDecline()
	}) {
		return true
	}
	return false
}

func (e *Engine) triggerHiddenFriendlyDamaged(playerID int, target *CardInstance, extraData map[string]any) {
	ps := e.State.Players[playerID]
	hidden := append([]*CardInstance{}, ps.Hand...)
	hidden = append(hidden, ps.Deck...)
	seenGroups := map[string]bool{}
	for _, card := range hidden {
		if card == nil || card.Card == nil {
			continue
		}
		behavior, ok := globalRegistry.GetBehavior(card.Card.Number).(OnFriendlyDamagedFromHiddenBehavior)
		if !ok || !behavior.HasActiveFriendlyDamagedFromHidden(card) {
			continue
		}
		ctx := &EffectContext{
			Engine:     e,
			Source:     card,
			Target:     target,
			PlayerID:   playerID,
			OpponentID: e.opponentID(playerID),
			ExtraData:  extraData,
		}
		if group, ok := behavior.(HiddenDamageGroupBehavior); ok {
			key := group.HiddenDamageGroup(card)
			if key != "" {
				if seenGroups[key] {
					continue
				}
				seenGroups[key] = true
			}
		}
		_ = behavior.OnFriendlyDamagedFromHidden(ctx, damageEventFromContext(ctx))
	}
}
