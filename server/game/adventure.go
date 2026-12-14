package game

import (
	"fmt"
	"slices"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

// AdventureConfig is supplied by the run manager, never by a match action.
type AdventureConfig struct {
	Variant string
	Route   []string
	Node    string
	Relics  []string
	Aid     bool
	Hard    bool
}

type adventureBattle struct {
	AdventureConfig
	used                       []string
	enemyTurn                  int
	warning, blade, aided      int
	aidEnabled                 bool
	defended                   *SpellCast
	journey                    string
	command, casts             int
	invoked, summoned, learned bool
	borrowedLast, temper, echo bool
	firstMain, coalSpent       bool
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
		if content.ByNode(cfg.Node).Relics[relic].Name == "" || slices.Contains(cfg.Relics[:i], relic) {
			return fmt.Errorf("invalid adventure relic %q", relic)
		}
	}
	if firstPlayer < 0 {
		firstPlayer = e.randomIntn(2)
	}
	seats[1].Name, seats[1].IsBot = enc.Enemy, true
	seats[0].DreamWaterChallenge, seats[1].DreamWaterChallenge = false, false
	cfg.Route = slices.Clone(cfg.Route)
	cfg.Relics = append([]string{}, cfg.Relics...)
	journey := content.ByNode(cfg.Node).Journey.ID
	if journey == "river" && cfg.Node != "altar" {
		cfg.Aid = false
	}
	e.adventure = &adventureBattle{AdventureConfig: cfg, journey: journey, used: []string{}}
	return e.setupDuelGame(seats, firstPlayer, false)
}

func (a *adventureBattle) hero() *model.Card {
	enc := content.Book.Nodes[a.Node]
	return &model.Card{Number: "adventure-" + a.Node, Type: model.CardTypeHero, Name: enc.Enemy,
		Category: enc.Element, ElementsGain: map[string]int{enc.Element: enc.Load}, Life: enc.HP,
		Attack: -1, Power: -1, Duration: -1, Description: enc.Description}
}

// AdventureAidIndex reports which blade was intercepted or whether the upgraded power was used. Meant for the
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

// Collect first-entry bonuses together with the actual card triggers so manual
// ordering can interleave the command, relic and the card's own abilities.
func (e *Engine) adventureTriggers(t EffectTrigger, card *CardInstance, data map[string]any) []orderedTrigger {
	a := e.adventure
	if t != TriggerOnCardEnter || e.State.CurrentTurn != 0 || card == nil || card.Card == nil || card.OwnerID != 0 {
		return nil
	}
	p := e.State.Players[0]
	var out []orderedTrigger
	add := func(id, name, label string, run func()) {
		source := &CardInstance{OwnerID: 0, Card: &model.Card{Number: "adventure-" + id, Name: name, Description: label}}
		out = append(out, orderedTrigger{source: source, label: label, run: run})
	}
	relic := func(id, label string, run func()) {
		if e.relicAvailable(id) {
			add(id, content.Book.Relics[id].Name, label, func() {
				if e.useRelic(id, label) {
					run()
				}
			})
		}
	}
	if !a.summoned && boolFromData(data, "from_hand") && card.Card.IsCompanion() {
		a.summoned = true
		if a.journey == "crown" {
			add("command", "军令", "首次召唤，获得 1 军令", func() { a.command++; e.journeyEvent("command", "先锋入列 · 获得 1 军令") })
		}
		relic("clasp", "召唤伙伴，获得 2 光", func() { p.Elements[model.ElementLight] += 2 })
		relic("c_key", "获得 1 火，抽 1 张牌", func() { p.Elements[model.ElementFire]++; e.drawCards(0, 1) })
		relic("m_bone", "获得 2 暗", func() { p.Elements[model.ElementShadow] += 2 })
		relic("m_petal", "受伤回复 1 生命，满血抽 1 张牌", func() {
			if p.Hero.CurrentLife < maxLife(p.Hero) {
				e.healUnit(p.Hero, 1, nil)
			} else {
				e.drawCards(0, 1)
			}
		})
	}
	if !a.learned && boolFromData(data, "learned_skill") {
		a.learned = true
		for _, id := range []string{"book", "c_boot", "m_lace"} {
			relic(id, "重置"+card.Card.Name, func() {
				if slices.Contains(p.Skills[:], card) {
					e.resetCard(card)
				}
			})
		}
		relic("m_quill", "抽 1 张牌，获得 1 暗", func() { p.Elements[model.ElementShadow]++; e.drawCards(0, 1) })
	}
	return out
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
		if !e.relicAvailable("mantle") {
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
		if len(changes) == 0 && len(p.Hand) > 3 {
			return
		}
		e.useRelic("mantle", "解除伙伴的冻结，抽 1 张牌")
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
	target, attack := "", 2
	if a.warning > 0 {
		if unit := e.adventureBladeTarget(e.State.CurrentTurn == 0 && e.State.Phase == PhaseMain); unit != nil {
			target, attack = unit.InstanceID, e.bladeAttack(unit)
		}
	}
	return map[string]any{
		"journey": a.journey, "node": a.Node, "hard": a.Hard,
		"route": slices.Clone(a.Route), "variant": a.Variant, "blade_attack": attack,
		"forecast": e.encounterForecast(), "coal_spent": a.coalSpent,
		"relics": slices.Clone(a.Relics), "used": slices.Clone(a.used),
		"can_power": e.canAdventurePower(playerID), "power_used": a.invoked,
		"command": a.command, "cost": a.cost(), "casts": a.casts, "next": a.nextHazard(),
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
		"message": fmt.Sprintf("%s · 第 %d 轮结束，双方人物各流失 %d 点生命。", content.ByNode(e.adventure.Node).Journey.Tide, round, loss),
	}})
	e.settleTurnDeaths()
}

