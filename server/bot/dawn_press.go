package bot

import "eraofarcane/game"

// pressMoves casts 破晓 every turn even
// into a full defence, because stopping it costs the defender every spell and
// the energy of the next turn, then follow with 福音 and with companions that
// can attack without killing. A plan switches it on with "press".
func (p *Policy) pressMoves(d dawnPosition, moves *dawnMoves) {
	if p.plan == nil || p.plan.Press <= 0 {
		return
	}
	// Companions first: a spell learned only to defend waits for spare energy,
	// unless the hero is in danger now.
	if !d.heroAtRisk() {
		for i := range *moves {
			m := &(*moves)[i]
			if c := dawnFind(d.You.Pool, dawnMoon); m.move.Action == "learn_skill" {
				id := text(m.move.Data["instance_id"])
				b, h := dawnFind(d.You.Pool, dawnBarrier), dawnFind(d.You.Pool, dawnShelter)
				if c != nil && c.ID == id || b != nil && b.ID == id || h != nil && h.ID == id {
					m.score = min(m.score, 330)
				}
			}
		}
	}
	// 日轮法师 stands 破晓 up again, whether the first cast was stopped or not.
	if w := dawnFind(d.You.units(), dawnSunwheel); w != nil && d.options[w.ID].CanUltimate && d.dawn != nil && d.dawn.Horizontal &&
		d.options[d.dawn.ID].CanCastAfterReset && d.worthAgain() {
		moves.add(action("use_ability", map[string]any{"instance_id": w.ID, "ability_type": "ultimate"}), nil, p.plan.Press+100, "重置破晓，再打一次")
	}
	for _, c := range d.You.Skills {
		if c == nil || c.Sorcery || !d.options[c.ID].CanCast || c.Number != dawnSpell && c.Number != dawnGospel {
			continue
		}
		for _, t := range d.options[c.ID].Targets {
			v := d.damageValue(t.Impacts)
			if v.points <= 0 || c.Number == dawnGospel && t.Power <= d.enemyDefense {
				continue
			}
			score := p.plan.Press + min(60, v.points/2)
			if c.Number == dawnGospel {
				if d.dawn != nil && d.options[d.dawn.ID].CanCast {
					continue // 破晓 first
				}
				score += 20
			}
			if d.payable(t.Cost) {
				moves.add(dawnCast(c, t, nil, nil), t.Cost, score, "持续施压："+c.Name)
			} else if c.Number == dawnGospel {
				if move, ok := d.consumeForGospel(t); ok {
					moves.add(move, nil, score, "福音：用光辉伙伴减费")
				}
			}
		}
	}
	for _, c := range d.You.units() {
		if c.Attack <= 0 {
			continue
		}
		o := d.options[c.ID]
		if _, paid := payment(d.state, d.You.Elements, o.DirectAttackCost); !paid {
			continue
		}
		for _, pos := range o.AttackTargets {
			u := d.Opponent.Units[pos.Col][pos.Row]
			if u == nil || u.Statuses["防止致命"] > 0 && u.Life <= c.Attack && u.Type != "人物" {
				continue
			}
			if v := d.damageValue([]game.DecisionImpact{{InstanceID: u.ID, Damage: c.Attack}}); v.points > 0 {
				moves.add(action("attack", map[string]any{"attacker_id": c.ID, "target_col": pos.Col, "target_row": pos.Row}), o.DirectAttackCost,
					p.plan.Press+30+min(60, v.points/2), "直接攻击")
			}
		}
	}
}

// worthAgain reports whether a second 破晓 this turn can be paid and hurts.
func (d dawnPosition) worthAgain() bool {
	for _, t := range d.options[d.dawn.ID].Targets {
		if d.damageValue(t.Impacts).points > 0 && d.payable(t.Cost) {
			return true
		}
	}
	return false
}
