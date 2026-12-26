package bot

import (
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"os"
	"regexp"
	"slices"
	"testing"
)

func TestPlannedProfiles(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	menu, err := os.ReadFile("../../web/js/bot-profiles.js")
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]string{}
	for _, m := range regexp.MustCompile(`id: "([^"]+)",\s+name: "([^"]+)",\s+heroNumber: "(\d+)"`).FindAllStringSubmatch(string(menu), -1) {
		entries[m[1]] = m[2:]
	}
	if len(PlanIDs()) == 0 {
		t.Fatal("no plans")
	}
	for _, id := range PlanIDs() {
		profile, err := LookupProfile(id)
		if err != nil {
			t.Fatal(err)
		}
		deck, err := model.ParseDeckCode(profile.DeckCode)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if err := deck.Validate(cards.PlayableCardDB); err != nil {
			t.Errorf("%s: %v", id, err)
		}
		if entry := entries[id]; entry == nil || entry[0] != profile.Name || entry[1] != deck.HeroID {
			t.Errorf("%s: menu entry %v does not match the profile", id, entry)
		}
		if EnhancementForProfile(id) != "" {
			t.Errorf("%s has a seat bonus", id)
		}
		if plan := PlanFor(id); plan.Base != "" {
			if _, err := LookupProfile(plan.Base); err != nil {
				t.Errorf("%s: base %s: %v", id, plan.Base, err)
			}
		}
		if p, err := NewForProfile(id); err != nil || p.plan == nil || !p.refined {
			t.Errorf("%s does not use its plan", id)
		}
	}
	delete(entries, "")
	for id := range entries {
		if _, err := LookupProfile(id); err != nil {
			t.Errorf("menu lists unknown profile %s", id)
		}
	}
}

// The refinements belong to the planned opponents. The existing ones keep the
// behavior they were reviewed with.
func TestOriginalProfilesStayUnrefined(t *testing.T) {
	for _, id := range []string{ProfileID, ThunderlightProfileID, DawnProfileID, DreamWaterProfileID, CorrosionProfileID, RedMoonProfileID} {
		p, err := NewForProfile(id)
		if err != nil {
			t.Fatal(err)
		}
		if p.refined || p.plan != nil || p.net != nil {
			t.Errorf("%s picked up the shared refinements", id)
		}
	}
}

func TestKnownDecksAreValid(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	for _, d := range KnownDecks {
		deck, err := model.ParseDeckCode(d.Code)
		if err != nil {
			t.Fatalf("%s: %v", d.Name, err)
		}
		if err := deck.Validate(cards.PlayableCardDB); err != nil {
			t.Errorf("%s: %v", d.Name, err)
		}
		if d.Policy != "" {
			if _, err := LookupProfile(d.Policy); err != nil {
				t.Errorf("%s: %v", d.Name, err)
			}
		}
	}
}

// Without look-ahead the plans must still finish matches in both modes.
func TestPlannedPoliciesFinishMatches(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	ids := PlanIDs()
	for i, id := range ids {
		for _, mode := range []game.MatchMode{game.ModeDuel, game.ModeTeams} {
			t.Run(id+"/"+string(mode), func(t *testing.T) {
				t.Parallel()
				var policies []*Policy
				var seats [4]game.MatchSeat
				for seat := range mode.Seats() {
					profile, err := LookupProfile(ids[(i+seat*5)%len(ids)])
					if err != nil {
						t.Fatal(err)
					}
					deck, _ := model.ParseDeckCode(profile.DeckCode)
					seats[seat] = game.MatchSeat{Name: profile.Name, Deck: deck, IsBot: true}
					policy, err := NewForProfile(profile.ID)
					if err != nil {
						t.Fatal(err)
					}
					policies = append(policies, policy)
				}
				engine := game.NewEngineWithSeed("planned", nil, int64(i+1))
				var err error
				if mode == game.ModeTeams {
					err = engine.SetupTeamGame(seats, 0)
				} else {
					err = engine.SetupDuelGame([2]game.MatchSeat(seats[:2]), 0)
				}
				if err != nil {
					t.Fatal(err)
				}
				for range 6000 {
					acted := false
					for seat, policy := range policies {
						obs, err := engine.ObserveDecision(seat)
						if err != nil {
							t.Fatal(err)
						}
						d, ok, err := policy.Next(obs)
						if err != nil {
							t.Fatal(err)
						}
						if !ok {
							continue
						}
						acted = true
						if d.Action.Action == "surrender" {
							t.Fatalf("gave up: %s", d.Reason)
						}
						if engine.HandleAction(seat, d.Action) != nil {
							policy.Reject(d)
						} else {
							policy.Accept()
						}
						break
					}
					if engine.State.Phase == game.PhaseGameOver || engine.State.TurnNumber > 60 {
						return
					}
					if !acted {
						t.Fatalf("nobody acts in %v, turn %d", engine.State.Phase, engine.State.TurnNumber)
					}
				}
				t.Fatal("no end after 6000 actions")
			})
		}
	}
	if !slices.IsSorted(ids) {
		t.Error("PlanIDs must have a fixed order")
	}
}
