package bot

import (
	"eraofarcane/game"
	"sort"
	"strings"
)

// The opening tables cover turns one through three inclusive. They adjust
// ratings, never the cards, printed costs or the authoritative legal choices.
func planStage(s state) int {
	if ownTurn(s) <= 3 {
		return 0
	}
	return 1
}
func planRating(s state, c *card) int {
	if n, ok := contenderNotes[c.Number]; ok {
		return n[planStage(s)] - 5
	}
	return 0
}
func (plan *contenderPlan) w(i int) int { return int(plan.weights[i]) }
func (plan *contenderPlan) liking(s state, c *card) int {
	return plan.offsets[c.Number][planStage(s)] + plan.w(1)*planRating(s, c)
}
func planLoad(p player) int {
	load := 0
	for _, u := range p.field() {
		if u != nil {
			load += sum(u.Gain)
		}
	}
	return load
}
func (plan *contenderPlan) body(s state, c *card) int {
	g := sum(c.Gain)
	score := plan.w(0) + plan.liking(s, c) + plan.w(2)*g + plan.w(3)*min(2, g)*max(0, plan.w(6)-planLoad(s.You))
	score += plan.w(4)*max(c.Attack, 0) + 3*min(4, c.Life) - plan.w(5)*sum(c.Cost)
	if !c.Equipment && (c.HasPerTurn || c.HasPrayer || c.Aura || len(c.Bound) > 0) {
		score += 14
	}
	return score
}

func (plan *contenderPlan) keepValue(s state, c *card) int {
	load := planLoad(s.You)
	score := 30 + 4*max(0, c.Attack) + 2*max(0, c.Power) + plan.liking(s, c)/2
	if g := sum(c.Gain); g > 0 {
		if load < 7 {
			score += 28 + 10*g - 5*sum(c.Cost)
		} else {
			score += 4 * g
		}
	}
	if strings.Contains(c.Tag, "传奇") {
		score += 12
	}
	if sum(c.Cost) > load+3 {
		score -= 14
	}
	return score
}

func (plan *contenderPlan) learnScores(d dawnPosition) map[string]int {
	attack, defense := 0, 0
	for _, u := range d.You.Skills {
		if u == nil {
			continue
		}
		if u.DefenseOnly {
			defense++
		} else if !u.Sorcery && u.Attack > 0 {
			attack++
		}
	}
	load := planLoad(d.You)
	scores := map[string]int{}
	if load < 3 && ownTurn(d.state) < 2 {
		return scores
	}
	for _, c := range d.You.Pool {
		if c == nil || !d.options[c.ID].CanLearn {
			continue
		}
		use := sum(d.options[c.ID].UseCost)
		if use > load+1 {
			continue
		}
		score := 0
		switch {
		case c.DefenseOnly:
			score = plan.w(16) + 6*c.Power - plan.w(17)*defense
		case c.Sorcery:
			score = plan.w(7) + 6
		default:
			score = plan.w(12) + plan.w(13)*c.Power + plan.w(14)*max(0, c.PrintedAttack) - 7*use - plan.w(15)*attack
			if c.Area != "" && c.Area != "single" {
				score += 15
			}
		}
		score += plan.liking(d.state, c) - 7*sum(c.LearnCost) - 6*max(0, plan.w(6)-load)
		if plan.purpose > 0 && coversNewThreat(d, c) {
			score += plan.purpose
		}
		scores[c.Number] = score
	}
	return scores
}

