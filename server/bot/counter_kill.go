package bot

import "eraofarcane/game"

// Some defences strike back when they succeed. One that ends the game is worth
// more than anything the attack itself threatens.
var counterDamage = map[string]int{
	"2121109": 2, // 唤灵术卷轴 烈焰犬
	"3121101": 1, // 唤灵术 火蛇
	"3221102": 1, // 唤灵术 蛟龙
}

const fireBacklash = "3121013" // 烈焰反噬 burns the hero, wherever it stands

func (p *Policy) counterKill(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	hero := s.Opponent.Hero
	if hero == nil || hero.Position == nil || hero.Life > 2 || s.Mode == game.ModeTeams || hero.Statuses["防止致命"] > 0 || s.Opponent.warded() {
		return Decision{}, false
	}
	open := !hero.Stealth && hero.Position.Row <= s.Opponent.front()
	best, found := 10000, false
	var out Decision
	eachDefense(availableDefenseSources(s, opts), func(main *card, boosts []string, cost map[string]int, power int) {
		price := 4*sum(cost) + 8*len(boosts)
		kills := open && counterDamage[main.Number] >= hero.Life
		if main.Number == fireBacklash && hero.Life <= hero.Statuses[game.StatusBurn]+1 {
			kills = true
			price += 1000 // the burn waits for the end of the turn
		}
		if !kills || power < s.defensePower() || price >= best {
			return
		}
		pay, sources, ok := defensivePayment(s, opts, cost, true)
		if !ok {
			return
		}
		move := defenseAction(main, boosts, sources, pay)
		if !p.blocked[Fingerprint(move)] {
			best, out, found = price, Decision{move, "防御成功的反击可以直接打死对方主角"}, true
		}
	})
	return out, found
}
