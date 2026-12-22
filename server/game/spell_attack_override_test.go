package game

import (
	"slices"
	"testing"

	"eraofarcane/model"
)

func infusedAttackSpell(t *testing.T, number string) (*Engine, *CardInstance) {
	t.Helper()
	e, spell := displaySpellDuel(t, number)
	rune := NewCardInstance(baseCard(t, "2021112"), 0, 1)
	e.State.Players[0].Hand = []*CardInstance{rune}
	if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{
		"instance_id": rune.InstanceID, "payment": map[string]any{model.ElementArcane: float64(2)},
	}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, spell.InstanceID)
	info := displayedSpell(t, e)
	if info["base_attack"] != 1 || info["current_attack"] != 2 || info["attack_before_boosts"] != 2 {
		t.Fatalf("after infusion: printed attack %v, current attack %v, preview %v", info["base_attack"], info["current_attack"], info["attack_before_boosts"])
	}
	return e, spell
}

func TestInfusedSpellAttackMatchesEnemyHits(t *testing.T) {
	for _, number := range []string{"3321001", "3521002"} {
		t.Run(number, func(t *testing.T) {
			e, spell := infusedAttackSpell(t, number)
			action := modifierAttack(spell)
			targets := []*CardInstance{placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)}
			if number == "3321001" {
				targets = append(targets, placeUnit(baseCard(t, "1121102"), 1, 0, 2, e))
				action.Data["extra_target_col"], action.Data["extra_target_row"] = 0, 2
			}
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			assertDisplayedCast(t, e, spell.Card.Power, 2, spell.Card.Power)
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			if hit := displaySpellEvent(t, e, "spell_hit"); hit["damage"] != 2 {
				t.Errorf("hit damage %v, want 2", hit["damage"])
			}
			for _, target := range targets {
				if lost := target.Card.Life - target.CurrentLife; lost != 2 {
					t.Errorf("target at %v lost %d life, want 2", target.Position, lost)
				}
			}
		})
	}
}

func TestInfusedHolyFireCleansesFriendlyTargetEvenWithJointCasting(t *testing.T) {
	e, spell := infusedAttackSpell(t, "3521002")
	ally := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
	ally.Statuses[StatusBurn] = 2
	boost := readySkill(baseCard(t, "3421008"), 0)
	e.State.Players[0].Skills[1] = boost
	noDamage, _ := displayedSpell(t, e)["non_damaging_targets"].([]string)
	if !slices.Contains(noDamage, "0:0:0") || slices.Contains(noDamage, "1:1:1") {
		t.Fatalf("Holy Fire's non-damaging targets = %v", noDamage)
	}
	action := modifierAttack(spell, boost)
	action.Data["target_owner"] = 0
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if hit := displaySpellEvent(t, e, "spell_hit"); hit["damage"] != 0 || ally.CurrentLife != ally.Card.Life || ally.Statuses[StatusBurn] != 0 {
		t.Fatalf("friendly Holy Fire: damage %v, life %d, burn %d", hit["damage"], ally.CurrentLife, ally.Statuses[StatusBurn])
	}
}
