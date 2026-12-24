package game

import (
	"eraofarcane/model"
	"testing"
)

func TestEmberWitchDeathAddsTwoPermanentPower(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	dawn := readySkill(baseCard(t, "3511010"), 0)
	dawn.PowerBonus = 6
	p.Skills[0] = dawn
	p.Skills[1] = readySkill(baseCard(t, "3521001"), 0)
	witch := placeUnit(baseCard(t, "1521015"), 0, 0, 0, e)
	witch.CurrentLife = 1
	witch.Statuses[StatusBurn] = 1
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if action := e.State.PendingAction; action == nil || action.Type != "ember_witch_power" || len(action.Candidates) != 1 || e.State.CurrentTurn != 0 {
		t.Fatalf("expected a spell choice before turn advance: %+v", action)
	}
	resolvePendingSelection(t, e, 0, dawn.InstanceID)
	if dawn.PowerBonus != 8 || e.State.CurrentTurn != 1 || e.State.Phase != PhaseMain {
		t.Fatalf("deathrattle did not resume after applying power: bonus=%d, phase=%s", dawn.PowerBonus, e.State.Phase)
	}
}

func TestDawnResetSourcesRespectFreezeAndCooldown(t *testing.T) {
	for _, source := range []string{"sunwheel", "panacea"} {
		for _, mark := range []string{StatusFreeze, StatusCooldown, ""} {
			t.Run(source+"/"+mark, func(t *testing.T) {
				e := setupReportedBugEngine(t)
				p := e.State.Players[0]
				dawn := readySkill(baseCard(t, "3511010"), 0)
				dawn.IsHorizontal = true
				if mark != "" {
					dawn.Statuses[mark] = 1
				}
				p.Skills[0] = dawn
				if source == "sunwheel" {
					mage := placeUnit(baseCard(t, "1521011"), 0, 0, 0, e)
					err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{"ability_type": "ultimate", "instance_id": mage.InstanceID}})
					if mark != "" {
						if err == nil || mage.UltimateUsed || e.State.PendingAction != nil || !dawn.IsHorizontal {
							t.Fatalf("Dawn with %s should not be offered or consume the ultimate", mark)
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
				} else {
					potion := NewCardInstance(baseCard(t, "2511001"), 0, 1)
					p.Hand = append(p.Hand, potion)
					p.Elements[model.ElementLight] = 3
					if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": potion.InstanceID}}); err != nil {
						t.Fatal(err)
					}
					resolvePendingSelection(t, e, 0, "reset")
				}
				resolvePendingSelection(t, e, 0, dawn.InstanceID)
				if dawn.IsHorizontal != (mark != "") {
					t.Fatalf("%s incorrectly changed orientation with mark %q", source, mark)
				}
			})
		}
	}
}

func TestExplicitFriendlySpellTargetUsesFriendlyStats(t *testing.T) {
	e := setupReportedBugEngine(t)
	skill := readySkill(baseCard(t, "3121002"), 0)
	e.State.Players[0].Skills[0] = skill
	own := placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
	opponent := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	own.Statuses[StatusBurn] = 1
	snapshot, err := e.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	preview := snapshot.Cards[skill.InstanceID]
	for _, tc := range []struct {
		targets []DecisionTarget
		id      string
		power   int
	}{
		{preview.FriendlyTargets, own.InstanceID, skill.Card.Power + 2},
		{preview.Targets, opponent.InstanceID, skill.Card.Power},
	} {
		found := false
		for _, target := range tc.targets {
			if target.InstanceID == tc.id {
				found = true
				if target.Power != tc.power {
					t.Fatalf("target %s has %d power, want %d", tc.id, target.Power, tc.power)
				}
			}
		}
		if !found {
			t.Fatalf("missing target %s", tc.id)
		}
	}
}
