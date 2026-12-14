package adventure

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"eraofarcane/adventure/content"
	"eraofarcane/cards"
	"eraofarcane/game"
)

func apply(t *testing.T, s *Save, a Action) {
	t.Helper()
	if err := s.Apply(a); err != nil {
		t.Fatalf("%s at %s (%s %s, packs %v): %v", a.Action, s.Run.Stage, a.Node, a.ID, s.Run.Packs, err)
	}
}

func saved(t *testing.T, s *Save) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func reject(t *testing.T, s *Save, a Action) {
	t.Helper()
	before := saved(t, s)
	if err := s.Apply(a); err == nil || before != saved(t, s) {
		t.Fatalf("accepted or partially applied %s in %s", a.Action, s.Run.Stage)
	}
}

func newJourney(t *testing.T) *Save {
	t.Helper()
	if cards.PlayableCardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
	}
	s := new(Save)
	reject(t, s, Action{Action: "start", Hard: true})
	apply(t, s, Action{Action: "start"})
	return s
}

func inventory(r *Run) []string {
	all := slices.Concat(r.Main, r.Skills, r.Bag)
	slices.Sort(all)
	return all
}

func finish(t *testing.T, s *Save, outcome string, aided int) {
	t.Helper()
	if s.Run.Stage != "battle" {
		t.Fatalf("not in battle: %s", s.Run.Stage)
	}
	s.Room, s.Owner = "current match", "current owner"
	res := Result{Node: s.Run.Node, Result: outcome, Turns: 7, Life: 3, Aided: aided}
	s.Finish(res)
	if s.Room != "" || s.Owner != "" || !reflect.DeepEqual(s.Run.Last, &res) {
		t.Fatalf("match cleanup failed: %+v", s)
	}
	before := saved(t, s)
	s.Finish(res)
	if before != saved(t, s) {
		t.Fatal("duplicate result changed the save or rerolled an offer")
	}
}

func TestFinishIgnoresAnotherNodeAndAbandonedRoom(t *testing.T) {
	s := newJourney(t)
	apply(t, s, Action{Action: "enter", Node: "shoal"})
	s.Room, s.Owner = "this room", "this seat"
	before := saved(t, s)
	s.Finish(Result{Node: "altar", Result: "win"})
	if before != saved(t, s) {
		t.Fatal("foreign result changed the current encounter")
	}
	apply(t, s, Action{Action: "abandon"})
	before = saved(t, s)
	s.Finish(Result{Node: "shoal", Result: "win"})
	if before != saved(t, s) {
		t.Fatal("late result revived an abandoned run")
	}
	apply(t, s, Action{Action: "start"})
	if s.Seed != 0 || s.First != 0 || s.Room != "" || s.Owner != "" || len(s.Later) > 0 {
		t.Fatal("stale battle state after restart")
	}
}

func TestOathLocksAcrossRetryAndLegacySave(t *testing.T) {
	for id, oath := range content.Book.Oaths {
		s := newJourney(t)
		if ally := cards.PlayableCardDB[oath.Ally]; ally == nil || !ally.IsCompanion() || len(oath.Levels) != 3 {
			t.Fatalf("incomplete oath %q", id)
		}
		for _, p := range oath.Packs {
			if content.Book.Packs[p].Name == "" {
				t.Fatalf("unknown oath recommendation %s", p)
			}
		}
		reject(t, s, Action{Action: "enter", Node: "shoal", Oath: "unknown"})
		apply(t, s, Action{Action: "enter", Node: "shoal", Oath: id})
		finish(t, s, "loss", 0)
		apply(t, s, Action{Action: "retry"})
		for other := range content.Book.Oaths {
			if other != id {
				reject(t, s, Action{Action: "enter", Node: "shoal", Oath: other})
			}
		}
		apply(t, s, Action{Action: "enter", Node: "shoal"})
		if s.Run.Oath != id || s.Run.Rank != 1 {
			t.Fatal("oath did not survive retry")
		}
		apply(t, s, Action{Action: "abandon"})
		apply(t, s, Action{Action: "start"})
		if s.Run.Oath != "" || s.Run.Rank != 1 {
			t.Fatal("oath carried into a new journey")
		}
	}
	// An old map may have earned packs and victories before oaths existed.
	s := newJourney(t)
	s.Run.Route = []string{"shoal", "echo", "bridge", "pillars"}
	s.Run.Rank, s.Run.Choices = 0, []string{"gate"}
	apply(t, s, Action{Action: "enter", Node: "gate", Oath: "mercy"})
	if s.Run.Oath != "mercy" || s.Run.Rank != 3 {
		t.Fatal("legacy save did not receive its earned ranks")
	}
}

