package game

import (
	"testing"

	"eraofarcane/model"
)

func TestAdventureReplayDigestRulesAndPresentation(t *testing.T) {
	e := NewEngineWithSeed("replay", nil, 91)
	a := &CardInstance{InstanceID: "a", Card: &model.Card{Number: "1", Life: 6}, CurrentLife: 6}
	b := &CardInstance{InstanceID: "b", Card: &model.Card{Number: "2"}}
	p := &PlayerState{Hero: a, Deck: []*CardInstance{a, b}, TempModifiers: []TemporaryModifier{{Amount: 1}}}
	e.State.Players[0] = p
	decision := &PendingAction{Candidates: []map[string]any{
		{"instance_id": "a", "description": "old"}, {"instance_id": "b"},
	}}
	e.State.PendingAction = decision
	digest := func() [32]byte {
		t.Helper()
		d, err := e.AdventureReplayDigest()
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	before := digest()
	a.Card.Name, a.Card.Quote, a.Card.Description, a.Card.OutputPath = "new", "quote", "new", "image"
	p.TempModifiers[0].SourceName = "new"
	decision.Prompt = "new"
	decision.Candidates[0]["description"] = "new"
	if before != digest() || p.TempModifiers[0].SourceName != "new" {
		t.Fatal("presentation data affected replay or was mutated")
	}
	checkChange := func(name string, change func()) {
		t.Helper()
		before := digest()
		change()
		if before == digest() {
			t.Errorf("rule change was missed: %s", name)
		}
	}
	checkChange("printed life", func() { a.Card.Life++ })
	checkChange("current life", func() { a.CurrentLife-- })
	checkChange("hidden deck order", func() { p.Deck[0], p.Deck[1] = p.Deck[1], p.Deck[0] })
	checkChange("decision", func() { decision.Candidates[0]["instance_id"] = "c" })
	checkChange("trigger preference", func() { e.manualOrder[0] = true })
}
