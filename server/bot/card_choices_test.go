package bot

import "testing"

func TestNaturalCommunionBotPreservesLoads(t *testing.T) {
	s := state{Pending: &pending{
		Type: "natural_communion_distribute", Min: 2, Max: 2, UI: map[string]any{"kind": "load_distribution"},
		Candidates: []map[string]any{
			{"instance_id": "tree", "elements_gain": map[string]any{"地": 2, "水": 1}},
			{"instance_id": "deer", "elements_gain": map[string]any{}},
		},
	}}
	action := New().choose(s, nil).Action
	loads := asMap(action.Data["load_distribution"])
	if len(loads) != 2 || elements(loads["tree"])["地"] != 2 || elements(loads["tree"])["水"] != 1 || len(elements(loads["deer"])) != 0 {
		t.Fatalf("bot failed to preserve a legal distribution: %+v", action)
	}
}

func TestNurEyeBotPrefersAnEnemyToItsOwnHero(t *testing.T) {
	s := state{Pending: &pending{
		Type: "nur_eye_fire_damage", Min: 1, Max: 1,
		Candidates: []map[string]any{
			{"instance_id": "self", "type": "人物", "side": "own", "current_life": 1},
			{"instance_id": "enemy", "type": "伙伴", "side": "enemy", "current_life": 5},
		},
	}}
	action := New().choose(s, nil).Action
	ids, _ := action.Data["selected"].([]any)
	if len(ids) != 1 || ids[0] != "enemy" {
		t.Fatalf("bot picked a friendly target instead of an enemy: %+v", action)
	}
}
