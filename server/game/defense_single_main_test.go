package game

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDuelDefenseRejectsMultipleMainsBeforeCommitting(t *testing.T) {
	for _, kind := range []string{"two skills", "two scrolls", "skill and scroll"} {
		t.Run(kind, func(t *testing.T) {
			e := setupEffectTest(t)
			p := e.State.Players[0]
			e.State.CurrentTurn, e.State.Phase = 1, PhaseDefenseWindow
			incoming := &SpellCast{AttackerID: 1, Skill: readySkill(baseCard(t, "3121001"), 1),
				Target: SpellTarget{Type: "unit", Position: *p.Hero.Position}, TotalPower: 5}
			e.State.PendingSpell = incoming
			p.Skills[0], p.Skills[1] = readySkill(baseCard(t, "3121001"), 0), readySkill(baseCard(t, "3221004"), 0)
			tapScroll := NewCardInstance(baseCard(t, "2121105"), 0, 1)
			otherScroll := NewCardInstance(baseCard(t, "2121003"), 0, 1)
			p.Hand = []*CardInstance{tapScroll, otherScroll}
			placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
			setAllElements(p, 8)
			data := map[string]any{}
			switch kind {
			case "two skills":
				data["skill_ids"] = []any{p.Skills[0].InstanceID, p.Skills[1].InstanceID}
			case "two scrolls":
				data["scroll_ids"] = []any{tapScroll.InstanceID, otherScroll.InstanceID}
			case "skill and scroll":
				data["skill_ids"] = []any{p.Skills[0].InstanceID}
				data["scroll_ids"] = []any{tapScroll.InstanceID}
			}
			snapshot := func() []byte {
				t.Helper()
				data, err := json.Marshal(e.State.Players)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			before, events := snapshot(), len(e.log)
			if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: data}); err == nil {
				t.Fatal("two main defenses must be rejected")
			}
			if !bytes.Equal(snapshot(), before) || len(e.log) != events || e.State.PendingSpell != incoming ||
				e.State.Phase != PhaseDefenseWindow || e.State.PendingAction != nil {
				t.Fatal("invalid defense must not prompt, spend, tap, move cards or resolve the incoming spell")
			}
			// The same window remains live for a corrected single-main defense.
			if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: map[string]any{
				"skill_ids": []any{p.Skills[0].InstanceID}, "boost_ids": []any{p.Skills[1].InstanceID},
			}}); err != nil {
				t.Fatal(err)
			}
			if !p.Skills[0].IsHorizontal || !p.Skills[1].IsHorizontal || e.State.PendingSpell != nil {
				t.Fatal("a corrected main and boost should be used normally")
			}
		})
	}
}

func TestDuelDefenseEstimateCannotStackTwoMainOnlySpells(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[1]
	p.Skills[0], p.Skills[1] = readySkill(baseCard(t, "3111102"), 1), readySkill(baseCard(t, "3421103"), 1)
	setAllElements(p, 10)
	e.addNextElementSpellPowerBonus(1, "火", 3)
	obs, err := e.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	// Both spells prohibit their own use as boosters. The higher single
	// defense is the six-power fire spell with the one-shot +3 modifier.
	if obs.EnemyDefensePower == nil || *obs.EnemyDefensePower != 9 {
		t.Fatalf("public estimate must choose the stronger legal main: %v", obs.EnemyDefensePower)
	}
}
