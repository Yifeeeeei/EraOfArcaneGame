package game

import (
	"fmt"
	"slices"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

// AdventureConfig is supplied by the run manager, never by a match action.
type AdventureConfig struct {
	Node   string
	Relics []string
	Aid    bool
	Hard   bool
}

type adventureBattle struct {
	AdventureConfig
	used                  []string
	enemyTurn             int
	warning, blade, aided int
	aidEnabled            bool
	defended              *SpellCast
}

// SetupAdventureGame runs the regular duel pipeline. Only the opposing hero
// changes; neither the registered cards nor the original deck are modified.
func (e *Engine) SetupAdventureGame(seats [2]MatchSeat, firstPlayer int, cfg AdventureConfig) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	enc, ok := content.Book.Nodes[cfg.Node]
	if !ok || e.State.Phase != PhaseWaitingPlayers || firstPlayer > 1 || seats[0].Deck == nil || seats[1].Deck == nil {
		return fmt.Errorf("invalid adventure match setup")
	}
	for i, relic := range cfg.Relics {
		if content.Book.Relics[relic].Name == "" || slices.Contains(cfg.Relics[:i], relic) {
			return fmt.Errorf("invalid adventure relic %q", relic)
		}
	}
	if firstPlayer < 0 {
		firstPlayer = e.randomIntn(2)
	}
	seats[1].Name, seats[1].IsBot = enc.Enemy, true
	seats[0].DreamWaterChallenge, seats[1].DreamWaterChallenge = false, false
	cfg.Relics = append([]string{}, cfg.Relics...)
	cfg.Aid = cfg.Aid && cfg.Node == "altar"
	e.adventure = &adventureBattle{AdventureConfig: cfg, used: []string{}}
	return e.setupDuelGame(seats, firstPlayer, false)
}

func (a *adventureBattle) hero() *model.Card {
	enc := content.Book.Nodes[a.Node]
	if a.Hard {
		enc.HP++
		enc.Load += enc.EmberLoad
	}
	return &model.Card{Number: "adventure-" + a.Node, Type: model.CardTypeHero, Name: enc.Enemy,
		Category: enc.Element, ElementsGain: map[string]int{enc.Element: enc.Load}, Life: enc.HP,
		Attack: -1, Power: -1, Duration: -1, Description: enc.Description}
}

// AdventureAidIndex returns the intercepted blade, or zero. Meant for the
// synchronous game_over callback, which already holds the engine lock.
func (e *Engine) AdventureAidIndex() int {
	if e.adventure != nil {
		return e.adventure.aided
	}
	return 0
}

func (a *adventureBattle) has(relic string) bool {
	return slices.Contains(a.Relics, relic)
}

func (e *Engine) relicAvailable(relic string) bool {
	a := e.adventure
	return a != nil && a.has(relic) && !slices.Contains(a.used, relic) && e.State.Phase != PhaseGameOver && !e.duelHasFallenHero()
}

func (e *Engine) useRelic(relic, message string) bool {
	if !e.relicAvailable(relic) {
		return false
	}
	a := e.adventure
	a.used = append(a.used, relic)
	e.emit(GameEvent{Type: "adventure", Player: -1, Data: map[string]any{
		"kind": "relic", "relic": relic, "message": content.Book.Relics[relic].Name + " · " + message,
	}})
	return true
}

// Present a relic to the existing ordering UI without putting it in a player's
// cards or equipment. Recheck its charge when resolving a queued effect.
func (e *Engine) adventureTrigger(t EffectTrigger, card *CardInstance, data map[string]any) *orderedTrigger {
	if card == nil || card.Card == nil || card.OwnerID != 0 {
		return nil
	}
	if t != TriggerOnCardEnter || e.State.CurrentTurn != 0 {
		return nil
	}
	var relic, label string
	switch {
	case boolFromData(data, "from_hand") && card.Card.IsCompanion():
		relic, label = "clasp", "召唤伙伴，获得 2 光"
	case boolFromData(data, "learned_skill"):
		relic, label = "book", "重置"+card.Card.Name
	default:
		return nil
	}
	if !e.relicAvailable(relic) {
		return nil
	}
	source := &CardInstance{OwnerID: 0, Card: &model.Card{Number: "adventure-" + relic, Name: content.Book.Relics[relic].Name, Description: label}}
	return &orderedTrigger{source: source, label: label, run: func() {
		if !e.useRelic(relic, label) {
			return
		}
		if relic == "clasp" {
			e.State.Players[0].Elements[model.ElementLight] += 2
		} else if slices.Contains(e.State.Players[0].Skills[:], card) {
			e.resetCard(card)
		}
	}}
}

