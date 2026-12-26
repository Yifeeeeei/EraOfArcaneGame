package lookahead

import (
	"eraofarcane/bot"
	"eraofarcane/game"
	"fmt"
	"maps"
)

// picture is what matters after a play besides energy and temporary bonuses.
type picture struct {
	board    string
	hand     int
	elements map[string]int
	mods     map[string]bool // true: used up by a play; false: works all turn, so its use cannot be seen
}

// look ignores the card that acts and whether our own cards are tapped.
func look(e *game.Engine, me int, source any) picture {
	p := picture{elements: maps.Clone(e.State.Players[me].Elements), mods: map[string]bool{}}
	for seat, ps := range e.State.Players {
		if ps == nil {
			continue
		}
		p.board += fmt.Sprint("|", seat, ps.Shield, len(ps.Deck), len(ps.SkillPool))
		if seat != me {
			p.board += fmt.Sprint(" hand", len(ps.Hand), ps.Elements, len(ps.TempModifiers))
		}
		cards := append([]*game.CardInstance{ps.Hero}, ps.Skills[:]...)
		cards = append(cards, ps.Equipment[:]...)
		for i := range ps.Units {
			cards = append(append(cards, ps.Units[i][:]...), ps.Terrain[i][:]...)
		}
		for _, c := range cards {
			if c == nil || c.InstanceID == source {
				continue
			}
			p.board += fmt.Sprint(" ", c.InstanceID, c.CurrentLife, c.CurrentAttack, c.PowerBonus, c.AttackBonus, c.TurnAttackBonus,
				c.Statuses, c.ElementsGainBonus, c.ElementsGainSet, len(c.BoundSkills), c.Position)
			if seat != me {
				p.board += fmt.Sprint(c.IsHorizontal)
			}
		}
	}
	for _, c := range e.State.Players[me].Hand {
		if c != nil && c.InstanceID != source {
			p.hand++
		}
	}
	for _, m := range e.State.Players[me].TempModifiers {
		p.mods[m.ID] = m.RemainingUses > 0
	}
	return p
}

// wasted reports a play the rest of the turn would get nothing from: an
// ultimate no attack follows, or a play that only gives energy or a bonus
// for this turn when none of it is used before the turn ends. It knows no
// card names. before was taken just ahead of the last step; e has made it.
func wasted(before picture, e *game.Engine, me int, policy *bot.Policy, m game.PlanningMove) (waste bool) {
	last := m.Steps[len(m.Steps)-1]
	if last.Action != "use_ability" && last.Action != "use_item" && last.Action != "cast_spell" || e.State.PendingAction != nil || e.State.PendingSpell != nil {
		return false
	}
	source := last.Data["instance_id"]
	strike := false
	if last.Data["ability_type"] == "ultimate" {
		for _, c := range append([]*game.CardInstance{e.State.Players[me].Hero}, e.State.Players[me].Equipment[:]...) {
			strike = strike || c != nil && c.InstanceID == source && bot.NeedsStrike(c.Card.Number)
		}
	}
	after := look(e, me, source)
	gained, mods := map[string]int{}, map[string]bool{}
	if after.board == before.board && after.hand == before.hand {
		for el, n := range after.elements {
			if n > before.elements[el] {
				gained[el] = n - before.elements[el]
			}
		}
		for id, counted := range after.mods {
			if _, old := before.mods[id]; old {
				continue
			}
			if !counted && !strike {
				return false
			}
			mods[id] = true
		}
	}
	if !strike && len(gained) == 0 && len(mods) == 0 {
		return false
	}
	defer func() {
		if recover() != nil {
			waste = false
		}
	}()
	e = e.PlanningClone(1)
	p, turn := policy.Clone(), e.State.TurnNumber
	live := func() map[string]bool {
		l := map[string]bool{}
		for _, x := range e.State.Players[me].TempModifiers {
			l[x.ID] = true
		}
		return l
	}
	for range 120 {
		if e.State.Phase == game.PhaseGameOver {
			return false
		}
		left := maps.Clone(e.State.Players[me].Elements)
		seat, by := e.PlanningDecider(), p
		if seat < 0 {
			return false
		}
		if seat != me {
			by = bot.NewGeneric()
		}
		a, ok, err := policyStep(e, seat, by)
		if err != nil || a.Action == "" {
			return false
		}
		if strike && ok && seat == me && a.Action == "cast_spell" {
			return false
		}
		over := ok && a.Action == "end_turn" || e.State.CurrentTurn != me || e.State.TurnNumber != turn
		now := live()
		for id := range mods {
			// Used before the end, or still there for a later turn.
			if now[id] == over {
				return false
			}
		}
		if over {
			for el, n := range gained {
				if left[el] < n {
					return false
				}
			}
			return true
		}
	}
	return false
}

