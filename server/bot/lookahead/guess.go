package lookahead

import (
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"slices"
	"sort"
)

type match struct {
	deck  *bot.KnownDeck
	score float64
}

func seenCards(p map[string]any) map[string]int {
	seen := map[string]int{}
	ids := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, item := range x {
				walk(item)
			}
		case map[string]any:
			n, _ := x["number"].(string)
			id, _ := x["instance_id"].(string)
			if n != "" && !ids[id] {
				ids[id] = true
				seen[n]++
			}
			walk(x["under_cards"])
			walk(x["bound_skills"])
		}
	}
	for _, zone := range []string{"units", "terrain", "skills", "equipment", "graveyard", "revealed_hand"} {
		walk(p[zone])
	}
	return seen
}

// rank orders known decks by how well they explain the opponent's public cards.
func rank(opponent map[string]any) []match {
	seen := seenCards(opponent)
	hero := ""
	if h, ok := opponent["hero"].(map[string]any); ok {
		hero, _ = h["number"].(string)
	}
	category := element(hero)
	var out []match
	for i := range bot.KnownDecks {
		d := &bot.KnownDecks[i]
		m := match{deck: d}
		if d.Hero == hero {
			m.score += 6
		} else if element(d.Hero) != category {
			continue
		}
		have := map[string]int{}
		for _, list := range [][]string{d.Main, d.Skills, d.Extra} {
			for _, n := range list {
				have[n]++
			}
		}
		for n, count := range seen {
			if n == hero {
				continue
			}
			if have[n] > 0 {
				m.score += 2 * float64(min(count, have[n]))
			} else {
				m.score -= 1.5
			}
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	return out
}

func without(list []string, seen map[string]int) []string {
	left := map[string]int{}
	for k, v := range seen {
		left[k] = v
	}
	var out []string
	for _, n := range list {
		if left[n] > 0 {
			left[n]--
			continue
		}
		out = append(out, n)
	}
	return out
}

// guess samples hidden zones. variant rotates through equally plausible decks.
func guess(opponent map[string]any, ranked []match, ownExtra []string, variant int) game.PlanningGuess {
	g := game.PlanningGuess{OwnExtra: ownExtra, Seed: int64(variant)*7919 + 17}
	var pool []match
	for _, m := range ranked {
		if len(pool) < 4 && m.score >= ranked[0].score-4 {
			pool = append(pool, m)
		}
	}
	if len(pool) == 0 {
		return g
	}
	d, seen := pool[variant%len(pool)].deck, seenCards(opponent)
	g.EnemyCards, g.EnemyPool, g.EnemyExtra = without(d.Main, seen), without(d.Skills, seen), without(d.Extra, seen)
	if d.Hero == "4511003" { // 蕾曦娅 enters by turning 希望呼唤 into 团结的希望
		pool := g.EnemyPool[:0:0]
		for _, n := range g.EnemyPool {
			if n != "3521007" {
				pool = append(pool, n)
			}
		}
		if slices.Contains(d.Skills, "3521007") && seen["3501001"] == 0 {
			pool = append(pool, "3501001")
		}
		g.EnemyPool = pool
		g.EnemyExtra = without(g.EnemyExtra, map[string]int{"3501001": 1})
	}
	return g
}

func element(hero string) string {
	if c := cards.PlayableCardDB[hero]; c != nil {
		return c.Category
	}
	return ""
}

// opponentPolicy answers for an opponent in the playouts.
func opponentPolicy(id string) *bot.Policy {
	if plan := bot.PlanFor(id); plan != nil {
		return bot.NewPlanned(plan)
	}
	if id == "" {
		return bot.NewGeneric()
	}
	return bot.NewRefined(id)
}