func TestGiftedLampCannotFundAnotherAttempt(t *testing.T) {
	s := newJourney(t)
	for _, node := range []string{"shoal", "bones", "bridge"} {
		apply(t, s, Action{Action: "enter", Node: node})
		finish(t, s, "win", 0)
		apply(t, s, Action{Action: "pick", ID: s.Run.Offers[0]})
	}
	apply(t, s, Action{Action: "light", Aid: true})
	reject(t, s, Action{Action: "light"})
	apply(t, s, Action{Action: "enter", Node: "frost"})
	finish(t, s, "loss", 0)
	if s.Run.Lamp != "aid" || s.Run.Stage != "failed" {
		t.Fatal("given lamp was still available for retry")
	}
	reject(t, s, Action{Action: "retry"})
}

// Verify both the initial shuffle and a full mulligan with the real starter.
// A room's instance IDs differ on retry, so compare only printed card numbers.
func opening(t *testing.T, s *Save) []string {
	t.Helper()
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	e := game.NewEngineWithSeed("river-test", nil, s.Seed)
	r := &s.Run
	seats := [2]game.MatchSeat{{Name: "旅人", Deck: r.Deck()}, {Deck: r.Deck()}}
	if err := e.SetupAdventureGame(seats, s.First, game.AdventureConfig{Node: r.Node, Relics: r.Relics, Hard: r.Hard, Aid: r.Lamp == "aid"}); err != nil {
		t.Fatal(err)
	}
	enc := content.Book.Nodes[r.Node]
	boss := e.State.Players[1].Hero
	hp := enc.HP
	if r.Hard {
		hp++
	}
	if boss.Card.Name != enc.Enemy || boss.CurrentLife != hp || boss.Card.Number != "adventure-"+r.Node || boss.Card.ElementsGain[boss.Card.Category] != 4 {
		t.Fatalf("map disagrees with encounter: %s %+v", r.Node, boss.Card)
	}
	var order []string
	for _, ps := range e.State.Players {
		for _, ci := range ps.Hand {
			order = append(order, ci.Card.Number)
		}
		if err := e.HandleAction(ps.PlayerID, game.ActionMessage{Action: "mulligan", Data: map[string]any{"keep": false}}); err != nil {
			t.Fatal(err)
		}
		for _, ci := range slices.Concat(ps.Hand, ps.Deck) {
			order = append(order, ci.Card.Number)
		}
	}
	return order
}

