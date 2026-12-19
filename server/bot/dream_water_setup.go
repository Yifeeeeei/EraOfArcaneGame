package bot

import "eraofarcane/game"

func (d dreamPosition) guardPriority() int {
	if d.guardActive || d.spellDamage == 0 {
		return 0
	}
	heroLife := 6
	if d.You.Hero != nil {
		heroLife = d.You.Hero.Life - d.You.Hero.Statuses[game.StatusBurn]
	}
	switch {
	case d.spellDamage >= 3, d.spellDamage >= heroLife, d.spellDamage >= 2 && d.pressure > d.defense:
		return 850 + 15*min(5, d.spellDamage)
	case d.spellDamage >= 2 && (heroLife <= 4 || d.directDamage > 0):
		return 770
	}
	return 0
}

func (d dreamPosition) heroNeedsCover() bool {
	hero := d.You.Hero
	if hero == nil {
		return false
	}
	life := hero.Life - hero.Statuses[game.StatusBurn]
	if d.directDamage > 0 && d.directDamage >= life-2 {
		return true
	}
	return d.spellDamage > 0 && d.spellDamage >= life && d.pressure > d.defense && !d.guardActive
}

func (d dreamPosition) mindDiscountsInHand() (count, setupWater int) {
	for _, c := range d.You.Hand {
		if c == nil {
			continue
		}
		if c.Number == dreamSpring || c.Number == dreamMirror && c.CanPlace {
			count++
			setupWater += c.Cost["水"]
		}
	}
	return
}

func (d dreamPosition) readyToLearnMind() bool {
	if d.nextWater < 7 || d.heroNeedsCover() && d.directDamage+d.spellDamage >= 4 {
		return false
	}
	discounts, setup := d.mindDiscountsInHand()
	if discounts == 0 {
		return false
	}
	// Discounts that can be played immediately do not compete with next
	// turn's activation and casting budget.
	learn := 6
	if mind := dawnFind(d.You.Pool, dreamMind); mind != nil {
		learn = mind.LearnCost["水"]
	}
	setup = max(0, setup-max(0, d.available["水"]-learn))
	use := max(0, 3-discounts)
	for _, c := range d.You.field() {
		if c != nil && d.usableRefresh(c) && d.nextWater >= setup+2*use+dreamRefreshExpense(c) {
			return true
		}
	}
	for _, c := range d.You.Hand {
		if c != nil && (c.Number == dreamMage || c.Number == dreamWendy) &&
			d.nextWater >= setup+c.Cost["水"]+2*use+dreamRefreshExpense(c) &&
			len(d.You.units()) < 9 {
			return true
		}
	}
	if dawnFind(d.You.Skills, dreamWave) != nil {
		for _, c := range d.You.Skills {
			if dreamStarter(c) && d.nextWater >= setup+2*use+4 {
				return true
			}
		}
	}
	return false
}

func (d dreamPosition) usableRefresh(c *card) bool {
	if c.Statuses[game.StatusPetrify] > 0 || c.Position != nil && c.Life <= c.Statuses[game.StatusBurn] {
		return false
	}
	switch c.Number {
	case dreamWendy:
		return true
	case dreamMage:
		return !c.UltimateUsed
	case dreamWand:
		return !c.Horizontal || c.Statuses[game.StatusFreeze] == 0
	}
	return false
}

func dreamRefreshExpense(c *card) int {
	if c.Number == dreamWendy {
		return 2
	}
	return 0
}

func (d dreamPosition) searchValue(c *card) int {
	base := dreamHandValue(d.state, c)
	discounts, _ := d.mindDiscountsInHand()
	switch c.Number {
	case dreamGuard:
		if d.guardPriority() > 0 && max(d.available["水"], d.nextWater) >= c.Cost["水"] {
			return base + 115
		}
		return base - 60
	case dreamFish:
		if d.You.Hero != nil && d.You.Hero.Position != nil && d.You.front() >= d.You.Hero.Position.Row && d.pressure > 0 {
			base += 40
		}
		if d.nextWater < 8 {
			base += 55
		}
	case dreamAria:
		if d.nextWater < 10 && dawnFind(d.You.Equipment, dreamAria) == nil {
			base += 65
		}
	case dreamWolf, dreamMammoth, dreamMermaid, dreamPrince:
		if d.nextWater < 8 {
			base += 32
		}
		if c.Number == dreamMermaid && ownTurn(d.state) <= 3 {
			if pos, ok := d.placement(c); ok && dreamNeighbors(d.You, pos) == 0 {
				base += 28
			}
		}
	case dreamSpring, dreamMirror:
		if discounts == 0 || !d.discounted() {
			base += 40
		}
	case dreamMage, dreamWendy, dreamWand:
		if discounts > 0 || d.discounted() {
			base += 60
		}
	case dreamAntimage:
		if d.nextWater >= 8 && (d.mind != nil || discounts > 0) {
			base += 55
		}
	}
	return base
}
