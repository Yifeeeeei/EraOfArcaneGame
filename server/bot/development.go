package bot

import "eraofarcane/game"

// Load measures permanent capacity, even after tapping. Liquid counts only
// elements in the pool and sources the player can actually tap now.
type development struct {
	Load, Liquid, Peak, Companions, IdleRounds int
	Committed                                  bool
}

type developmentHistory struct {
	round, peak, highLoad, highWidth, lastProgress int
	committed                                      bool
}

// A spell can remove shield even when the impact preview shows no life
// loss. Its value is shared by the whole area, once per spell.
func shieldPressure(s state, target game.DecisionTarget) int {
	if s.Opponent.Shield <= 0 || target.Damage <= 0 || len(target.Impacts) == 0 {
		return 0
	}
	return 12 * min(s.Opponent.Shield, target.Damage)
}

func currentEconomy(s state, opts map[string]game.DecisionCard) development {
	d := development{Liquid: sum(s.You.Elements)}
	for _, c := range s.You.field() {
		if c == nil {
			continue
		}
		if c.Type == "伙伴" {
			d.Companions++
		}
		load := sum(c.Gain)
		d.Load += load
		o := opts[c.ID]
		if !o.CanConsume {
			continue
		}
		gain := load
		if o.ConsumeGain != nil {
			gain = sum(o.ConsumeGain)
		}
		if c.Type == "人物" && s.HeroConsumeLimited {
			gain = min(gain, (load+1)/2)
		}
		d.Liquid += gain
	}
	return d
}

// Observe only our own main phase. A payment, reset, defense or temporary
// loss of income must not send a developed deck back to its opening plan.
func (p *Policy) development(s state, opts map[string]game.DecisionCard) development {
	h := &p.growth
	if h.round != s.Number {
		h.round, h.peak = s.Number, 0
	}
	d := currentEconomy(s, opts)
	d.Committed = h.committed
	if h.lastProgress == 0 || d.Load > h.highLoad || d.Companions > h.highWidth {
		h.lastProgress = s.Number
		h.highLoad = max(h.highLoad, d.Load)
		h.highWidth = max(h.highWidth, d.Companions)
	}
	h.peak = max(h.peak, d.Liquid)
	d.Peak, d.IdleRounds = h.peak, s.Number-h.lastProgress
	return d
}

func (p *Policy) commitOffense() { p.growth.committed = true }

// EconomySnapshot describes the acting player's resources before a move.
// Only the local bot-match trace requests it. Ready excludes future resets.
type EconomySnapshot struct {
	Card     string `json:"card,omitempty"`
	Pending  string `json:"pending,omitempty"`
	Load     int    `json:"load"`
	Ready    int    `json:"ready"`
	Partners int    `json:"partners"`
	Hand     int    `json:"hand"`
	Deck     int    `json:"deck"`
	Life     int    `json:"life"`
}

func economyBefore(s state, opts map[string]game.DecisionCard, move game.ActionMessage) EconomySnapshot {
	d := currentEconomy(s, opts)
	snapshot := EconomySnapshot{
		Load: d.Load, Ready: d.Liquid, Partners: d.Companions,
		Hand: len(s.You.Hand), Deck: s.You.DeckCount,
	}
	if s.You.Hero != nil {
		snapshot.Life = s.You.Hero.Life
	}
	if s.Pending != nil {
		snapshot.Pending = s.Pending.Type
	}
	id := text(move.Data["instance_id"])
	if id == "" {
		id = text(move.Data["attacker_id"])
	}
	if c := s.You.find(id); c != nil {
		snapshot.Card = c.Number
	}
	return snapshot
}