func TestRoutesRewardsAndEndings(t *testing.T) {
	s := newJourney(t)
	for i, tc := range []struct {
		branch, pass, ending string
		aided                int
	}{
		{"bones", "frost", "safe", 0},
		{"bones", "pillars", "spent", 0},
		{"echo", "frost", "unused", 0},
		{"echo", "pillars", "aid", 3},
	} {
		if i > 0 {
			apply(t, s, Action{Action: "start", Hard: true})
		}
		r := &s.Run
		if r.Hard != (i > 0) || r.Book.Runs != i+1 || r.Lamp != "lit" || len(r.Route)+len(r.Bag)+len(r.Packs)+len(r.Relics) > 0 {
			t.Fatalf("dirty start: %+v", r)
		}
		route := []string{"shoal", tc.branch, "bridge", tc.pass, "gate", "altar"}
		var firstPacks []string
		for n, node := range route {
			if r.Rank != 1+n/2 {
				t.Fatalf("rank %d after %d wins", r.Rank, n)
			}
			if r.Stage != "map" || !slices.Contains(r.Choices, node) {
				t.Fatalf("missing node %s in %v", node, r.Choices)
			}
			reject(t, s, Action{Action: "start"})
			apply(t, s, Action{Action: "enter", Node: node})
			opening(t, s)
			if r.Node != node || !slices.Equal(r.Choices, []string{node}) || !slices.Contains(r.Book.Visited, node) {
				t.Fatal("route not locked or missing visit")
			}
			reject(t, s, Action{Action: "enter", Node: node})
			reject(t, s, Action{Action: "light", Aid: true})
			reject(t, s, Action{Action: "equip", Main: r.Main, Skills: r.Skills})
			if n == 0 && tc.ending == "spent" {
				finish(t, s, "loss", 0)
				apply(t, s, Action{Action: "retry"})
				apply(t, s, Action{Action: "enter", Node: node})
			}
			aid := 0
			if n == 5 {
				aid = tc.aided
			}
			finish(t, s, "win", aid)
			if !slices.Equal(r.Route, route[:n+1]) {
				t.Fatalf("route %+v", r.Route)
			}
			if n == 5 {
				break
			}
			if r.Stage != "reward" || len(r.Offers) != 3 || r.Offers[0] == r.Offers[1] || r.Offers[0] == r.Offers[2] || r.Offers[1] == r.Offers[2] {
				t.Fatalf("unexpected reward at %s: %v", node, r.Offers)
			}
			before := saved(t, s)
			var resumed Save
			if err := json.Unmarshal([]byte(before), &resumed); err != nil || saved(t, &resumed) != before {
				t.Fatal("save did not preserve choices")
			}
			*s = resumed
			reject(t, s, Action{Action: "enter", Node: route[n+1]})
			reject(t, s, Action{Action: "pick", ID: "invalid"})
			id := r.Offers[0]
			if n == 1 || n == 3 {
				id = content.Book.Nodes[node].Gift
				if id == "" || !slices.Contains(r.Offers, id) {
					t.Fatalf("%s missing route relic %q", node, id)
				}
				for _, offer := range r.Offers {
					if _, ok := content.Book.Relics[offer]; !ok || slices.Contains(r.Relics, offer) {
						t.Fatalf("invalid relic %s", offer)
					}
				}
			} else {
				for _, offer := range r.Offers {
					if _, ok := content.Book.Packs[offer]; !ok || slices.Contains(r.Packs, offer) {
						t.Fatalf("invalid pack %s", offer)
					}
				}
				switch n {
				case 0:
					firstPacks = slices.Clone(r.Offers)
					if i == 0 && !slices.Equal(firstPacks, []string{"march", "heal", "pursuit"}) {
						t.Fatal("first run lost its introductory packs")
					}
				case 2:
					if !slices.Equal(r.Offers, []string{"dawn", "star", "pegasus"}) {
						t.Fatal("missing bridge packs")
					}
				case 4:
					all := slices.Concat(firstPacks, r.Offers)
					slices.Sort(all)
					if !slices.Equal(all, []string{"cleanse", "heal", "march", "pursuit", "reinforce", "tome"}) {
						t.Fatalf("repeated late pack: %v", all)
					}
				}
			}
			apply(t, s, Action{Action: "pick", ID: id})
			reject(t, s, Action{Action: "pick", ID: id})
			if n == 2 && tc.ending != "spent" {
				if r.Stage != "light" {
					t.Fatal("missing lamp decision")
				}
				reject(t, s, Action{Action: "enter", Node: tc.pass})
				apply(t, s, Action{Action: "light", Aid: tc.ending != "safe"})
			}
		}
		if r.Stage != "won" || len(r.Choices)+len(r.Offers) > 0 || len(r.Packs) != 3 || len(r.Relics) != 2 || len(r.Bag) != 9 ||
			r.Book.Wins != i+1 || len(r.Book.Endings) != i+1 || r.Book.Endings[i] != tc.ending || r.Last.Aided != tc.aided {
			t.Fatalf("wrong ending %s: %+v", tc.ending, r)
		}
	}
	if len(s.Run.Book.Visited) != 8 || len(s.Run.Book.Relics) != 4 {
		t.Fatalf("incorrect persistent progress %+v", s.Run.Book)
	}
}

