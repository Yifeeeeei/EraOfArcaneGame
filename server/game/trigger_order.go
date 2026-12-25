package game

import (
	"fmt"
	"log"
)

// Only public effects participate in a permutation. A face-down reaction
// remains a separate decision for its owner, even when both sides can react.
type orderedTrigger struct {
	source  *CardInstance
	label   string
	run     func()
	private bool
}

type triggerBatch struct {
	spell *SpellCast
	later []func()
}

func (e *Engine) SetManualTriggerOrder(playerID int, manual bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if playerID >= 0 && playerID < len(e.manualOrder) {
		e.manualOrder[playerID] = manual
	}
}

func (e *Engine) manualTriggerOrder() bool {
	if e.State == nil || e.isTeamGame() || e.tutorial != nil || e.State.Phase == PhaseGameOver ||
		e.State.Phase == PhaseMulligan || e.State.Phase == PhaseWaitingPlayers {
		return false
	}
	seat := e.State.CurrentTurn
	return seat >= 0 && seat < len(e.manualOrder) && (e.manualOrder[seat] || e.triggerBatch != nil)
}

// Keep the group alive through target choices and spells. Triggers it creates
// wait behind all of its siblings. Different events never share a permutation.
func (e *Engine) runTriggerGroup(label string, entries []orderedTrigger) {
	e.orderTriggerSteps(label, entries, false)
}

// A prayer is a complete turn-start step. Its own draw, damage and death
// checks must finish before the next prayer may heal a surviving hero.
// Follow-up steps belong to the event, even when its group has to wait
// behind siblings and has not opened a choice yet.
func (e *Engine) orderTriggerSteps(label string, entries []orderedTrigger, separateSteps bool, after ...func()) {
	if e.State.Phase == PhaseGameOver {
		return
	}
	// A triggered spell must go through its own cast, defense and before-hit
	// windows while the outer group waits for that spell to finish.
	parent := e.triggerBatch
	if len(entries) > 0 && parent != nil && parent.spell == e.State.PendingSpell {
		parent.later = append(parent.later, func() { e.orderTriggerSteps(label, entries, separateSteps, after...) })
		return
	}
	// A group may be produced while an earlier, unrelated choice is open.
	if len(entries) > 0 && e.State.PendingAction != nil {
		e.continueAfterPendingAction(func() { e.orderTriggerSteps(label, entries, separateSteps, after...) })
		return
	}
	var visible, private []orderedTrigger
	for _, entry := range entries {
		if entry.run == nil {
			continue
		}
		if entry.private || entry.source == nil || entry.source.IsSetCounter {
			private = append(private, entry)
		} else {
			visible = append(visible, entry)
		}
	}
	if len(visible)+len(private) == 0 {
		if len(after) > 0 {
			e.runResolution("after triggers", after...)
		}
		return
	}
	batch := &triggerBatch{spell: e.State.PendingSpell}
	if !separateSteps {
		e.triggerBatch = batch
	}
	steps := []func(){}
	if len(visible) > 1 && e.manualOrder[e.State.CurrentTurn] && !e.duelHasFallenHero() {
		steps = append(steps, func() {
			e.triggerSequence++
			candidates := make([]map[string]any, 0, len(visible))
			byID := make(map[string]orderedTrigger, len(visible))
			for i, entry := range visible {
				// One source may have several effects or observe several deaths.
				// A token belongs to this group, never to a real card instance.
				id := fmt.Sprintf("trigger:%d:%d", e.triggerSequence, i)
				byID[id] = entry
				c := entry.source
				item := map[string]any{"instance_id": id, "name": c.Card.Name, "number": c.Card.Number,
					"owner_id": c.OwnerID, "effect_label": entry.label, "zone": "trigger",
					"description": c.Card.Description, "output_path": c.Card.OutputPath}
				if c.Position != nil {
					item["position"] = *c.Position
				} else if loc := e.triggerSlot(c); loc != "" {
					item["slot_label"] = loc
				}
				candidates = append(candidates, item)
			}
			// The choice is owned by the turn player, not the card that caused it.
			previous := e.effectSource
			e.effectSource = nil
			defer func() { e.effectSource = previous }()
			e.SetPendingAction(e.State.CurrentTurn, "trigger_order", label+" · 决定结算顺序",
				candidates, len(visible), len(visible), func(ids []string) {
					for i, id := range ids {
						visible[i] = byID[id]
					}
				})
		})
	}
	for i := 0; i < len(visible)+len(private); i++ {
		steps = append(steps, func() {
			if e.duelHasFallenHero() {
				return
			}
			if i < len(visible) {
				visible[i].run()
			} else {
				private[i-len(visible)].run()
			}
		})
	}
	steps = append(steps, func() {
		e.triggerBatch = parent
		if e.duelHasFallenHero() {
			return
		}
		if len(batch.later) > 0 {
			e.runResolution("subsequent triggers", batch.later...)
		}
	})
	e.runResolution("trigger group", append(steps, after...)...)
}

// Distinguish copies without giving out stable card identifiers.
func (e *Engine) triggerSlot(card *CardInstance) string {
	ps := e.State.Players[card.OwnerID]
	for i, c := range ps.Equipment {
		if c == card {
			return fmt.Sprintf("装备 %d", i+1)
		}
	}
	for i, c := range ps.Skills {
		if c == card {
			return fmt.Sprintf("技能 %d", i+1)
		}
	}
	return ""
}