// Purify the whole group before observers see the changes. The two relics
// occupy separate resolution steps so any intervening choice runs first.
func (e *Engine) adventureSupplies() {
	p := e.State.Players[0]
	e.runResolution("adventure supplies", func() {
		if !e.useRelic("flask", "获得 1 光，清除法术的虚弱") {
			return
		}
		p.Elements[model.ElementLight]++
		var changes []CardStateChange
		for _, skill := range p.Skills {
			if skill != nil && isCombatSpellCard(skill.Card) && skill.Statuses[StatusWeaken] > 0 {
				changes = append(changes, CardStateChange{Card: skill, Status: StatusWeaken, Before: skill.Statuses[StatusWeaken]})
				delete(skill.Statuses, StatusWeaken)
			}
		}
		if len(changes) > 0 {
			e.notifyCardStateChanges(changes...)
		}
	}, func() {
		if !e.useRelic("mantle", "解除伙伴的冻结，抽 1 张牌") {
			return
		}
		var changes []CardStateChange
		for _, col := range p.Units {
			for _, unit := range col {
				if unit != nil && unit.Card.IsCompanion() && unit.Statuses[StatusFreeze] > 0 {
					changes = append(changes, CardStateChange{Card: unit, Status: StatusFreeze, Before: unit.Statuses[StatusFreeze]})
					delete(unit.Statuses, StatusFreeze)
				}
			}
		}
		e.runResolution("mantle", func() {
			if len(changes) > 0 {
				e.notifyCardStateChanges(changes...)
			}
		}, func() { e.drawCards(0, 1) })
	})
}

func (e *Engine) canAdventureAid(playerID int) bool {
	a := e.adventure
	return a != nil && playerID == 0 && a.Aid && a.warning > 0 && e.State.CurrentTurn == 0 &&
		e.State.Phase == PhaseMain && e.State.PendingAction == nil && e.State.PendingSpell == nil && !e.duelHasFallenHero()
}

func (e *Engine) adventureBladeTurn() bool {
	a := e.adventure
	return a != nil && e.State.CurrentTurn == 1 && a.enemyTurn > 0 && a.enemyTurn%2 == 0 && a.enemyTurn <= content.Book.Nodes[a.Node].Blades*2
}

func (e *Engine) adventureInfo(playerID int) map[string]any {
	a := e.adventure
	target := ""
	if a.warning > 0 {
		if unit := e.adventureBladeTarget(e.State.CurrentTurn == 0 && e.State.Phase == PhaseMain); unit != nil {
			target = unit.InstanceID
		}
	}
	return map[string]any{"node": a.Node, "hard": a.Hard, "relics": slices.Clone(a.Relics), "used": slices.Clone(a.used),
		"enemy_turn": a.enemyTurn, "blade_turn": e.adventureBladeTurn(), "blade": a.blade,
		"tide_round": e.State.TurnNumber, "tide": adventureTide(e.State.TurnNumber),
		"warning": a.warning, "target_id": target, "aid": a.Aid, "aid_enabled": a.aidEnabled,
		"can_aid": e.canAdventureAid(playerID), "aided": a.aided}
}

func adventureTide(round int) int {
	if round <= 12 {
		return 0
	}
	return 1 + (round-12)/4
}

