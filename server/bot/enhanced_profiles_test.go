package bot

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestEnhancedOpponentsUsePublishedRecipes(t *testing.T) {
	raw, err := os.ReadFile("../../web/assets/preconstructed-decks.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Revision string
		Decks    []struct{ ID, DeckCode string }
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	byID := map[string]string{}
	for _, deck := range catalog.Decks {
		byID[deck.ID] = deck.DeckCode
	}
	for _, tc := range []struct{ id, deck string }{
		{DreamWaterProfileID, "幻梦水"},
		{CorrosionProfileID, "腐蚀地"},
		{RedMoonProfileID, "红月暗"},
	} {
		profile, err := LookupProfile(tc.id)
		if err != nil || profile.ID != tc.id || !strings.HasSuffix(profile.Name, "（强化）") {
			t.Fatalf("unexpected enhanced profile %q: %v", tc.id, err)
		}
		if profile.DeckCode == "" || profile.DeckCode != byID["王权纷争/"+tc.deck] || profile.DeckRevision != catalog.Revision {
			t.Errorf("%s no longer matches the official recipe at %s", tc.deck, catalog.Revision)
		}
	}
}

func TestBloodSandOpponentProtectsHeroAndPartnerLoad(t *testing.T) {
	s := state{Pending: &pending{
		Type: "blood_sand_array_payment", Min: 1, Max: 1, ID: 7,
		Candidates: []map[string]any{
			{"instance_id": "hero:", "type": "人物", "current_life": 1},
			{"instance_id": "hero:火", "type": "人物", "current_life": 1, "load_element": "火"},
			{"instance_id": "partner:火", "type": "伙伴", "current_life": 3, "load_element": "火"},
			{"instance_id": "partner:", "type": "伙伴", "current_life": 3},
		},
	}}
	d := New().choose(s, nil)
	selected, _ := d.Action.Data["selected"].([]any)
	if len(selected) != 1 || selected[0] != "partner:" {
		t.Fatalf("expected spare partner life, got %+v", d)
	}
}
