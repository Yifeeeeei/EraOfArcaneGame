package bot

import (
	"eraofarcane/game"
	"maps"
)

// 九霄: marks are shuffled into the enemy deck, 九霄敕令 makes the enemy draw
// them and 九霄辉迹 or a hit by 神辉驭空 discards the hand, two damage each.
const (
	jiuMark     = "2001102"
	jiuEdict    = "3521111"
	jiuRadiance = "2511101"
	jiuHero     = "4511002" // also shuffles five 桎梏 into the enemy deck
	jiuPrompt   = "divine_radiance_reset_hand"
)

// jiuNote remembers the enemy hand before this turn's 九霄敕令: every card it
// gained since is a mark.
type jiuNote struct{ turn, before int }

// jiuMarks estimates the marks in the enemy hand and the chance that a card of
// the enemy deck is one, from public counts only.
func (p *Policy) jiuMarks(s state) (hand, share float64) {
	foe := s.Opponent
	base := 30
	if h := s.You.Hero; h != nil && h.Number == jiuHero {
		base = 35
	}
	total := foe.DeckCount + foe.HandCount + foe.ExileCount + len(foe.Graveyard) - base
	for _, c := range foe.units() {
		if c.Type != "人物" {
			total++
		}
	}
	for _, c := range foe.Equipment {
		if c != nil {
			total++
		}
	}
	for _, c := range foe.Graveyard {
		if c != nil && c.Number == jiuMark {
			total--
		}
	}
	known := 0
	if p.jiu.turn == s.Number && p.jiu.before > 0 {
		known = max(0, foe.HandCount-p.jiu.before)
	}
	hidden := foe.DeckCount + foe.HandCount - known
	if hidden <= 0 {
		return float64(known), 0
	}
	share = min(1, float64(max(0, total-known))/float64(hidden))
	return float64(known) + 0.6*share*float64(foe.HandCount-known), share // marks tend to be played early
}

// jiuxiao plays the kill when it is likely enough, and keeps the one discard
// for that moment.
func (p *Policy) jiuxiao(s state, opts map[string]game.DecisionCard) (Decision, bool) {
	foe := s.Opponent
	if p.encounter != "" || s.Mode == game.ModeTeams || foe.Hero == nil || p.steps > 85 {
		return Decision{}, false
	}
	var edict, worn, held *card
	for _, c := range s.You.Skills {
		if c != nil && c.Number == jiuEdict && opts[c.ID].CanCast {
			edict = c
		}
	}
	for _, c := range s.You.Equipment {
		if c != nil && c.Number == jiuRadiance && opts[c.ID].CanUltimate {
			worn = c
		}
	}
	for _, c := range s.You.Hand {
		if c != nil && c.Number == jiuRadiance && opts[c.ID].CanUseItem && (c.CanPlace || len(c.ReplacementIDs) > 0) {
			held = c
		}
	}
	if worn == nil && held == nil {
		return Decision{}, false
	}
	marks, share := p.jiuMarks(s)
	need := float64(foe.Hero.Life)
	if edict != nil {
		cost := opts[edict.ID].UseCost
		if worn == nil {
			cost = plus(cost, held.Cost)
		}
		move := action("cast_spell", map[string]any{"instance_id": edict.ID, "target_type": "none"})
		if _, ok := p.fund(s, opts, move, cost); ok && !p.blocked[Fingerprint(move)] && 2*(marks+share*float64(min(5, foe.DeckCount))) >= need-1 {
			if next, ok := p.fund(s, opts, move, opts[edict.ID].UseCost); ok {
				if next.Action == "cast_spell" {
					p.jiu = jiuNote{s.Number, max(1, foe.HandCount)}
				}
				return Decision{next, "九霄敕令：先让对手抽出印记"}, true
			}
		}
	}
	if 2*marks >= need-0.5 {
		if worn != nil {
			move := action("use_ability", map[string]any{"instance_id": worn.ID, "ability_type": "ultimate"})
			if !p.blocked[Fingerprint(move)] {
				return Decision{move, "九霄辉迹：弃掉印记斩杀"}, true
			}
		} else {
			replace := ""
			if !held.CanPlace {
				replace = held.ReplacementIDs[0]
			}
			move := action("equip", map[string]any{"instance_id": held.ID, "replace_id": replace})
			if next, ok := p.fund(s, opts, move, held.Cost); ok && !p.blocked[Fingerprint(move)] {
				return Decision{next, "装备九霄辉迹准备斩杀"}, true
			}
		}
	}
	return Decision{}, false
}

// jiuHold hides the discard from the ordinary play until it kills.
func jiuHold(s state, opts map[string]game.DecisionCard) map[string]game.DecisionCard {
	for _, c := range s.You.Equipment {
		if c != nil && c.Number == jiuRadiance && opts[c.ID].CanUltimate {
			opts = maps.Clone(opts)
			o := opts[c.ID]
			o.CanUltimate = false
			opts[c.ID] = o
		}
	}
	return opts
}

// jiuChoice decides whose hand a hit by 神辉驭空 discards and refills.
func (p *Policy) jiuChoice(s state) (Decision, bool) {
	pa := s.Pending
	if pa == nil || pa.Type != jiuPrompt || !p.generic() && p.plan == nil {
		return Decision{}, false
	}
	pick := "player:own"
	if marks, _ := p.jiuMarks(s); marks >= 1 || len(s.You.Hand) > 4 {
		pick = "player:opponent"
	}
	move := action("resolve_action", map[string]any{"selected": []string{pick}, "decision_id": pa.ID, "payment": map[string]int{}})
	return Decision{move, "神辉驭空：选择弃牌的玩家"}, !p.blocked[Fingerprint(move)]
}