func (e *Engine) startAdventureTurn() {
	a := e.adventure
	// One activation per round, irrespective of which seat moved first.
	// The opening hand was dealt before the first turn.
	if e.State.CurrentTurn == e.State.FirstPlayer {
		a.used = slices.DeleteFunc(a.used, func(id string) bool { return id != "rations" && id != "m_ink" && id != "c_flag" })
	}
	if e.State.CurrentTurn == 1 {
		a.enemyTurn++
		return
	}
	a.borrowedLast = a.invoked
	a.invoked, a.summoned, a.learned = false, false, false
	if a.enemyTurn%2 == 1 && a.blade < content.Book.Nodes[a.Node].Blades {
		a.warning = 5 + 2*a.blade
		e.adventureBladeEvent("warning", a.blade+1, a.warning, fmt.Sprintf("归剑将至 · 下一敌方回合，%d 威，指向我方中列最前的可选单位。", a.warning))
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
	if e.State.CurrentTurn == 1 {
		e.runResolution("encounter", e.resolveEmber, e.resolveSupport, e.resolveEncounter)
		return
	}
	if !a.firstMain {
		a.firstMain = true
		p := e.State.Players[0]
		if a.has("rations") {
			p.Elements[model.ElementLight] += 2
			e.journeyEvent("relic", "行军口粮 · 获得 2 光")
		}
		if a.has("m_ink") {
			p.Elements[model.ElementShadow] += 2
			e.journeyEvent("relic", "第九封请柬 · 获得 2 暗")
		}
	}
	if a.journey != "river" {
		e.journeyMainPhase()
		return
	}
	if a.has("flask") || a.has("mantle") {
		e.adventureSupplies()
	}
}

func (e *Engine) resolveEncounter() {
	a := e.adventure
	if a.journey != "river" {
		n := content.Book.Nodes[a.Node]
		if n.Every > 0 && a.enemyTurn >= n.From && (a.enemyTurn-n.From)%n.Every == 0 {
			e.resolveHazard(n)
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
		if a.Hard && a.Node == "altar" {
			e.resolveHazard(content.Node{Hazard: "doubt", Enemy: "余烬"})
		}
		a.echo = a.Node == "altar" && unit == e.State.Players[0].Hero
		skill := e.newCardInstance(&model.Card{
			Number: "adventure-blade", Name: "归剑", Type: model.CardTypeSkill, Tag: "法术-驱动",
			Description: "选取对方中列最靠前的可选单位，忽略法力范围。不可强化。",
			Category:    model.ElementShadow, Power: power, Attack: e.bladeAttack(unit), Life: -1, Duration: -1,
		}, 1, e.State.TurnNumber)
		target := SpellTarget{Type: "unit", Position: *unit.Position, ignoreRange: true, lockedUnit: unit}
		if err := e.startVirtualSpellCastNoBoost(1, skill, target, map[string]any{"adventure_blade": a.blade}); err == nil {
			return
		}
	}
	e.adventureBladeEvent("miss", a.blade, power, "中列没有可选目标，归剑沉入暗河。")
}
