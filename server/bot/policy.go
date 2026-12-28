package bot

import (
	"encoding/json"
	"eraofarcane/game"
	"fmt"
)

type intent struct {
	move   game.ActionMessage
	cost   map[string]int
	score  int
	reason string
}

func (p *Policy) Next(observation game.DecisionObservation) (Decision, bool, error) {
	var s state
	if err := json.Unmarshal(observation.State, &s); err != nil {
		return Decision{}, false, err
	}
	s.IncomingBurn = observation.IncomingBurn
	s.EnemyDefensePower = observation.EnemyDefensePower
	if s.Spell != nil && observation.RequiredDefensePower > 0 {
		s.Spell.Required = observation.RequiredDefensePower
	}
	for _, player := range []*player{&s.You, &s.Opponent} {
		for _, c := range append(append(append(player.field(), player.Hand...), player.spells()...), player.Pool...) {
			if c != nil {
				o := observation.Cards[c.ID]
				c.Aura = o.HasAura
				c.Drawn = o.DrawnThisTurn
				c.Temporary = o.DiscardAtEnd
			}
		}
	}
	if s.Phase == "game_over" || s.You.Defeated {
		return Decision{}, false, nil
	}
	if s.DrawOffer == s.Opponent.ID {
		revision := s.Revision
		return Decision{game.ActionMessage{Action: "respond_draw_offer", Data: map[string]any{"accept": false}, ExpectedRevision: &revision}, "练习对手继续对战，婉拒和局请求"}, true, nil
	}
	if s.Number != p.turn {
		p.turn = s.Number
		p.steps = 0
		p.blocked = map[string]bool{}
	}
	var d Decision
	if s.Phase == "mulligan" {
		if s.You.ID < len(s.Mulligan) && s.Mulligan[s.You.ID] {
			return Decision{}, false, nil
		}
		keep := p.riverKeep(s)
		reason := "检查早期负载与本关关键伙伴"
		d = Decision{action("mulligan", map[string]any{"keep": keep}), fmt.Sprintf("%s，保留=%t", reason, keep)}
	} else {
		if s.Decision != s.You.ID && !(s.Mode == game.ModeTeams && s.Phase == "main" && s.CanAct) {
			return Decision{}, false, nil
		}
		switch s.Phase {
		case "waiting_action":
			d = p.choose(s, observation.Cards)
		case "defense_window":
			if s.Mode == game.ModeTeams && s.Spell != nil && s.Spell.TargetPlayer != s.You.ID {
				d = Decision{action("no_defend", nil), "AI 只处理自己战场的防御"}
			} else {
				d = p.riverDefend(s, observation.Cards)
			}
		case "main":
			d = p.riverMain(s, observation.Cards)
		default:
			return Decision{}, false, nil
		}
	}
	if d.Action.Action == "" {
		return Decision{}, false, nil
	}
	if s.Mode == game.ModeTeams && (d.Action.Action == "attack" || d.Action.Data["target_type"] == "unit" || d.Action.Data["target_type"] == "area") {
		if _, ok := d.Action.Data["target_owner"]; !ok {
			d.Action.Data["target_owner"] = float64(s.Opponent.ID)
		}
	}
	p.steps++
	revision := s.Revision
	d.Action.ExpectedRevision = &revision
	return d, true, nil
}
func targetScore(c *card, s state, damage int, pegasus, wind bool) int {
	score := 300
	if c.Type == "人物" {
		score = 420
		if damage >= c.Life {
			score = 1100
		}
	}
	if c.Position != nil && c.Position.Row == s.Opponent.front() {
		score += 20
	}
	if c.Type != "人物" && damage >= c.Life {
		score += 45
	}
	if wind && c.Type != "人物" && c.Life == 1 && c.Position.Row > s.Opponent.front() {
		score = 475
	}
	if pegasus {
		if c.Number == "1511003" {
			score = 650
		} else {
			// A nominal lethal attack is still prevented by the public aura.
			score = min(score, 100)
		}
	}
	return score
}

func placement(s state, c *card, devour []string) (game.Position, bool) {
	removed := map[string]bool{}
	for _, id := range devour {
		removed[id] = true
	}
	var positions []game.Position
	if c.Number == "1111001" || c.Attack > 0 {
		positions = []game.Position{{Col: 1, Row: 0}, {Col: 0, Row: 0}, {Col: 2, Row: 0}}
	}
	if c.Number == "1121014" {
		positions = append(positions, game.Position{Col: 0, Row: 0}, game.Position{Col: 2, Row: 0})
	}
	for _, pos := range []game.Position{{Col: 0, Row: 2}, {Col: 2, Row: 2}, {Col: 1, Row: 2}, {Col: 0, Row: 1}, {Col: 2, Row: 1}, {Col: 0, Row: 0}, {Col: 2, Row: 0}, {Col: 1, Row: 0}} {
		positions = append(positions, pos)
	}
	for _, pos := range positions {
		old := s.You.Units[pos.Col][pos.Row]
		if old != nil && !removed[old.ID] {
			continue
		}
		if c.Number == "1021102" && buffTarget(s, pos) == nil {
			continue
		}
		return pos, true
	}
	return game.Position{}, false
}
func buffTarget(s state, pos game.Position) *card {
	var best *card
	for _, c := range s.You.units() {
		if c.Type == "人物" {
			continue
		}
		dx := c.Position.Col - pos.Col
		if dx < 0 {
			dx = -dx
		}
		dy := c.Position.Row - pos.Row
		if dy < 0 {
			dy = -dy
		}
		if dx+dy != 1 {
			continue
		}
		if best == nil || c.Position.Row < best.Position.Row {
			best = c
		}
	}
	return best
}
