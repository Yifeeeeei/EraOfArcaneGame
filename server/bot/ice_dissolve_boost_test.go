package bot

import "testing"

func TestIceDissolveBoostStrategyUsesOnlyEnoughPower(t *testing.T) {
	for _, defending := range []bool{false, true} {
		e := scenario(t)
		for _, side := range e.State.Players {
			side.Elements["火"] = 5
			side.Elements["水"] = 5
		}
		boostOwner, iceOwner := 0, 1
		if defending {
			boostOwner, iceOwner = 1, 0
		}
		player := e.State.Players[boostOwner]
		first := put(t, e, "3121001", boostOwner, 0, 0)
		extra := put(t, e, "3121001", boostOwner, 0, 0)
		player.Skills[1], player.Skills[2] = first, extra
		ice := put(t, e, "3221008", iceOwner, 0, 0)
		attack := put(t, e, "3121001", 0, 0, 0)
		e.State.Players[iceOwner].Skills[4] = ice
		if !defending {
			e.State.Players[iceOwner].Skills[0] = nil
		}
		hero := e.State.Players[1].Hero
		if err := e.HandleAction(0, action("cast_spell", map[string]any{"instance_id": attack.InstanceID, "target_type": "unit", "target_col": hero.Position.Col, "target_row": hero.Position.Row})); err != nil {
			t.Fatal(err)
		}
		if defending {
			main := put(t, e, "3121001", 1, 0, 0)
			if err := e.HandleAction(1, action("defend", map[string]any{"skill_ids": []string{main.InstanceID}})); err != nil {
				t.Fatal(err)
			}
			if err := e.HandleAction(0, action("resolve_action", map[string]any{"selected": []string{main.InstanceID}})); err != nil {
				t.Fatal(err)
			}
		} else if err := e.HandleAction(1, action("react_spell", map[string]any{"instance_id": ice.InstanceID})); err != nil {
			t.Fatal(err)
		}
		before := player.Elements["火"]
		bot := New()
		for i := 0; i < 2; i++ {
			if pa := e.State.PendingAction; pa == nil || pa.Type != "ice_dissolve_boost" {
				t.Fatalf("missing boost offer %d: %+v", i, pa)
			}
			d := next(t, e, bot, boostOwner)
			if err := e.HandleAction(boostOwner, d.Action); err != nil {
				t.Fatalf("invalid bot choice %+v: %v", d, err)
			}
		}
		if first.IsHorizontal == extra.IsHorizontal || player.Elements["火"] != before-1 || e.State.PendingAction != nil {
			t.Fatalf("expected one paid boost then decline, defending=%v", defending)
		}
	}
}
