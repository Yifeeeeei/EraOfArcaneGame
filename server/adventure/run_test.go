package adventure

import (
	"encoding/json"
	"slices"
	"testing"

	"eraofarcane/adventure/content"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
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

func newJourney(t *testing.T) *Save { return startJourney(t, "river") }
func startJourney(t *testing.T, id string) *Save {
	t.Helper()
	if cards.PlayableCardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
	}
	s := new(Save)
	reject(t, s, Action{Action: "start", Journey: id, Hard: true})
	apply(t, s, Action{Action: "start", Journey: id})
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
	if s.Room != "" || s.Owner != "" || s.Run.Last == nil || *s.Run.Last != res {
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
	if boss.Card.Name != enc.Enemy || boss.CurrentLife != hp || boss.Card.Number != "adventure-"+r.Node || boss.Card.ElementsGain[boss.Card.Category] != enc.Load || enc.Load < 4 {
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
	for id, v := range content.Volumes {
		t.Run(id, func(t *testing.T) { testJourneyRoutes(t, id, v) })
	}
}

func testJourneyRoutes(t *testing.T, id string, v *content.Catalogue) {
	s := startJourney(t, id)
	path, groups := v.Journey.Path, v.Journey.PackGroups
	normal := slices.Concat(groups[0], groups[2])
	slices.Sort(normal)
	for i, tc := range []struct {
		branch, pass, ending string
		aided                int
	}{
		{path[1][0], path[3][0], "safe", 0},
		{path[1][0], path[3][1], "spent", 0},
		{path[1][1], path[3][0], "unused", 0},
		{path[1][1], path[3][1], "aid", 3},
	} {
		if i > 0 {
			previous := s.Run.Hard
			apply(t, s, Action{Action: "prepare"})
			if s.Run.Stage != "intro" || s.Run.Hard != previous || s.Run.Book.Runs != i || s.Run.Book.Wins != i ||
				len(s.Run.Book.Endings) != i || len(s.Run.Bag)+len(s.Run.Route)+len(s.Run.Relics) != 0 {
				t.Fatalf("wrong progress in prologue: %+v", s.Run)
			}
			reject(t, s, Action{Action: "abandon"})
			reject(t, s, Action{Action: "enter", Node: path[0][0]})
			apply(t, s, Action{Action: "start", Hard: i%2 == 1})
		}
		r := &s.Run
		// Six-step journals created before the new maps must remain playable.
		r.Variant = ""
		if r.Hard != (i%2 == 1) || r.Book.Runs != i+1 || r.Lamp != "lit" || len(r.Route)+len(r.Bag)+len(r.Packs)+len(r.Relics) > 0 {
			t.Fatalf("dirty start: %+v", r)
		}
		route := []string{path[0][0], tc.branch, path[2][0], tc.pass, path[4][0], path[5][0]}
		var firstPacks []string
		for n, node := range route {
			if r.Stage != "map" || !slices.Contains(r.Choices, node) {
				t.Fatalf("missing node %s in %v", node, r.Choices)
			}
			reject(t, s, Action{Action: "start"})
			reject(t, s, Action{Action: "prepare"})
			apply(t, s, Action{Action: "enter", Node: node})
			reject(t, s, Action{Action: "prepare"})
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
				id = v.Nodes[node].Gift
				if id == "" || !slices.Contains(r.Offers, id) {
					t.Fatalf("%s missing route relic %q", node, id)
				}
				for _, offer := range r.Offers {
					if _, ok := v.Relics[offer]; !ok || slices.Contains(r.Relics, offer) {
						t.Fatalf("invalid relic %s", offer)
					}
				}
			} else {
				for _, offer := range r.Offers {
					if _, ok := v.Packs[offer]; !ok || slices.Contains(r.Packs, offer) {
						t.Fatalf("invalid pack %s", offer)
					}
				}
				switch n {
				case 0:
					firstPacks = slices.Clone(r.Offers)
					if i == 0 && !slices.Equal(firstPacks, groups[0]) {
						t.Fatal("first run lost its introductory packs")
					}
				case 2:
					if !slices.Equal(r.Offers, groups[1]) {
						t.Fatal("missing legendary packs")
					}
				case 4:
					all := slices.Concat(firstPacks, r.Offers)
					slices.Sort(all)
					if !slices.Equal(all, normal) {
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
		if r.Stage != "won" || len(r.Choices)+len(r.Offers) > 0 || len(r.Packs) != 3 || len(r.Relics) != 2 || len(r.Bag) != 18 ||
			r.Book.Wins != i+1 || len(r.Book.Endings) != i+1 || r.Book.Endings[i] != tc.ending || r.Last.Aided != tc.aided {
			t.Fatalf("wrong ending %s: %+v", tc.ending, r)
		}
	}
	if len(s.Run.Book.Visited) != 8 || len(s.Run.Book.Relics) != 4 {
		t.Fatalf("incorrect persistent progress %+v", s.Run.Book)
	}
}

func TestExpandedPacksCanBeMixedFreely(t *testing.T) {
	for id, v := range content.Volumes {
		t.Run(id, func(t *testing.T) {
			start := startJourney(t, id)

			for id, pack := range v.Packs {
				if len(pack.Cards) != 10 || len(pack.Guaranteed) == 0 || !slices.Contains(pack.Cards, pack.Art) {
					t.Fatalf("%s: malformed pool", id)
				}
				element := cards.PlayableCardDB[start.Run.Hero].Category

				for i, num := range pack.Cards {
					card := cards.PlayableCardDB[num]
					if card == nil || (card.Category != element && card.Category != model.ElementArcane) || slices.Contains(pack.Cards[:i], num) {
						t.Fatalf("%s: invalid candidate %s for %s", id, num, element)
					}
					for _, costs := range []map[string]int{card.ElementsCost, card.ElementsExpense, card.ElementsGain} {
						for cost, n := range costs {
							if n > 0 && cost != element && cost != model.ElementArcane {
								t.Fatalf("%s: %s uses %v", id, num, costs)
							}
						}
					}
				}
				draw := start.Run.dealPack(pack)
				for sample := 0; sample < 10; sample++ {
					for i, num := range draw {
						if !slices.Contains(pack.Cards, num) || slices.Contains(draw[:i], num) || cards.PlayableCardDB[num].IsSkill() != (i >= 4) {
							t.Fatalf("%s: invalid roll %v", id, draw)
						}
					}
					for _, fixed := range pack.Guaranteed {
						if !slices.Contains(draw, fixed) {
							t.Fatalf("%s: missing core %s in %v", id, fixed, draw)
						}
					}
					draw = start.Run.dealPack(pack)
				}
				// Give the player all optional skills but one. The last one should
				// always be the random skill, even when the others are in the bag.
				choices := slices.DeleteFunc(slices.Clone(pack.Cards), func(n string) bool { return !cards.PlayableCardDB[n].IsSkill() || slices.Contains(pack.Guaranteed, n) })
				for i, num := range choices {
					r := start.Run
					r.Bag = slices.Delete(slices.Clone(choices), i, i+1)
					if !slices.Contains(r.dealPack(pack), num) {
						t.Fatalf("%s: skipped new skill %s", id, num)
					}
				}
				// Every subset can be equipped from the starter. The engine never
				// chooses which cards a player gives up.
				for mask := 0; mask < 64; mask++ {
					s := *start
					r := &s.Run
					r.Stage, r.Offers = "reward", []string{id}
					r.Rolls = map[string][]string{id: draw}
					apply(t, &s, Action{Action: "pick", ID: id})
					stock, deck := inventory(r), r.Deck()
					for i, n := range draw {
						if mask&(1<<i) == 0 {
							continue
						}
						if i < 4 {
							deck.MainDeck[i] = n
						} else {
							deck.SkillPool[i-4] = n
						}
					}
					apply(t, &s, Action{Action: "equip", Main: deck.MainDeck, Skills: deck.SkillPool})
					if len(r.Bag) != 6 || !slices.Equal(stock, inventory(r)) {
						t.Fatalf("changed inventory for %s mask %d", id, mask)
					}
				}
			}
		})
	}
}

func TestFullRunRewardInventory(t *testing.T) {
	for id, v := range content.Volumes {
		t.Run(id, func(t *testing.T) {
			start := startJourney(t, id)

			for swaps := 0; swaps < 8; swaps++ {
				first, last := slices.Clone(v.Journey.PackGroups[0]), slices.Clone(v.Journey.PackGroups[2])
				for i := range first {
					if swaps&(1<<i) != 0 {
						first[i], last[i] = last[i], first[i]
					}
				}
				for _, a := range first {
					for _, b := range v.Journey.PackGroups[1] {
						for _, c := range last {
							s := *start
							deck := s.Run.Deck()
							for i, id := range []string{a, b, c} {
								s.Run.Stage, s.Run.Offers = "reward", []string{id}
								rewards := s.Run.dealPack(v.Packs[id])
								s.Run.Rolls = map[string][]string{id: rewards}
								apply(t, &s, Action{Action: "pick", ID: id})

								// The third pack can contain a skill from an earlier pack.
								// Leave duplicates and excess legendaries in the bag.
								for j, num := range rewards {
									zone, at := deck.MainDeck, 4*i+j
									if j >= 4 {
										zone, at = deck.SkillPool, 2*i+j-4
									}
									old := zone[at]
									zone[at] = num
									if deck.Validate(cards.PlayableCardDB) != nil {
										zone[at] = old
									}
								}
							}
							if slices.Equal(deck.MainDeck, start.Run.Main) || slices.Equal(deck.SkillPool, start.Run.Skills) {
								t.Fatal("no equipment swaps", s.Run.Packs)
							}
							stock := inventory(&s.Run)
							apply(t, &s, Action{Action: "equip", Main: deck.MainDeck, Skills: deck.SkillPool})
							original := start.Run.Deck()
							apply(t, &s, Action{Action: "equip", Main: original.MainDeck, Skills: original.SkillPool})
							if len(s.Run.Bag) != 18 || !slices.Equal(stock, inventory(&s.Run)) {
								t.Fatalf("lost cards in %v", s.Run.Packs)
							}
						}
					}
				}
			}
		})
	}
}

func TestLegacyPacksTopUpOnceAfterSwaps(t *testing.T) {
	s := newJourney(t)
	r := &s.Run
	r.Packs = []string{"heal", "dawn"}
	r.Bag = []string{"2521101", "2521101", "3521108", "1521113", "1521113", "3511010"}
	r.Main[0], r.Bag[0] = r.Bag[0], r.Main[0]
	r.Skills[0], r.Bag[5] = r.Bag[5], r.Skills[0]
	deck := r.Deck()
	r.ExpandLegacyPacks()
	r.ExpandLegacyPacks()
	if len(r.Bag) != 12 || !slices.Equal(r.Main, deck.MainDeck) || !slices.Equal(r.Skills, deck.SkillPool) {
		t.Fatal("upgrading rewards altered the current deck or duplicated a grant")
	}
	for _, id := range r.Packs {
		for _, number := range legacyTopUps[id] {
			if !slices.Contains(inventory(r), number) {
				t.Fatalf("missing %s", number)
			}
		}
	}
}

func TestCrownRetryKeepsOpeningAfterCampSave(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		s := startJourney(t, "crown")
		if !slices.IsSorted(s.Run.Main) || !slices.IsSorted(s.Run.Skills) {
			t.Fatal("starter must be canonical before the first shuffle")
		}
		if legacy {
			// Old saves kept the authored order, which need not be sorted.
			slices.Reverse(s.Run.Main)
			slices.Reverse(s.Run.Skills)
		}
		apply(t, s, Action{Action: "enter", Node: "c_gate"})
		s.Seed, s.First = 91, 0
		initial := opening(t, s)
		finish(t, s, "loss", 0)
		apply(t, s, Action{Action: "retry"})
		direct := *s
		apply(t, &direct, Action{Action: "enter", Node: "c_gate"})
		want := opening(t, &direct)
		if !slices.Equal(want, initial) {
			t.Fatalf("direct retry changed opening: %v vs %v", want[:4], initial[:4])
		}

		deck := s.Run.Deck()
		if !slices.Equal(deck.MainDeck, s.Run.Main) || !slices.Equal(deck.SkillPool, s.Run.Skills) {
			t.Fatal("building a match deck changed the saved order")
		}
		if legacy {
			// Even if camp submits the cards in a different order, no swap occurred.
			slices.Sort(deck.MainDeck)
			slices.Sort(deck.SkillPool)
		}
		apply(t, s, Action{Action: "equip", Main: deck.MainDeck, Skills: deck.SkillPool})
		apply(t, s, Action{Action: "enter", Node: "c_gate"})
		if got := opening(t, s); !slices.Equal(got, want) || !slices.Equal(s.Run.Skills, direct.Run.Skills) {
			t.Fatalf("legacy=%v: saving an unchanged deck changed retry: %v vs %v", legacy, got[:4], want[:4])
		}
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
	before := saved(t, s)
	s.Finish(Result{Node: "echo", Result: "interrupted"})
	if saved(t, s) != before {
		t.Fatal("interruption returned to camp")
	}
	for _, outcome := range []string{"draw", "loss"} {
		finish(t, s, outcome, 0)
		if outcome == "loss" {
			if s.Run.Stage != "lost" {
				t.Fatal("lamp did not offer retry")
			}
			reject(t, s, Action{Action: "prepare"})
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
	apply(t, s, Action{Action: "prepare"})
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

func TestCampaignVariants(t *testing.T) {
	for _, id := range []string{"crown", "moon"} {
		count := 0
		var walk func(*Save)
		walk = func(s *Save) {
			r := &s.Run
			if r.Stage == "won" {
				count++
				if len(r.Bag) != 18 || len(r.Packs) != 3 || len(r.Relics) != len(r.Route)-4 || r.Lamp != "aid" {
					t.Fatalf("wrong rewards in %v", r)
				}
				if id == "crown" && (len(r.Route) != 6 || r.Route[3] != "c_bell" || r.Node != "c_throne") || id == "moon" && (len(r.Route) < 5 || len(r.Route) > 7 || r.Node != "m_cup") {
					t.Fatal(r.Route)
				}
				return
			}
			if r.Stage != "map" || len(r.Choices) == 0 {
				t.Fatalf("broken route %v", r)
			}
			for _, node := range r.Choices {
				if slices.Contains(r.Route, node) {
					t.Fatal("repeat", node)
				}
				var next Save
				if err := json.Unmarshal([]byte(saved(t, s)), &next); err != nil {
					t.Fatal(err)
				}
				apply(t, &next, Action{Action: "enter", Node: node})
				finish(t, &next, "win", 1)
				n := &next.Run
				if n.Stage == "reward" {
					if len(n.Offers) != 3 {
						t.Fatalf("%v", n)
					}
					choice := n.Offers[0]
					for _, item := range n.Offers {
						if slices.Contains(n.Relics, item) || slices.Contains(n.Packs, item) {
							t.Fatalf("already collected %s", item)
						}
						if _, ok := content.Book.Packs[item]; ok && len(n.Rolls[item]) != 6 {
							t.Fatal("missing roll", item)
						}
					}
					if id == "crown" && (len(n.Route) == 2 || len(n.Route) == 3) && choice != content.Book.Nodes[node].Gifts[len(n.Route)-2] {
						t.Fatal("wrong first or second siege reward", choice)
					}
					before := slices.Concat(n.Bag, n.Rolls[choice])
					if err := json.Unmarshal([]byte(saved(t, &next)), &next); err != nil {
						t.Fatal(err)
					}
					apply(t, &next, Action{Action: "pick", ID: choice})
					if !slices.Equal(before, n.Bag) {
						t.Fatal("rerolled", choice)
					}
					if n.Stage == "light" {
						if node != "c_bell" && node != "m_feast" {
							t.Fatal("decision at", node)
						}
						apply(t, &next, Action{Action: "light", Aid: true})
					}
				}
				walk(&next)
			}
		}
		walk(startJourney(t, id))
		if count != map[string]int{"crown": 12, "moon": 10}[id] {
			t.Fatal(id, count)
		}
	}
}
