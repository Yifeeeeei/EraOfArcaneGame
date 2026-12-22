package game

import (
	"fmt"
	"slices"
	"strings"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

func (e *Engine) bladeAttack(target *CardInstance) int {
	if e.adventure.Hard && target != nil && target == e.State.Players[0].Hero {
		return 3
	}
	return 2
}

// Previews and resolution share the same source order. The route belongs to
// the run manager. Neither a retry nor a reconnect can reroll the garrison.
func (a *adventureBattle) supportAt(turn int) []string {
	if turn < 1 {
		return nil
	}
	j := content.ByNode(a.Node).Journey
	switch a.Node {
	case "c_throne":
		if len(a.Route) == 0 {
			return nil
		}
		var reserves []string
		for _, id := range j.Districts {
			if !slices.Contains(a.Route, id) {
				reserves = append(reserves, id)
			}
		}
		if !a.Hard && len(reserves) > 0 {
			return []string{reserves[(turn-1)%len(reserves)]}
		}
		return reserves
	case "m_cup":
		n := content.Book.Nodes[a.Node]
		if turn < n.From || n.Every <= 0 || (turn-n.From)%n.Every != 0 {
			return nil
		}
		var debts []string
		for _, id := range a.Route {
			if slices.Contains(j.Detours, id) {
				debts = append(debts, id)
			}
		}
		return debts
	}
	return nil
}

func (e *Engine) encounterForecast() string {
	a := e.adventure
	turn := a.enemyTurn + 1
	n := content.Book.Nodes[a.Node]
	var lines []string
	if a.echo {
		lines = append(lines, "归剑回响 · 讷什抽2张牌。")
	}
	for _, id := range a.supportAt(turn) {
		node := content.Book.Nodes[id]
		lines = append(lines, node.Name+" · "+node.Support)
	}
	if a.Hard && n.Ember == "debt" && turn == a.nextHazard() {
		if a.invoked {
			lines = append(lines, "本回合已借月，下一次月蚀将失去2生命。")
		} else {
			lines = append(lines, "即将月蚀。此时借月会额外失去1生命。")
		}
	}
	return strings.Join(lines, " ")
}

func (e *Engine) resolveEmber() {
	a := e.adventure
	if !a.Hard || a.enemyTurn%2 != 0 {
		return
	}
	n := content.Book.Nodes[a.Node]
	switch n.Ember {
	case "cull":
		if len(e.State.Players[0].Hand) >= 4 {
			e.journeyEvent("hazard", "余烬 · 随机弃置1张手牌")
			e.discardRandomHandCard(0)
		}
	case "ward":
		for _, skill := range e.State.Players[1].Skills {
			if skill != nil && skill.IsHorizontal && isCombatSpellCard(skill.Card) {
				e.journeyEvent("hazard", "余烬 · 重置"+skill.Card.Name)
				e.resetCard(skill)
				break
			}
		}
	case "armor", "brand", "frost", "draw", "doubt":
		e.resolveHazard(content.Node{Enemy: "余烬", Hazard: n.Ember, HazardText: n.EmberText})
	}
}

func (e *Engine) resolveSupport() {
	a := e.adventure
	if a.echo {
		a.echo = false
		e.journeyEvent("hazard", "归剑回响 · 讷什抽2张牌")
		e.drawCards(1, 2)
		return
	}
	var steps []func()
	for _, id := range a.supportAt(a.enemyTurn) {
		steps = append(steps, func() {
			n := content.Book.Nodes[id]
			switch id {
			case "c_cellar":
				e.journeyEvent("hazard", n.Name+" · "+n.Support)
				e.drawCards(1, 2)
			case "m_pines":
				u := e.foremostCompanion()
				if u == nil {
					u = e.State.Players[0].Hero
				}
				if e.addStatus(u, StatusBurn, 1) {
					e.journeyEvent("hazard", "黑松林 · "+u.Card.Name+"获得1层点燃")
				}
			default:
				effect := map[string]string{"c_armory": "armor", "c_canal": "frost", "c_kiln": "brand", "m_mirror": "doubt"}[id]
				e.resolveHazard(content.Node{Enemy: n.Name, Hazard: effect, HazardText: n.Support})
			}
		})
	}
	if len(steps) > 0 {
		e.runResolution("journey support", steps...)
	}
}

func (e *Engine) foremostCompanion() *CardInstance {
	p := e.State.Players[0]
	for row := range p.Units[0] {
		for _, col := range p.Units {
			if u := col[row]; u != nil && u.CurrentLife > 0 && u.Card.IsCompanion() {
				return u
			}
		}
	}
	return nil
}

// The edict uses a real, defendable spell. Position and visibility are
// checked just before the cast. Companions can shield their leader.
func (e *Engine) castEdict() {
	p := e.State.Players[0]
	if p.Hero.Position == nil {
		return
	}
	col := p.Hero.Position.Col
	for _, u := range p.Units[col] {
		if u == nil || u.Position == nil || u.CurrentLife <= 0 || e.hasStealthFromOpponent(1, u) {
			continue
		}
		spell := e.newCardInstance(&model.Card{
			Number: "adventure-edict", Name: "焚城令", Type: model.CardTypeSkill, Tag: "法术-驱动",
			Category: model.ElementFire, Power: 6, Attack: 2, Life: -1, Duration: -1,
			Description: "选取对方人物所在列最靠前的可选单位。忽略法力范围，可主防。王座仍可施法。",
		}, 1, e.State.TurnNumber)
		target := SpellTarget{Type: "unit", Position: *u.Position, ignoreRange: true, lockedUnit: u}
		if err := e.startVirtualSpellCastNoBoost(1, spell, target, nil); err == nil {
			return
		}
		break
	}
	e.journeyEvent("hazard", fmt.Sprintf("焚城令 · 第%d列没有可选目标", col+1))
}
