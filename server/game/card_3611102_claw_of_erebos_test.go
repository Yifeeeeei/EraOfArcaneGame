package game

import "testing"

func TestClawOfErebosWeakensAfterEachCombatUse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		defense bool
		boost   bool
		failed  bool
	}{
		{name: "main attack"},
		{name: "attack boost", boost: true},
		{name: "main defense in room 8866", defense: true},
		{name: "failed main defense", defense: true, failed: true},
		{name: "defense boost", defense: true, boost: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupEffectTest(t)
			for _, ps := range e.State.Players {
				setAllElements(ps, 20)
			}
			owner := 0
			if tc.defense {
				owner = 1
			}
			enemy := 1 - owner
			ownerState, enemyState := e.State.Players[owner], e.State.Players[enemy]
			claw := readySkill(baseCard(t, "3611102"), owner)
			basic := readySkill(baseCard(t, "3121001"), owner)
			ownerState.Skills[0], ownerState.Skills[1] = claw, basic
			candidates := make([]*CardInstance, 0, 4)
			for index, number := range []string{"3121001", "3121003", "3221003", "3321002"} {
				skill := readySkill(baseCard(t, number), enemy)
				if index < 3 {
					skill.Statuses[StatusWeaken] = 1
				}
				enemyState.Skills[index] = skill
				candidates = append(candidates, skill)
			}
			target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
			target.CurrentLife = 8
			main := claw
			var boosts []any
			if tc.boost {
				main = basic
				boosts = []any{claw.InstanceID}
			}
			cast := ActionMessage{Action: "cast_spell", Data: map[string]any{
				"instance_id": main.InstanceID, "boost_ids": boosts, "target_type": "unit",
				"target_col": 0, "target_row": 0,
			}}
			if tc.defense {
				attacker := candidates[0]
				attacker.PowerBonus = 4
				if tc.failed {
					attacker.PowerBonus = 7
				}
				cast.Data["instance_id"], cast.Data["boost_ids"] = attacker.InstanceID, nil
			}
			if err := e.HandleAction(0, cast); err != nil {
				t.Fatal(err)
			}
			if e.State.Phase != PhaseDefenseWindow || e.State.PendingAction != nil {
				t.Fatal("the weaken choice must wait for combat to finish")
			}
			defense := ActionMessage{Action: "no_defend"}
			if tc.defense {
				defense = ActionMessage{Action: "defend", Data: map[string]any{
					"skill_ids": []any{main.InstanceID}, "boost_ids": boosts,
				}}
			}
			if err := e.HandleAction(1, defense); err != nil {
				t.Fatal(err)
			}
			if tc.defense && (target.CurrentLife < 8) != tc.failed {
				t.Fatalf("unexpected defense outcome in fixture, life = %d", target.CurrentLife)
			}
			choice := e.State.PendingAction
			if e.State.PendingSpell != nil || choice == nil || choice.Type != "claw_of_erebos_weaken" ||
				choice.PlayerID != owner || choice.MinSelect != 0 || choice.MaxSelect != 3 || len(choice.Candidates) != 4 {
				t.Fatalf("expected a choice of up to three enemy spells after combat, got %+v", choice)
			}
			resolvePendingSelection(t, e, owner, candidates[0].InstanceID, candidates[3].InstanceID)
			for i, want := range []int{2, 1, 1, 1} {
				if got := candidates[i].Statuses[StatusWeaken]; got != want {
					t.Errorf("spell %d has weaken %d, want %d", i, got, want)
				}
			}
			if e.State.PendingAction != nil || e.State.Phase != PhaseMain {
				t.Fatal("the completed choice should resume the main phase")
			}
		})
	}
}
