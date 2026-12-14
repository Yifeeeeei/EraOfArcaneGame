package game

import (
	"fmt"
	"slices"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

// AdventureConfig is supplied by the run manager, never by a match action.
type AdventureConfig struct {
	Node    string
	Relics  []string
	Aid     bool
	Hard    bool
	Oath    string
	Rank    int
	Lessons []string
}

type adventureBattle struct {
	AdventureConfig
	riverGrowth
	used                  []string
	playerTurn, enemyTurn int
	encounterTurn         int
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
	e.initGrowth()
	return e.setupDuelGame(seats, firstPlayer, false)
}

func (a *adventureBattle) hero() *model.Card {
	enc := content.Book.Nodes[a.Node]
	if a.Hard {
		enc.HP++
	}
	return &model.Card{Number: "adventure-" + a.Node, Type: model.CardTypeHero, Name: enc.Enemy,
		Category: enc.Element, ElementsGain: map[string]int{enc.Element: 4}, Life: enc.HP,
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
	var relic, label, status string
	switch t {
	case TriggerOnCardEnter:
		switch {
		case boolFromData(data, "from_hand") && card.Card.IsCompanion() &&
			card.Card.ElementsGain[model.ElementLight] > 0 && !hasCardTag(card.Card, "衍生"):
			relic, label = "clasp", "召唤光负载伙伴，获得 1 光"
		case boolFromData(data, "learned_skill") && card.Card.TotalCost() >= 4:
			relic, label = "book", "学会高费技能，获得 1 光"
		}
	case TriggerOnStatusGain:
		status, _ = data["status"].(string)
		switch {
		case status == StatusWeaken && isCombatSpellCard(card.Card):
			relic, label = "flask", "移除 1 层虚弱"
		case status == StatusFreeze && card.Card.IsCompanion():
			relic, label = "mantle", "移除 1 层冻结"
		}
	}
	if relic == "" || !e.relicAvailable(relic) {
		return nil
	}
	source := &CardInstance{OwnerID: 0, Card: &model.Card{Number: "adventure-" + relic, Name: content.Book.Relics[relic].Name, Description: label}}
	return &orderedTrigger{source: source, label: label, run: func() {
		if status != "" && card.Statuses[status] <= 0 {
			return
		}
		if !e.useRelic(relic, label) {
			return
		}
		if status == "" {
			e.State.Players[0].Elements[model.ElementLight]++
			return
		}
		before := card.Statuses[status]
		if before == 1 {
			delete(card.Statuses, status)
		} else {
			card.Statuses[status]--
		}
		e.notifyCardStateChanges(CardStateChange{Card: card, Status: status, Before: before, After: before - 1})
	}}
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

func (a *adventureBattle) hasNextBlade() bool {
	return a.blade < content.Book.Nodes[a.Node].Blades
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
		"intent": e.adventureIntent(), "growth": e.growthInfo(playerID),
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
	if e.State.CurrentTurn == 1 {
		a.enemyTurn++
		return
	}
	a.playerTurn++
	e.beginGrowthTurn()
	if a.enemyTurn%2 == 1 && a.hasNextBlade() {
		a.warning = a.nextBladePower()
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
		e.runResolution("adventure player main", e.growthMainPhase, func() {
			if a.playerTurn == 3 && e.useRelic("mantle", "未受冻结，抽一张牌") {
				e.drawCards(0, 1)
			}
		})
		return
	}
	if a.warning == 0 || !e.adventureBladeTurn() {
		e.resolveAdventureEncounter()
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
