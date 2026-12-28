package main

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"testing"

	"eraofarcane/cards"
	"eraofarcane/match"
	"eraofarcane/model"
)

func TestPackagedRecipesMatchCurrentPlayablePool(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../web/assets/preconstructed-decks.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot catalog
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Source != repository || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(snapshot.Revision) {
		t.Fatal("catalog must identify its exact official index commit")
	}
	if len(snapshot.Decks) == 0 {
		t.Fatal("empty player catalog")
	}
	seen := map[string]recipe{}
	for _, r := range append(append([]recipe{}, snapshot.Decks...), snapshot.Unavailable...) {
		if r.ID == "" || r.Name == "" || seen[r.ID].ID != "" || !supported(r) {
			t.Fatalf("invalid recipe identity or unsupported version: %+v", r)
		}
		seen[r.ID] = r
		deck, err := model.ParseDeckCode(r.DeckCode)
		if err == nil {
			err = deck.Validate(cards.PlayableCardDB)
		}
		if r.Reason == "" && err != nil {
			t.Errorf("player recipe %s is no longer legal: %v", r.ID, err)
		}
		if r.Reason == "" && err == nil {
			if !r.playGuide.valid() {
				t.Errorf("%s needs a 1–5 star rating and a play guide", r.ID)
			}
			checkPublishedRecipe(t, r, deck)
		}
		if r.Reason != "" && err == nil {
			t.Errorf("recipe %s is now legal; re-sync to make it available", r.ID)
		}
	}
	overrides := map[string]recipe{}
	for _, id := range snapshot.LocalOverrides {
		r, found := seen[id]
		if !found || overrides[id].ID != "" {
			t.Fatalf("unknown or duplicate local override: %s", id)
		}
		overrides[id] = r
	}
	// Unsupported packs are excluded by metadata, even when they reuse legal IDs.
	other := snapshot.Decks[0]
	other.ID = "future/test"
	other.Version = []string{"future"}
	input := append(append([]recipe{}, snapshot.Decks...), snapshot.Unavailable...)
	input = append(input, other)
	for i := range input {
		if _, overridden := overrides[input[i].ID]; overridden {
			input[i].DeckCode = "stale published deck code"
		}
	}
	encoded, err := json.Marshal(struct {
		Decks []recipe `json:"decks"`
	}{input})
	if err != nil {
		t.Fatal(err)
	}
	regenerated, err := selectRecipes(encoded, snapshot.Revision, overrides)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(regenerated, snapshot) {
		t.Fatal("sync must preserve the selected recipes and keep rejected decks out of the playable list")
	}
}

func TestPlayGuideFollowsIndexedRecipeAndLocalEdits(t *testing.T) {
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../web/assets/preconstructed-decks.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot catalog
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	r := snapshot.Decks[0]
	r.playGuide = playGuide{Stars: 3, Guide: "索引中的介绍"}
	index, err := json.Marshal(catalog{Decks: []recipe{r}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		local playGuide
		want  playGuide
	}{
		{"code only", playGuide{}, r.playGuide},
		{"edited guide", playGuide{Stars: 5, Guide: "新版介绍"}, playGuide{Stars: 5, Guide: "新版介绍"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			local := r
			local.playGuide = tc.local
			got, err := selectRecipes(index, snapshot.Revision, map[string]recipe{r.ID: local})
			if err != nil {
				t.Fatal(err)
			}
			if got.Decks[0].playGuide != tc.want {
				t.Fatalf("got %+v, want %+v", got.Decks[0].playGuide, tc.want)
			}
		})
	}
}

// A published recipe must work in its advertised room and list exactly the
// cards it can generate. Player-created codes can still omit the extra deck.
func checkPublishedRecipe(t *testing.T, r recipe, deck *model.Deck) {
	t.Helper()
	latest := 0
	for _, version := range r.Version {
		latest = max(latest, slices.Index(cards.SupportedVersionNames, version))
	}
	if err := match.ValidateDeckVersion(deck, cards.SupportedVersionNames[latest]); err != nil {
		t.Errorf("%s: %v", r.ID, err)
	}

	generated := map[string]bool{}
	pending := slices.Concat([]string{deck.HeroID}, deck.MainDeck, deck.SkillPool)
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		card := cards.PlayableCardDB[id]
		if card == nil {
			t.Fatalf("%s: unknown generated card %s", r.ID, id)
		}
		for _, child := range card.Spawns {
			if !generated[child] {
				generated[child] = true
				pending = append(pending, child)
			}
		}
	}
	want := slices.Sorted(maps.Keys(generated))
	if got := slices.Sorted(slices.Values(deck.ExtraDeck)); !slices.Equal(got, want) {
		t.Errorf("%s: extra deck %v, expected %v from card definitions", r.ID, got, want)
	}
}
