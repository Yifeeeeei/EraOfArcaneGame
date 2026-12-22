package game

import "testing"

func TestCelticDeerSpendsItsUseOnlyOnReset(t *testing.T) {
	e := setupReportedBugEngine(t)
	deer := placeUnit(baseCard(t, "1421108"), 0, 0, 0, e)
	medium := readySkill(baseCard(t, "3421104"), 1)
	cast := func() {
		e.triggerSpellObservers(TriggerOnSpellCast, 1, medium, map[string]any{"cast_player": 1})
	}
	consume := func() {
		t.Helper()
		if err := e.HandleAction(0, ActionMessage{Action: "consume", Data: map[string]any{"instance_id": deer.InstanceID}}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(horizontal bool, used int) {
		t.Helper()
		public := e.GetStateForSpectator()["you"].(map[string]any)["units"].([3][3]any)[0][0].(map[string]any)
		if deer.IsHorizontal != horizontal || deer.UsedThisTurn != used ||
			public["is_horizontal"] != horizontal || public["used_this_turn"] != used {
			t.Fatalf("expected horizontal=%t used=%d, got %t/%d (public %v/%v)", horizontal, used,
				deer.IsHorizontal, deer.UsedThisTurn, public["is_horizontal"], public["used_this_turn"])
		}
	}

	cast()
	check(false, 0)
	consume()
	cast()
	check(false, 1)
	consume()
	cast()
	check(true, 1)
	e.refreshEndingSeat(e.State.Players[1])
	cast()
	check(true, 1)
	e.refreshEndingSeat(e.State.Players[0])
	cast()
	check(false, 1)
}

func TestCelticDeerUnavailableResetIsNotAnOrderCandidate(t *testing.T) {
	for _, status := range []string{"upright", StatusFreeze, StatusCooldown} {
		t.Run(status, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			e.SetManualTriggerOrder(0, true)
			blocked := placeUnit(baseCard(t, "1421108"), 0, 0, 0, e)
			if status != "upright" {
				blocked.IsHorizontal = true
				blocked.Statuses[status] = 1
			}
			ready := placeUnit(baseCard(t, "1421108"), 0, 1, 0, e)
			ready.IsHorizontal = true
			medium := readySkill(baseCard(t, "3421104"), 0)
			cast := func() {
				e.triggerSpellObservers(TriggerOnSpellCast, 0, medium, map[string]any{"cast_player": 0})
			}
			cast()
			if e.State.PendingAction != nil || blocked.UsedThisTurn != 0 || ready.IsHorizontal || ready.UsedThisTurn != 1 {
				t.Fatal("only the resettable deer should trigger, without an ordering prompt")
			}
			delete(blocked.Statuses, status)
			blocked.IsHorizontal = true
			cast()
			if blocked.IsHorizontal || blocked.UsedThisTurn != 1 {
				t.Fatal("the unavailable reset spent this turn's use")
			}
		})
	}
}