// overkill reports a big one-shot attack card aimed at a companion that a much
// smaller hit would kill. The policy may still pick it when it is worth it.
func overkill(e *game.Engine, me int, m game.PlanningMove) bool {
	last := m.Steps[len(m.Steps)-1]
	// Scrolls are cast from the hand; the two layers name that differently.
	if last.Action != "use_item" && last.Action != "cast_spell" || last.Data["target_type"] != "unit" || len(e.State.Players) != 2 {
		return false
	}
	col, ok1 := whole(last.Data["target_col"])
	row, ok2 := whole(last.Data["target_row"])
	if !ok1 || !ok2 || col < 0 || col > 2 || row < 0 || row > 2 {
		return false
	}
	u := e.State.Players[1-me].Units[col][row]
	if u == nil || u.Card.IsHero() {
		return false
	}
	for _, c := range e.State.Players[me].Hand {
		if c != nil && c.InstanceID == last.Data["instance_id"] {
			return c.Card.Attack >= 3 && u.CurrentLife <= c.Card.Attack-2
		}
	}
	return false
}

const child = "1521102" // 神圣之子: its first extra life also gives it a load

// healerTooEarly reports a companion that heals on entering while 神圣之子 could
// be played first and gain from it. The samples are too few to see one load.
func healerTooEarly(e *game.Engine, me int, m game.PlanningMove) bool {
	if len(m.Steps) == 0 {
		return false
	}
	ps := e.State.Players[me]
	number := func(a game.ActionMessage) string {
		for _, c := range ps.Hand {
			if c != nil && a.Action == "summon" && c.InstanceID == a.Data["instance_id"] {
				return c.Card.Number
			}
		}
		return ""
	}
	if n := number(m.Steps[len(m.Steps)-1]); n != "1521006" && n != "1521103" {
		return false
	}
	for _, col := range ps.Units {
		for _, c := range col {
			if c != nil && c.Card.Number == child && !c.UltimateUsed {
				return false
			}
		}
	}
	for _, o := range e.PlanningMoves(me) {
		if len(o.Steps) > 0 && number(o.Steps[len(o.Steps)-1]) == child {
			return true
		}
	}
	return false
}

// storedCharge reports the use of a counter on an energy item.
func storedCharge(e *game.Engine, me int, a game.ActionMessage) bool {
	if a.Action != "use_ability" || a.Data["ability_type"] != "per_turn" {
		return false
	}
	for _, c := range e.State.Players[me].Equipment {
		if c != nil && c.InstanceID == a.Data["instance_id"] {
			return bot.StoredEnergy(c.Card.Number) != nil
		}
	}
	return false
}

// canStrike reports a learned spell that can still attack this turn. Ending
// the turn is then the policy's decision alone: samples are too few to see
// what an attack takes from the opponent's next turn, and have passed whole
// turns only to save an ability the policy wanted to use up.
func canStrike(e *game.Engine, me int) bool {
	mine := map[string]bool{}
	for _, c := range e.State.Players[me].Skills {
		if c != nil && !c.IsHorizontal && c.Card.Attack > 0 {
			mine[c.InstanceID] = true
		}
	}
	for _, m := range e.PlanningMoves(me) {
		if mine[m.Card] && m.Kind == "spell" {
			return true
		}
	}
	return false
}

func whole(x any) (int, bool) {
	switch v := x.(type) {
	case int:
		return v, true
	case float64:
		return int(v), true
	}
	return 0, false
}