// Use the printed card DB for both zones. Preview every subset of a suggested
// swap, then take the whole pack and carry it into the next recommendation.
func swapPack(t *testing.T, s *Save, id string) {
	t.Helper()
	pack := content.Book.Packs[id]
	if len(pack.Cards) != 3 || len(pack.Out) != 3 {
		t.Fatalf("incomplete pack %s", id)
	}
	s.Run.Stage, s.Run.Offers = "reward", []string{id}
	apply(t, s, Action{Action: "pick", ID: id})
	stock := inventory(&s.Run)
	for mask := 0; mask < 8; mask++ {
		copy := *s
		deck := copy.Run.Deck()
		for i, in := range pack.Cards {
			if mask&(1<<i) == 0 {
				continue
			}
			card, old := cards.PlayableCardDB[in], cards.PlayableCardDB[pack.Out[i]]
			if card == nil || old == nil || card.IsSkill() != old.IsSkill() {
				t.Fatalf("%s invalid exchange %s -> %s", id, pack.Out[i], in)
			}
			zone := deck.MainDeck
			if card.IsSkill() {
				zone = deck.SkillPool
			}
			j := slices.Index(zone, pack.Out[i])
			if j < 0 {
				t.Fatalf("packs %v, missing recommended removal %s", copy.Run.Packs, pack.Out[i])
			}
			zone[j] = in
		}
		apply(t, &copy, Action{Action: "equip", Main: deck.MainDeck, Skills: deck.SkillPool})
		if !slices.Equal(stock, inventory(&copy.Run)) || len(copy.Run.Main) != 30 || len(copy.Run.Skills) != 10 ||
			!slices.IsSorted(copy.Run.Main) || !slices.IsSorted(copy.Run.Skills) {
			t.Fatalf("changed inventory %v mask %d", copy.Run.Packs, mask)
		}
		if mask == 7 {
			*s = copy
		}
	}
}

func TestAllRecommendedPackCombinations(t *testing.T) {
	start := newJourney(t)
	// There are three independent early/late swaps on repeat runs.
	for swaps := 0; swaps < 8; swaps++ {
		first, last := []string{"march", "heal", "pursuit"}, []string{"reinforce", "cleanse", "tome"}
		for i := range first {
			if swaps&(1<<i) != 0 {
				first[i], last[i] = last[i], first[i]
			}
		}
		for _, a := range first {
			for _, b := range []string{"dawn", "star", "pegasus"} {
				for _, c := range last {
					s := *start
					swapPack(t, &s, a)
					swapPack(t, &s, b)
					swapPack(t, &s, c)
					expected := []string{content.Book.Packs[a].Cards[2], content.Book.Packs[b].Cards[2], content.Book.Packs[c].Cards[2]}
					if !slices.Equal(s.Run.Lessons(), expected) {
						t.Fatalf("lesson order %v, want %v", s.Run.Lessons(), expected)
					}
					if len(s.Run.Bag) != 9 {
						t.Fatalf("unexpected reserve after %v", s.Run.Packs)
					}
					original := start.Run.Deck()
					apply(t, &s, Action{Action: "equip", Main: original.MainDeck, Skills: original.SkillPool})
					if len(s.Run.Lessons()) != 0 {
						t.Fatal("unequipped pack left a free lesson")
					}
					if len(s.Run.Bag) != 9 {
						t.Fatal("could not restore the starter deck")
					}
				}
			}
		}
	}
}

func TestStudyOrderUsesOnlyEquippedRewards(t *testing.T) {
	s := newJourney(t)
	swapPack(t, s, "heal")
	swapPack(t, s, "dawn")
	r := &s.Run
	heal, dawn := "3521108", "3511010"
	edit := func(ids ...string) Action {
		return Action{Action: "equip", Main: slices.Clone(r.Main), Skills: slices.Clone(r.Skills), Order: ids}
	}
	for _, invalid := range [][]string{{}, {heal}, {heal, heal}, {dawn, "3521003"}, {dawn, heal, heal}} {
		reject(t, s, edit(invalid...))
	}
	apply(t, s, edit(dawn, heal))
	if !slices.Equal(r.Lessons(), []string{dawn, heal}) {
		t.Fatal("failed to prioritize dawn")
	}
	swapPack(t, s, "tome")
	if !slices.Equal(r.Lessons(), []string{dawn, heal, "3521102"}) {
		t.Fatal("new reward displaced an existing priority")
	}
	drop := edit(dawn, heal, "3521102")
	drop.Skills[slices.Index(drop.Skills, heal)] = content.Book.Packs["heal"].Out[2]
	reject(t, s, drop)
	drop.Order = []string{dawn, "3521102"}
	apply(t, s, drop)
	if !slices.Equal(r.Lessons(), drop.Order) {
		t.Fatal("removed reward stayed in the study order")
	}
}

