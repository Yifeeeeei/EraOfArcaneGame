package bot

import (
	"encoding/json"
	"slices"
	"testing"

	"eraofarcane/cards"
	"eraofarcane/game"
)

func TestEntryDevourUsesPublishedContributions(t *testing.T) {
	material := func(id, key string, value int, opens bool) map[string]any {
		return map[string]any{"instance_id": id, "entry_opens_position": opens, "devour_contribution": map[string]int{key: value}}
	}
	for _, tc := range []struct {
		name        string
		requirement map[string]int
		space       bool
		candidates  []map[string]any
		want        []string
	}{
		{"sacrifice one sufficient card", map[string]int{"血": 3}, false, []map[string]any{
			material("weak", "血", 1, true), material("other", "血", 2, true), material("enough", "血", 3, true),
		}, []string{"enough"}},
		{"space required", map[string]int{"暗": 4}, true, []map[string]any{
			material("gear", "暗", 4, false), material("wrong", "火", 5, true), material("unit", "暗", 1, true),
		}, []string{"unit", "gear"}},
		{"all needed", map[string]int{"气": 3}, true, []map[string]any{
			material("gear", "气", 1, false), material("unit", "气", 1, true), material("second", "气", 1, false),
		}, []string{"unit", "gear", "second"}},
		{"prefer unit on tie", map[string]int{"火": 3}, false, []map[string]any{
			material("gear", "火", 3, false), material("unit", "火", 3, true),
		}, []string{"unit"}},
		{"one matching companion", nil, false, []map[string]any{
			{"instance_id": "first"}, {"instance_id": "second"},
		}, []string{"first"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pa := &pending{ID: 23, Type: "entry_devour", Min: 1, Max: len(tc.candidates), Candidates: tc.candidates,
				Context: map[string]any{"devour_requirement": tc.requirement, "entry_needs_position": tc.space}}
			if tc.requirement == nil {
				pa.Max = 1
			}
			raw, err := json.Marshal(state{Phase: "waiting_action", Pending: pa, Opponent: player{ID: 1}, DrawOffer: -1})
			if err != nil {
				t.Fatal(err)
			}
			d, ok, err := New().Next(game.DecisionObservation{State: raw})
			if err != nil || !ok || d.Action.Action != "resolve_action" || number(d.Action.Data["decision_id"]) != 23 {
				t.Fatalf("decision=%+v err=%v", d, err)
			}
			got, _ := d.Action.Data["selected"].([]any)
			if len(got) != len(tc.want) {
				t.Fatalf("selected %v want %v", got, tc.want)
			}
			for _, id := range tc.want {
				if !slices.Contains(got, any(id)) {
					t.Fatalf("selected %v missing %v", got, id)
				}
			}
		})
	}
}

func TestBotPrayerFlameDevoursEnoughAndOpensAPosition(t *testing.T) {
	e := scenario(t)
	p := e.State.Players[0]
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			if p.Units[col][row] == nil {
				put(t, e, "1021003", 0, col, row)
			}
		}
	}
	unit := put(t, e, "1121001", 0, 0, 0)
	gear := game.NewCardInstance(cards.PlayableCardDB["2111001"], 0, 1)
	p.Equipment[0] = gear
	flame := put(t, e, "3121103", 0, 0, 0)
	flame.Statuses["祈祷之焰标记物"] = 6
	dragon := game.NewCardInstance(cards.PlayableCardDB["1111001"], 0, 1)
	p.Hand = []*game.CardInstance{dragon}
	p.Elements["火"] = 1
	if err := e.HandleAction(0, action("cast_spell", map[string]any{"instance_id": flame.InstanceID, "target_type": "none"})); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"summon", dragon.InstanceID} {
		if err := e.HandleAction(0, action("resolve_action", map[string]any{"selected": []string{id}})); err != nil {
			t.Fatal(err)
		}
	}
	policy := New()
	for _, kind := range []string{"entry_devour", "prayer_flame_summon_position"} {
		if pa := e.State.PendingAction; pa == nil || pa.Type != kind {
			t.Fatalf("expected %s, got %+v", kind, pa)
		}
		d := next(t, e, policy, 0)
		if d.Action.Action != "resolve_action" {
			t.Fatalf("unexpected %s decision: %+v", kind, d)
		}
		if err := e.HandleAction(0, d.Action); err != nil {
			t.Fatalf("%s: %v, %+v", kind, err, d)
		}
		if kind == "entry_devour" && (p.Equipment[0] != gear || p.Units[0][0] != unit) {
			t.Fatal("selecting materials must leave them in place until position confirmation")
		}
	}
	if p.Units[0][0] != dragon || p.Equipment[0] != nil || len(p.Hand) != 0 || len(dragon.BoundSkills) != 1 {
		t.Fatal("equipment supplies the cost, and the selected companion must also open the only position")
	}
}
