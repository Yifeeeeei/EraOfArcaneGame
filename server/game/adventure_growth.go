package game

import (
	"fmt"
	"slices"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

// A pledge and the player’s lessons belong to the encounter, not the card DB.
// Keep the physical skill instances in the pool until the free lesson succeeds.
type riverGrowth struct {
	triggered  bool
	uses       int
	learned    []string
	lessonTurn int
}

func (e *Engine) initGrowth() {
	a := e.adventure
	a.Lessons = slices.Clone(a.Lessons)
	a.learned = []string{}
	if _, ok := content.Book.Oaths[a.Oath]; !ok {
		a.Oath = ""
		a.Rank = 0
	} else {
		a.Rank = min(max(1, a.Rank), 3)
	}
}

func (e *Engine) beginGrowthTurn() { e.adventure.triggered = false }

// Read inside the synchronous game_over callback under the engine lock.
func (e *Engine) AdventureGrowthResult() (int, []string) {
	if e.adventure == nil {
		return 0, nil
	}
	return e.adventure.uses, slices.Clone(e.adventure.learned)
}

func (e *Engine) growthInfo(playerID int) map[string]any {
	a := e.adventure
	view := map[string]any{"oath": a.Oath, "rank": a.Rank, "triggered": a.triggered, "uses": a.uses, "learned": slices.Clone(a.learned)}
	if playerID == 0 {
		upcoming := []string{}
		for _, s := range e.studyQueue() {
			upcoming = append(upcoming, s.Card.Number)
		}
		view["upcoming"] = upcoming
	}
	return view
}

func (e *Engine) studyQueue() []*CardInstance {
	a := e.adventure
	var next []*CardInstance
	for _, n := range a.Lessons {
		if slices.Contains(a.learned, n) {
			continue
		}
		for _, skill := range e.State.Players[0].SkillPool {
			if skill != nil && skill.Card != nil && skill.Card.Number == n {
				next = append(next, skill)
				break
			}
		}
	}
	return next
}

func (e *Engine) growthEvent(kind string, card *CardInstance, msg string) {
	d := map[string]any{"kind": kind, "message": msg, "oath": e.adventure.Oath, "rank": e.adventure.Rank}
	if card != nil {
		d["target_id"] = card.InstanceID
		d["number"] = card.Card.Number
	}
	e.emit(GameEvent{Type: "adventure", Player: -1, Data: d})
}

func (e *Engine) growthMainPhase() {
	a := e.adventure
	if a.lessonTurn == a.playerTurn || e.State.CurrentTurn != 0 || e.duelHasFallenHero() {
		return
	}
	a.lessonTurn = a.playerTurn
	e.runResolution("oath ally and lessons", func() {
		if a.playerTurn != 1 || a.Oath == "" {
			return
		}
		oath := content.Book.Oaths[a.Oath]
		def := getCardDB()[oath.Ally]
		if def == nil {
			return
		}
		ally := e.newCardInstance(def, 0, e.State.TurnNumber)
		if e.addCardToHand(0, ally) {
			e.growthEvent("ally", nil, fmt.Sprintf("%s · %s加入手牌", oath.Name, def.Name))
		}
	}, func() {
		if e.duelHasFallenHero() {
			return
		}
		queue := e.studyQueue()
		if len(queue) == 0 {
			return
		}
		next := queue[0]
		// Never replace one of the player's five choices or bypass a learning restriction.
		if !e.learnSkillFromPoolWithoutCost(0, next.InstanceID, "") {
			e.growthEvent("defer", nil, "研习暂缓 · 无可用技能位或学习受限，下回合再试")
			return
		}
		a.learned = append(a.learned, next.Card.Number)
		e.growthEvent("lesson", next, "战前研习 · 免费学会"+next.Card.Name)
	})
}

func (e *Engine) pledgeReady(id string) bool {
	a := e.adventure
	return a != nil && a.Oath == id && a.playerTurn > 0 && e.State.CurrentTurn == 0 && !a.triggered && e.State.Phase != PhaseGameOver && !e.duelHasFallenHero()
}

// Join the same simultaneous trigger group as the clasp and the ally's own
// arrival. A second summon resolving inside the group cannot double-spend it.
func (e *Engine) bannerTrigger(t EffectTrigger, card *CardInstance, data map[string]any) *orderedTrigger {
	if t != TriggerOnCardEnter || !e.pledgeReady("banner") || card == nil || card.OwnerID != 0 || !card.Card.IsCompanion() || !boolFromData(data, "from_hand") {
		return nil
	}
	return &orderedTrigger{source: e.State.Players[0].Hero, label: "执旗 · " + card.Card.Name, run: func() {
		if e.pledgeReady("banner") && e.findUnitByInstanceID(card.InstanceID) == card {
			e.spendPledge(card)
		}
	}}
}

func (e *Engine) pledgeHeal(card *CardInstance) {
	if e.pledgeReady("mercy") && card.OwnerID == 0 && card.Card.IsCompanion() && card.CurrentLife > 0 && e.findUnitByInstanceID(card.InstanceID) == card {
		e.spendPledge(card)
	}
}

func (e *Engine) pledgeSpell(spell *SpellCast) {
	if !e.pledgeReady("beacon") || spell.AttackerID != 0 || spell.Skill == nil || !isCombatSpellCard(spell.Skill.Card) {
		return
	}
	e.spendPledge(physicalSpellSource(spell.Skill))
}

func (e *Engine) spendPledge(target *CardInstance) {
	a := e.adventure
	a.triggered = true
	a.uses++
	p := e.State.Players[0]
	msg := content.Book.Oaths[a.Oath].Name + " · " + target.Card.Name
	reset := func() {
		if target.IsHorizontal && e.canResetCard(target) {
			e.resetCard(target)
			msg += " 重置"
		}
	}
	grow := func() { e.gainLife(target, 1, p.Hero); msg += " 生命+1" }
	light := func(n int) { p.Elements[model.ElementLight] += n; msg += fmt.Sprintf(" 光+%d", n) }
	switch a.Oath {
	case "banner":
		reset()
		if a.Rank >= 2 {
			grow()
		}
	case "mercy":
		grow()
		if a.Rank >= 2 {
			light(2)
		}
		if a.Rank >= 3 {
			reset()
		}
	case "beacon":
		if a.Rank >= 2 && slices.Contains(p.Skills[:], target) {
			reset()
		}
		if a.Rank >= 3 {
			light(3)
		} else {
			light(1)
		}
	}
	if a.Rank >= 3 {
		if len(p.Deck) > 0 {
			msg += " 抽1"
		}
		e.drawCards(0, 1)
	}
	e.growthEvent("oath", target, msg)
}