func TestRetryLocksPathDrawAndLamp(t *testing.T) {
	s := newJourney(t)
	reject(t, s, Action{Action: "enter", Node: "altar"})
	apply(t, s, Action{Action: "enter", Node: "shoal"})
	finish(t, s, "win", 0)
	apply(t, s, Action{Action: "pick", ID: "heal"})
	apply(t, s, Action{Action: "enter", Node: "echo"})
	seed, first, stock := s.Seed, s.First, inventory(&s.Run)
	initial := opening(t, s)
	for _, outcome := range []string{"draw", "interrupted", "loss"} {
		finish(t, s, outcome, 0)
		if outcome == "loss" {
			if s.Run.Stage != "lost" {
				t.Fatal("lamp did not offer retry")
			}
			reject(t, s, Action{Action: "enter", Node: "echo"})
			apply(t, s, Action{Action: "retry"})
		} else if s.Run.Lamp != "lit" {
			t.Fatal("draw spent the lamp")
		}
		reject(t, s, Action{Action: "retry"})
		reject(t, s, Action{Action: "enter", Node: "bones"})
		deck := s.Run.Deck()
		slices.Reverse(deck.MainDeck)
		slices.Reverse(deck.SkillPool)
		apply(t, s, Action{Action: "equip", Main: deck.MainDeck, Skills: deck.SkillPool})
		apply(t, s, Action{Action: "enter", Node: "echo"})
		if s.First != first || s.Seed != seed || !slices.Equal(initial, opening(t, s)) || !slices.Equal(stock, inventory(&s.Run)) || len(s.Run.Route) != 1 || len(s.Run.Book.Visited) != 2 {
			t.Fatal("retry rerolled the encounter or changed progress")
		}
	}
	finish(t, s, "loss", 0)
	if s.Run.Stage != "failed" || s.Run.Lamp != "spent" {
		t.Fatal("second loss after retry was not terminal")
	}
	reject(t, s, Action{Action: "retry"})
	reject(t, s, Action{Action: "start", Hard: true})
	apply(t, s, Action{Action: "start"})
	apply(t, s, Action{Action: "enter", Node: "shoal"})
	apply(t, s, Action{Action: "abandon"})
	if s.Run.Stage != "failed" || s.Run.Book.Wins != 0 || !slices.Equal(s.Run.Book.Packs, []string{"heal"}) {
		t.Fatal("bad abandonment")
	}
}

func TestEquipRejectsUnownedOrDuplicateCards(t *testing.T) {
	s := newJourney(t)
	apply(t, s, Action{Action: "enter", Node: "shoal"})
	finish(t, s, "win", 0)
	apply(t, s, Action{Action: "pick", ID: "march"})
	d := s.Run.Deck()
	d.MainDeck[0] = "1521011" // valid light card, but the pursuit pack was not chosen
	if err := d.Validate(cards.PlayableCardDB); err != nil {
		t.Fatalf("bad ownership fixture: %v", err)
	}
	reject(t, s, Action{Action: "equip", Main: d.MainDeck, Skills: d.SkillPool})
	d = s.Run.Deck()
	d.MainDeck[0] = d.MainDeck[2]
	reject(t, s, Action{Action: "equip", Main: d.MainDeck, Skills: d.SkillPool})
	d = s.Run.Deck()
	d.SkillPool[0] = d.MainDeck[0]
	reject(t, s, Action{Action: "equip", Main: d.MainDeck, Skills: d.SkillPool})
	reject(t, s, Action{Action: "equip"})
}