// The affected card and field observers respond to the same event.
func (e *Engine) triggerWithFields(t EffectTrigger, first int, source, target *CardInstance, selfData, fieldData map[string]any) {
	if !e.manualTriggerOrder() {
		e.triggerEffects(t, source, target, selfData)
		e.triggerAllFields(t, first, source, fieldData)
		return
	}
	entries := e.cardTriggers(t, source, target, selfData)
	entries = append(entries, e.allFieldTriggers(t, first, source, fieldData)...)
	e.runTriggerGroup(triggerLabel(t), entries)
}

// Public event predicates narrow the menu without paying costs, choosing
// targets, consuming per-turn uses or revealing a player's hidden cards.
func eventTriggerEligible(t EffectTrigger, ctx *EffectContext) bool {
	switch t {
	case TriggerOnDraw:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesDraw(*EffectContext) bool }); ok {
			return b.MatchesDraw(ctx)
		}
	case TriggerOnDiscard:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesDiscard(*EffectContext) bool }); ok {
			return b.MatchesDiscard(ctx)
		}
	case TriggerOnLifeGain, TriggerOnLoadGain:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesLifeOrLoadGain(*EffectContext) bool }); ok {
			return b.MatchesLifeOrLoadGain(ctx)
		}
	case TriggerOnLoadLoss:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesLoadLoss(*EffectContext) bool }); ok {
			return b.MatchesLoadLoss(ctx)
		}
	case TriggerOnStatusGain:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesStatusGain(*EffectContext) bool }); ok {
			return b.MatchesStatusGain(ctx)
		}
	case TriggerOnTurnEndDeclaration:
		if b, ok := cardBehavior(ctx.Source).(interface{ MatchesTurnEndDeclaration(*EffectContext) bool }); ok {
			return b.MatchesTurnEndDeclaration(ctx)
		}
	}
	return true
}

// Capture the visit, not whatever instance might later occupy its slot.
func (e *Engine) cardTriggers(t EffectTrigger, source, target *CardInstance, data map[string]any) []orderedTrigger {
	if source == nil || source.Card == nil || source.IsSetCounter || e.hasEffectiveStatus(source, StatusPetrify) {
		return nil
	}
	var out []orderedTrigger
	add := func(label string, fn EffectHandler) {
		visit := fieldVisit(source)
		owner, other := source.OwnerID, e.eventOpponent(source.OwnerID, target, data)
		out = append(out, orderedTrigger{source: source, label: label, run: func() {
			if !e.effectSourceAvailable(visit) {
				return
			}
			before := e.effectSource
			e.effectSource = visit
			defer func() { e.effectSource = before }()
			ctx := &EffectContext{Engine: e, Source: visit.state(), Target: target, PlayerID: owner, OpponentID: other, ExtraData: data}
			if err := fn(ctx); err != nil {
				log.Printf("[Effect] %s for %s: %v", triggerName(t), source.Card.Name, err)
			}
		}})
	}
	ctx := &EffectContext{Engine: e, Source: source, Target: target, PlayerID: source.OwnerID, OpponentID: e.eventOpponent(source.OwnerID, target, data), ExtraData: data}
	for _, eff := range globalRegistry.GetEffects(source.Card.Number, t) {
		if eff.IsActive || eff.enabled != nil && !eff.enabled(source) {
			continue
		}
		if !entryOrDeathEligible(t, ctx) || !observerEligible(t, ctx) || !eventTriggerEligible(t, ctx) {
			continue
		}
		if t == TriggerOnDamaged {
			event := damageEventFromContext(ctx)
			behavior := cardBehavior(source)
			if h, ok := behavior.(OnDamagedBehavior); ok && !event.Matches(source, h.DamageScope()) {
				continue
			}
			if h, ok := behavior.(interface {
				MatchesDamage(*EffectContext, DamageEvent) bool
			}); ok && (event.Target == nil || !h.MatchesDamage(ctx, event)) {
				continue
			}
		}
		add(triggerLabel(t), eff.Handler)
	}
	if t == TriggerOnDeath {
		for _, attached := range attachedDeathrattles(source) {
			add(attached.AttachedName(), attached.OnDeath)
		}
	}
	return out
}

func (e *Engine) fieldTriggers(t EffectTrigger, playerID int, source *CardInstance, data map[string]any) []orderedTrigger {
	var out []orderedTrigger
	var counters []*CardInstance
	for _, observer := range e.ruleSources(e.State.Players[playerID]) {
		if observer == source || (source != nil && observer == source.masterySource) {
			continue
		}
		if observer.IsSetCounter {
			if !boolFromData(data, "skip_counter_traps") && counterTrapHasTrigger(observer.Card.Number, t) &&
				e.counterTrapConditionMet(observer, t, source, data) {
				counters = append(counters, observer)
			}
			continue
		}
		if t == TriggerOnDefend && isSpellLikeCard(observer.Card) {
			b, ok := cardBehavior(observer).(SpellBattleObserverBehavior)
			if !ok || !b.ObservesSpellBattles() || cardInstanceInSlice(spellInstancesFromData(data, "defense_skills"), observer) {
				continue
			}
		}
		out = append(out, e.cardTriggers(t, observer, source, data)...)
	}
	if len(counters) > 0 {
		out = append(out, orderedTrigger{private: true, run: func() { e.promptCounterTrapQueue(counters, t, source, data, nil) }})
	}
	return out
}

func (e *Engine) allFieldTriggers(t EffectTrigger, first int, source *CardInstance, data map[string]any) []orderedTrigger {
	var out []orderedTrigger
	if e.liveSeat(first) {
		out = e.fieldTriggers(t, first, source, data)
	}
	for _, id := range e.livingSeats() {
		if id != first {
			out = append(out, e.fieldTriggers(t, id, source, data)...)
		}
	}
	if e.adventure != nil {
		out = append(out, e.adventureTriggers(t, source, data)...)
	}
	return out
}