// Both seats have completed their regular end-of-turn choices and deaths.
// This is simultaneous life loss: it neither touches shields nor emits hits.
func (e *Engine) resolveAdventureTide() {
	round := e.State.TurnNumber
	loss := adventureTide(round)
	if loss == 0 || e.State.CurrentTurn == e.State.FirstPlayer || e.duelHasFallenHero() {
		return
	}
	for _, ps := range e.State.Players {
		ps.Hero.CurrentLife = max(0, ps.Hero.CurrentLife-loss)
	}
	e.emit(GameEvent{Type: "adventure", Player: -1, Data: map[string]any{
		"kind": "tide", "tide_round": round, "tide": loss,
		"message": fmt.Sprintf("暗河涨潮 · 第 %d 轮结束，双方人物各流失 %d 点生命。", round, loss),
	}})
	e.settleTurnDeaths()
}

func (e *Engine) startAdventureTurn() {
	a := e.adventure
	// One activation per round, irrespective of which seat moved first.
	// The opening hand was dealt before the first turn.
	if e.State.CurrentTurn == e.State.FirstPlayer {
		a.used = slices.DeleteFunc(a.used, func(id string) bool { return id != "rations" })
	}
	if e.State.CurrentTurn == 1 {
		a.enemyTurn++
		return
	}
	if a.enemyTurn%2 == 1 && a.blade < content.Book.Nodes[a.Node].Blades {
		a.warning = 5 + 2*a.blade
		e.adventureBladeEvent("warning", a.blade+1, a.warning, fmt.Sprintf("归剑将至 · 下一敌方回合，%d 威、2 攻，指向我方中列最前的可选单位。", a.warning))
	}
}

func (e *Engine) adventureBladeEvent(kind string, index, power int, message string) {
	e.emit(GameEvent{Type: "adventure", Player: -1, Data: map[string]any{
		"kind": kind, "index": index, "power": power, "message": message,
	}})
}

func (e *Engine) adventureBladeTarget(preview bool) *CardInstance {
	for _, unit := range e.State.Players[0].Units[1] {
		if unit == nil || unit.CurrentLife <= 0 || unit.Position == nil {
			continue
		}
		hidden := e.hasStealthFromOpponent(1, unit)
		// The warning precedes the player's own mark settlement. A final
		// stealth layer will expire before declaration, as will petrification.
		if preview {
			hidden = unit.Statuses[StatusStealth] > 1 && unit.Statuses[StatusPetrify] <= 1
		}
		if !hidden {
			return unit
		}
	}
	return nil
}

// Called only after the draw, prayer and all their pending choices resolve.
func (e *Engine) adventureMainPhase() {
	a := e.adventure
	if e.duelHasFallenHero() {
		return
	}
	if e.State.CurrentTurn == 0 {
		if a.has("flask") || a.has("mantle") {
			e.adventureSupplies()
		}
		return
	}
	if a.warning == 0 || !e.adventureBladeTurn() {
		return
	}
	power, aid := a.warning, a.aidEnabled && a.Aid
	a.warning, a.aidEnabled = 0, false
	a.blade++
	unit := e.adventureBladeTarget(false)
	if unit != nil {
		if aid {
			a.Aid, a.aided = false, a.blade
			e.adventureBladeEvent("aid", a.blade, power, "艾尔文拉紧白线，替你截下这道归剑。")
			return
		}
		skill := e.newCardInstance(&model.Card{
			Number: "adventure-blade", Name: "归剑", Type: model.CardTypeSkill, Tag: "法术-驱动",
			Description: "选取对方中列最靠前的可选单位，忽略法力范围。不可强化。",
			Category:    model.ElementShadow, Power: power, Attack: 2, Life: -1, Duration: -1,
		}, 1, e.State.TurnNumber)
		target := SpellTarget{Type: "unit", Position: *unit.Position, ignoreRange: true, lockedUnit: unit}
		if err := e.startVirtualSpellCastNoBoost(1, skill, target, map[string]any{"adventure_blade": a.blade}); err == nil {
			return
		}
	}
	e.adventureBladeEvent("miss", a.blade, power, "中列没有可选目标，归剑沉入暗河。")
}