// brahma's purpose bonus compares the number of uncovered public threats
// before and after learning a candidate. No opponent hand or skill pool.
func coversNewThreat(d dawnPosition, c *card) bool {
	hero := d.Opponent.Hero
	if hero == nil || (hero.Category != "气" && hero.Category != "火") || !c.CanDefend || c.Power <= 0 {
		return false
	}
	var shields []int
	for _, u := range d.You.Skills {
		if u != nil && u.CanDefend && u.DefensePower > 0 {
			shields = append(shields, u.DefensePower)
		}
	}
	type attack struct{ cost, power int }
	var ready []attack
	for _, u := range d.Opponent.Skills {
		if u != nil && !u.Sorcery && !u.DefenseOnly && u.AttackPower > 0 {
			ready = append(ready, attack{sum(u.AttackCost), u.AttackPower})
		}
	}
	sort.SliceStable(ready, func(i, j int) bool { return ready[i].cost < ready[j].cost })
	load := planLoad(d.Opponent)
	var threats []int
	for _, a := range ready {
		load -= a.cost
		if load < 0 {
			break
		}
		threats = append(threats, a.power)
	}
	if ownTurn(d.state) >= 2 && load >= 3 && len(threats) < 4 {
		threats = append(threats, 3)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(threats)))
	missed := func(have []int) int {
		sort.Ints(have)
		n := 0
		for _, t := range threats {
			i := sort.SearchInts(have, t)
			if i < len(have) {
				have = append(have[:i], have[i+1:]...)
				continue
			}
			total := 0
			for _, v := range have {
				total += v
			}
			if total >= t {
				have = nil
			} else {
				n++
			}
		}
		return n
	}
	return missed(append([]int{c.Power}, shields...)) < missed(shields)
}

func (plan *contenderPlan) priority(d dawnPosition, v dawnDamageValue) int {
	if v.lethal {
		return 1600
	}
	score := plan.w(8) + min(350, int(plan.weights[9]*float64(v.points)))
	if h := d.Opponent.Hero; h != nil {
		score -= plan.patient[h.Number]
	}
	return score
}

func (plan *contenderPlan) damage(d dawnPosition, c *card, t game.DecisionTarget) dawnDamageValue {
	v := d.damageValue(t.Impacts)
	heroHit, best := false, 0
	for _, hit := range t.Impacts {
		u := d.Opponent.find(hit.InstanceID)
		if u == nil {
			continue
		}
		amount := min(u.Life, hit.Damage)
		best = max(best, amount)
		if u.Type == "人物" {
			if amount > 0 {
				heroHit = true
				scale := plan.w(22)
				if u.Life-amount <= 2 {
					scale = plan.w(24)
				}
				v.points += amount * (scale - 31)
			}
			v.points += 16 * min(3, hit.Burn)
		} else {
			v.points += 9 * min(u.Life, hit.Burn)
		}
		v.points += spellStatusLoss(u, hit, true) + 14*hit.EffectDamage
		if hit.Destroyed {
			v.points += 30 + 12*sum(u.Gain)
		}
	}
	if v.points == 0 {
		v.points = shieldPressure(d.state, t)
	}
	if c.Scroll && c.PrintedAttack >= 3 && !heroHit && !v.lethal {
		v.points -= 60 * max(0, c.PrintedAttack-best)
	}
	return v
}

func (p *Policy) contenderDefend(s state, opts map[string]game.DecisionCard) Decision {
	skip := Decision{action("no_defend", nil), "留存负载，暂不防御"}
	if s.Spell == nil {
		return skip
	}
	plan := &brahmaPlan
	if p.profile == AirAggroProfileID {
		plan = &stormPlan
	}
	risk, lethal := incomingSpellThreat(s, opts)
	for _, u := range s.You.units() {
		if hit := opts[u.ID].Incoming; hit != nil {
			if u.Type == "人物" {
				risk += plan.w(20)*hit.Damage + 14*min(2, hit.Burn)
			} else if sum(u.Gain) >= 3 && (hit.Destroyed || hit.Damage >= u.Life) {
				risk += 25
			}
		}
	}
	if !lethal {
		if p.profile == AirAggroProfileID {
			risk = p.coachDefend(s, opts, risk, plan.w(19))
		}
		if risk < plan.w(19) {
			return skip
		}
	}
	return p.singleMainDefense(s, opts, risk, skip)
}
