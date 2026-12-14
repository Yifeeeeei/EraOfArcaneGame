package game

import (
	"fmt"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

func (a *adventureBattle) cost() int {
	switch a.journey {
	case "crown":
		if a.Aid {
			return 2
		}
		return 3
	case "moon":
		if a.Aid && a.casts == 0 {
			return 0
		}
		return 1
	}
	return 0
}

func (e *Engine) canAdventurePower(player int) bool {
	a, s := e.adventure, e.State
	if a == nil || a.invoked || player != 0 || s.CurrentTurn != 0 || s.Phase != PhaseMain || s.PendingAction != nil || s.PendingSpell != nil || e.duelHasFallenHero() {
		return false
	}
	return (a.journey == "crown" && a.command >= a.cost()) || (a.journey == "moon" && s.Players[0].Hero.CurrentLife > a.cost())
}

func (e *Engine) journeyEvent(kind, message string) {
	e.emit(GameEvent{Type: "adventure", Player: -1, Data: map[string]any{"kind": kind, "message": message}})
}

func (e *Engine) useAdventurePower() {
	a, p := e.adventure, e.State.Players[0]
	cost := a.cost()
	a.invoked = true
	a.casts++
	if a.Aid {
		a.aided = 1
	}
	if a.journey == "crown" {
		a.command -= cost
		p.Elements[model.ElementFire] += 2
		if a.has("c_flag") {
			p.Elements[model.ElementFire]++
			e.journeyEvent("relic", "北门残旗 · 额外获得 1 火")
		}
		e.journeyEvent("drum", fmt.Sprintf("擂鼓 · 消耗 %d 军令，获得 2 火、2 护盾，抽 1 张牌", cost))
		e.runResolution("drum", func() { e.gainPlayerShield(0, 2) }, func() { e.drawCards(0, 1) }, func() {
			if e.useRelic("c_stamp", "额外获得 1 火，抽 1 张牌") {
				p.Elements[model.ElementFire]++
				e.drawCards(0, 1)
			}
		})
		return
	}
	// A life payment is not a hit and cannot spend a shield or kill the caster.
	p.Hero.CurrentLife -= cost
	p.Elements[model.ElementShadow] += 2
	price := "支付 1 生命"
	if cost == 0 {
		price = "免付生命"
	}
	e.journeyEvent("moon", "借月 · "+price+"，获得 2 暗，抽 1 张牌")
	e.runResolution("moon", func() { e.drawCards(0, 1) }, func() {
		if a.casts <= 2 && e.useRelic("m_dew", "额外获得 1 暗，抽 1 张牌") {
			p.Elements[model.ElementShadow]++
			e.drawCards(0, 1)
		}
	})
}

// The clock counts only enemy turns, irrespective of who went first.
func (a *adventureBattle) nextHazard() int {
	n := content.Book.Nodes[a.Node]
	if n.Every <= 0 {
		return 0
	}
	if a.enemyTurn < n.From {
		return n.From
	}
	return a.enemyTurn + n.Every - (a.enemyTurn-n.From)%n.Every
}

func (e *Engine) journeyMainPhase() {
	a, p := e.adventure, e.State.Players[0]
	if a.journey == "crown" {
		a.command++
		if a.temper {
			a.temper = false
			p.Elements[model.ElementFire]++
			e.journeyEvent("relic", "白阶胸甲 · 获得 1 火")
		}
	}
	e.runResolution("journey supplies", func() {
		if !e.relicAvailable("c_coal") {
			return
		}
		p.Elements[model.ElementFire]++
		if !a.coalSpent && p.Hero.Statuses[StatusBurn] > 0 {
			a.coalSpent = true
			e.useRelic("c_coal", "获得 1 火，移除 1 层点燃")
			e.clearJourneyMark(StatusBurn, p.Hero)
		} else {
			e.useRelic("c_coal", "获得 1 火")
		}
	}, func() {
		amount := 1
		if len(p.Hand) <= 2 {
			amount = 2
		}
		if e.useRelic("c_grain", fmt.Sprintf("抽 %d 张牌", amount)) {
			e.drawCards(0, amount)
		}
	}, func() {
		if !a.borrowedLast && p.Hero.CurrentLife <= 3 && e.useRelic("m_glass", "回复 1 生命，抽 1 张牌") {
			e.healUnit(p.Hero, 1, nil)
			e.drawCards(0, 1)
		}
	}, func() {
		if e.useRelic("m_wax", "获得 1 暗，技能各移除 1 层虚弱") {
			p.Elements[model.ElementShadow]++
			e.clearJourneyMark(StatusWeaken, friendlySpellInstancesIncludingBound(e, 0)...)
		}
	})
}

func (e *Engine) clearJourneyMark(mark string, targets ...*CardInstance) {
	var changes []CardStateChange
	for _, v := range targets {
		if v == nil || v.Statuses[mark] <= 0 {
			continue
		}
		before := v.Statuses[mark]
		v.Statuses[mark]--
		if v.Statuses[mark] == 0 {
			delete(v.Statuses, mark)
		}
		changes = append(changes, CardStateChange{Card: v, Status: mark, Before: before, After: before - 1})
	}
	if len(changes) > 0 {
		e.notifyCardStateChanges(changes...)
	}
}

func (e *Engine) resolveHazard(n content.Node) {
	p, foe := e.State.Players[0], e.State.Players[1]
	report := func(text string) { e.journeyEvent("hazard", n.Enemy+" · "+text) }
	// Select a live target at resolution. Empty lanes and immune units can
	// negate an encounter effect and the log must reflect that outcome.
	switch n.Hazard {
	case "frost":
		if u := e.foremostCompanion(); u != nil {
			if e.addStatus(u, StatusFreeze, 1) {
				report(u.Card.Name + "获得 1 层冻结")
			} else {
				report(u.Card.Name + "抵抗了冻结")
			}
			return
		}
		report("场上没有可冻结的伙伴")
		return
	case "silence", "doubt":
		for _, s := range p.Skills {
			if canInstanceBeWeakened(s) && isCombatSpellCard(s.Card) {
				stacks := 1
				if n.Hazard == "silence" {
					stacks = 2
				}
				if e.addStatus(s, StatusWeaken, stacks) {
					report(fmt.Sprintf("%s获得 %d 层虚弱", s.Card.Name, stacks))
				} else {
					report(s.Card.Name + "抵抗了虚弱")
				}
				return
			}
		}
		report("场上没有可削弱的法术")
		return
	case "supply":
		foe.Elements[model.ElementFire]++
	case "armor":
		e.gainPlayerShield(1, 2)
	case "guard":
		foe.Elements[model.ElementFire]++
		e.gainPlayerShield(1, 2)
	case "loot":
		foe.Elements[model.ElementShadow] += 2
		e.drawCards(1, 1)
	case "draw":
		e.drawCards(1, 1)
	case "decree":
		e.castEdict()
		return
	case "brand":
		if !e.addStatus(p.Hero, StatusBurn, 1) {
			report("我方抵抗了点燃")
			return
		}
	case "drain", "eclipse":
		loss := 1
		if n.Hazard == "eclipse" && e.adventure.Hard && e.adventure.invoked {
			loss++
		}
		p.Hero.CurrentLife = max(0, p.Hero.CurrentLife-loss)
		healed := e.healUnit(foe.Hero, 1, nil)
		report(fmt.Sprintf("我方失去 %d 生命，敌方回复 %d 生命", loss, healed))
		e.settleTurnDeaths()
		return
	default:
		return
	}
	report(n.HazardText)
}
