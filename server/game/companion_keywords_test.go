package game

import (
	"testing"

	"eraofarcane/model"
)

func TestPrintedTauntCompanionsExtendSpellRange(t *testing.T) {
	for _, number := range []string{
		"1011001", "1011002", "1011103", "1021110", "1111001", "1111003", "1111103",
		"1211003", "1221103", "1221106", "1221108", "1221115", "1311003", "1321010",
		"1321112", "1421016", "1421104", "1421112", "1511003", "1521101", "1621110", "1621115",
	} {
		t.Run(number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
			unit := placeUnit(baseCard(t, number), 1, 1, 2, e)
			e.ApplyKeywordOnEnter(unit)
			if cardToInfo(unit)["has_taunt"] != true || !e.IsInSpellRange(0, 1, 2, false) || e.isPositionInSpellRange(0, 0, 2, false) {
				t.Fatal("printed 引魔 should expose this back-row unit and only its own cell")
			}
			e.grantStealth(unit, 1)
			if e.IsInSpellRange(0, 1, 2, true) || e.isPositionInSpellRange(0, 1, 2, false) {
				t.Fatal("stealth should take priority over 引魔")
			}
		})
	}
}

func TestTorchWitchPrayerOnlyGrantsLightToAdjacentCompanion(t *testing.T) {
	e, _ := displaySpellDuel(t, "3121001")
	witch := placeUnit(baseCard(t, "1521014"), 0, 1, 0, e)
	adjacent := placeUnit(baseCard(t, "1021002"), 0, 0, 0, e)
	diagonal := placeUnit(baseCard(t, "1021002"), 0, 0, 1, e)
	e.triggerEffects(TriggerOnEnter, witch, nil, nil)
	e.triggerPrayerAbilities(0)
	if p := e.State.PendingAction; witch.Statuses[StatusBurn] != 2 || p == nil || p.Type != "torch_witch_prayer" ||
		len(p.Candidates) != 1 || p.Candidates[0]["instance_id"] != adjacent.InstanceID {
		t.Fatalf("expected burn 2 and only the adjacent companion, burn=%d pending=%v", witch.Statuses[StatusBurn], p)
	}
	resolvePendingSelection(t, e, 0, adjacent.InstanceID)
	if effectiveElementsGain(adjacent)[model.ElementLight] != 1 || effectiveElementsGain(diagonal)[model.ElementLight] != 0 {
		t.Fatal("the prayer should grant 1 light load only to the chosen companion")
	}
}

func TestRadiantGuardCountsLastTurnDamageToAnyFriendlyUnit(t *testing.T) {
	for _, target := range []string{"hero", "companion", "shield", "life payment"} {
		t.Run(target, func(t *testing.T) {
			e, _ := displaySpellDuel(t, "3411102")
			ps := e.State.Players[0]
			guard := NewCardInstance(baseCard(t, "1521107"), 0, 1)
			free := func() bool { return e.effectiveCardPlayCost(ps, guard)[model.ElementLight] == 0 }
			unit := ps.Hero
			switch target {
			case "companion":
				unit = placeUnit(baseCard(t, "1021002"), 0, 0, 0, e)
			case "shield":
				ps.Shield = 1
			case "life payment":
				e.resolveTurnStartObservers(0)
				resolvePendingSelection(t, e, 0, unit.InstanceID+":")
			}
			if target != "life payment" {
				e.ApplyDamage(DamageRequest{Target: unit, Amount: 1, Kind: "spell", Source: readySkill(baseCard(t, "3121001"), 1)})
			}
			if free() {
				t.Fatal("this turn's damage must not waive entry costs yet")
			}
			e.rollFriendlyUnitDamageHistory()
			if free() != (target == "hero" || target == "companion") {
				t.Fatalf("wrong entry cost after %s: %v", target, e.effectiveCardPlayCost(ps, guard))
			}
			e.rollFriendlyUnitDamageHistory()
			if free() {
				t.Fatal("damage two turns ago must not waive entry costs")
			}
		})
	}
}
