package game

import (
	"testing"

	"eraofarcane/model"
)

// Room 9829: activating the sorcery followed by three Hail hits and one
// Freezing Current hit used to offer the dragon one hit too early.
func TestDragonSnowfieldCountsOnlyCombatHits(t *testing.T) {
	for _, manual := range []bool{false, true} {
		name := "automatic"
		if manual {
			name = "manual"
		}
		t.Run(name, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			e.SetManualTriggerOrder(0, manual)
			p := e.State.Players[0]
			p.Elements[model.ElementWater] = 20
			snow := readySkill(baseCard(t, "3211102"), 0)
			hail := readySkill(baseCard(t, "3221001"), 0)
			current := readySkill(baseCard(t, "3221003"), 0)
			p.Skills[0], p.Skills[1], p.Skills[2] = snow, hail, current
			target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			placeUnit(baseCard(t, "1121102"), 1, 1, 0, e)
			act := func(seat int, action ActionMessage) {
				t.Helper()
				if err := e.HandleAction(seat, action); err != nil {
					t.Fatalf("%s: %v", action.Action, err)
				}
			}
			act(0, ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": snow.InstanceID}})
			if e.State.PendingAction != nil || e.State.PendingSpell != nil || e.State.Phase != PhaseMain ||
				snow.Statuses[dragonSnowfieldTriggerStatus] != 0 || target.Statuses[StatusFreeze] != 0 {
				t.Fatalf("activation must not count as a hit: pending=%+v statuses=%v", e.State.PendingAction, snow.Statuses)
			}
			if p.Elements[model.ElementWater] != 19 || snow.Statuses[StatusCooldown] != 2 || snow.Statuses[StatusAbilityDuration] != 2 {
				t.Fatalf("activation cost or duration changed: water=%d statuses=%v", p.Elements[model.ElementWater], snow.Statuses)
			}

			// A successful defense must not advance the count.
			defense := readySkill(baseCard(t, "3121001"), 1)
			e.State.Players[1].Skills[0] = defense
			e.State.Players[1].Elements[model.ElementFire] = 1
			act(0, modifierAttack(current))
			act(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{defense.InstanceID}}})
			if e.State.PendingAction != nil || e.State.PendingSpell != nil || snow.Statuses[dragonSnowfieldTriggerStatus] != 0 {
				t.Fatal("a defended spell must not cause a freeze choice or count as a hit")
			}

			// A zero-damage hit still counts, once per spell even for a square.
			life := target.CurrentLife
			hail.AttackBonus, current.AttackBonus = -1, -1
			for i, spell := range []*CardInstance{hail, hail, hail, current, current} {
				spell.IsHorizontal = false
				action := modifierAttack(spell)
				if spell == hail {
					action.Data["area_col"], action.Data["area_row"] = 0, 0
				}
				act(0, action)
				act(1, ActionMessage{Action: "no_defend"})
				if pa := e.State.PendingAction; pa == nil || pa.Type != "dragon_snowfield_freeze" || pa.PlayerID != 0 {
					t.Fatalf("hit %d should let the caster freeze: %+v", i+1, pa)
				}
				resolvePendingSelection(t, e, 0, target.InstanceID)
				if count := snow.Statuses[dragonSnowfieldTriggerStatus]; count != i+1 || target.Statuses[StatusFreeze] != i+1 {
					t.Fatalf("hit %d: triggers=%d freeze=%d", i+1, count, target.Statuses[StatusFreeze])
				}
				if i+1 < 5 && e.State.PendingAction != nil {
					t.Fatalf("extra prompt after hit %d: %+v", i+1, e.State.PendingAction)
				}
			}
			if target.CurrentLife != life {
				t.Fatal("the regression setup requires hits without life loss")
			}
			if pa := e.State.PendingAction; pa == nil || pa.Type != "dragon_snowfield_summon_frost_dragon" {
				t.Fatalf("missing summon on fifth hit: %+v", pa)
			}
		})
	}
}
