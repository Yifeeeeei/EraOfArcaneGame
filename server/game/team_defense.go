package game

import (
	"fmt"
	"time"
)

const defenseWindowSeconds = 30

func (e *Engine) DefenseWindowDeadline() (revision, id uint64, responder int, duration time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if spell := e.State.PendingSpell; e.State.Phase == PhaseDefenseWindow && spell != nil && spell.defense != nil {
		return e.revision, spell.defense.id, spell.defense.responder, defenseWindowSeconds * time.Second
	}
	return e.revision, 0, -1, 0
}

type defenseWindow struct {
	id        uint64
	battleID  uint64
	target    int
	responder int
}

func (e *Engine) defenseSeat(spell *SpellCast) int {
	if spell.defense != nil {
		return spell.defense.responder
	}
	return e.spellDefenderID(spell.AttackerID, spell.Skill, spell.Target)
}

func (e *Engine) openDefenseWindow() {
	spell := e.State.PendingSpell
	if spell == nil {
		return
	}
	if !e.spellAllowsDefense(spell.AttackerID, spell.Skill, spell.Target) {
		e.resolvePendingSpellHit()
		return
	}
	e.State.ResumePhase, e.State.Phase = PhaseDefenseWindow, PhaseDefenseWindow
	target := e.spellDefenderID(spell.AttackerID, spell.Skill, spell.Target)
	e.setDefenseResponder(spell, target, target)
}

func (e *Engine) setDefenseResponder(spell *SpellCast, target, responder int) {
	e.decisionSequence++
	battleID := e.decisionSequence
	if spell.defense != nil {
		battleID = spell.defense.battleID
	}
	spell.defense = &defenseWindow{id: e.decisionSequence, battleID: battleID, target: target, responder: responder}
	e.emit(GameEvent{Type: "defense_window", Player: responder, Data: map[string]any{
		"timeout": defenseWindowSeconds, "window_id": spell.defense.id,
	}})
	if e.isTeamGame() && target != responder {
		e.emit(GameEvent{Type: "defense_delegated", Player: -1, Data: map[string]any{
			"target_player": target, "defender": responder,
		}})
	}
}

func (e *Engine) validateDefenseResponder(seat int, action ActionMessage) error {
	if e.State.Phase != PhaseDefenseWindow || e.State.PendingSpell == nil {
		return fmt.Errorf("not in defense window")
	}
	spell := e.State.PendingSpell
	if !e.isEnemy(seat, spell.AttackerID) || e.isTeamGame() && seat != e.defenseSeat(spell) {
		return fmt.Errorf("当前防御权属于另一名玩家")
	}
	if !defenseWindowMatches(spell, action) {
		return fmt.Errorf("防御窗口已更新")
	}
	return nil
}

func defenseWindowMatches(spell *SpellCast, action ActionMessage) bool {
	if _, supplied := action.Data["window_id"]; !supplied {
		return true
	}
	return spell.defense != nil && intFromData(action.Data, "window_id", -1) == int(spell.defense.id)
}

func (e *Engine) availableTeamReactions(seat int) []string {
	spell := e.State.PendingSpell
	if !e.liveSeat(seat) || spell == nil || e.State.Phase != PhaseDefenseWindow ||
		!e.isEnemy(seat, spell.AttackerID) || spellSuppressesOpponentResponses(spell.Skill) {
		return nil
	}
	var ids []string
	for _, source := range e.ruleSources(e.State.Players[seat]) {
		if cardHasActiveSpellReaction(source) && e.validateSkillForPurpose(source, skillPurposeReaction) == nil {
			ids = append(ids, source.InstanceID)
		}
	}
	return ids
}

func (e *Engine) alternateDefender(spell *SpellCast, current int) int {
	if !e.isTeamGame() || current != e.spellDefenderID(spell.AttackerID, spell.Skill, spell.Target) {
		return -1
	}
	for _, seat := range e.teamSeats(current) {
		if seat != current && !e.State.Players[seat].IsBot {
			return seat
		}
	}
	return -1
}

func (e *Engine) handleDelegateDefense(seat int, action ActionMessage) error {
	if err := e.validateDefenseResponder(seat, action); err != nil {
		return err
	}
	spell := e.State.PendingSpell
	ally := e.alternateDefender(spell, seat)
	if ally < 0 {
		return fmt.Errorf("当前没有可接手防御的队友")
	}
	e.setDefenseResponder(spell, seat, ally)
	return nil
}
