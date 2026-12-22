package game

import (
	"testing"

	"eraofarcane/model"
)

func equipEmeraldForTest(t *testing.T, e *Engine, seat int) *CardInstance {
	t.Helper()
	emerald := e.newCardInstance(baseCard(t, "2411101"), seat, e.State.TurnNumber)
	e.State.Players[seat].Equipment[0] = emerald
	e.triggerEffects(TriggerOnEnter, emerald, nil, nil)
	return emerald
}

func TestEmeraldImmortalitySpendsShieldAndProtectsBreakingHit(t *testing.T) {
	e := setupReportedBugEngine(t)
	defender := e.State.Players[1]
	emerald := equipEmeraldForTest(t, e, 1)
	hero := placeUnit(baseCard(t, "4411002"), 1, 1, 1, e)
	defender.Hero = hero
	life := hero.CurrentLife
	hero.Statuses[StatusFreeze] = 1
	if inactive, _ := e.cardToInfoForPlayer(defender, hero)["suppressed_statuses"].([]string); len(inactive) != 1 || inactive[0] != StatusFreeze {
		t.Fatalf("frozen stack should be marked inactive under the aura: %v", inactive)
	}
	spell := readySkill(baseCard(t, "3121001"), 0)
	actual := map[string]int{}
	hit := DamageRequest{Target: hero, Source: spell, Kind: "spell", Amount: 1, ActualDamage: actual}
	start := len(e.log)
	e.ApplyDamage(hit)
	if defender.Shield != 1 || defender.ShieldBrokenThisTurn || e.hasEffectiveStatus(hero, StatusFreeze) {
		t.Fatal("a partial spell block should spend one shield and keep the aura active")
	}
	hit.Amount = 4
	e.ApplyDamage(hit)
	if defender.Shield != 0 || !defender.ShieldBrokenThisTurn || !e.hasEffectiveStatus(hero, StatusFreeze) {
		t.Fatal("the second spell should break the shield and reactivate existing statuses")
	}
	if _, inactive := e.cardToInfoForPlayer(defender, hero)["suppressed_statuses"]; inactive {
		t.Fatal("the view must reactivate freeze as soon as the shield breaks")
	}
	if hero.CurrentLife != life || hero.DamageTakenThisTurn != 0 || defender.HeroDamageTakenThisTurn != 0 || len(actual) > 0 {
		t.Fatal("no damage or damage statistics should reach the hero on the breaking hit")
	}
	blocks, prevents := 0, 0
	for _, event := range e.log[start:] {
		switch event.Type {
		case "shield_block":
			blocks++
			if event.Data["prevented"] != 1 || event.Data["shield"] != 2-blocks || event.Data["broken"] != (blocks == 2) {
				t.Fatalf("unexpected block event %+v", event.Data)
			}
		case "damage_prevented":
			prevents++
			source, _ := event.Data["source"].(map[string]any)
			if blocks != 2 || event.Data["amount"] != 3 || source["instance_id"] != emerald.InstanceID {
				t.Fatalf("only the overflow should be attributed to Emerald Immortality, got %+v", event.Data)
			}
		case "damage":
			t.Fatal("a fully protected hit must not emit a damage event")
		}
	}
	if blocks != 2 || prevents != 1 {
		t.Fatalf("expected two shield blocks and one overflow prevention, got %d and %d", blocks, prevents)
	}
	hit.Amount = 1
	e.ApplyDamage(hit)
	if hero.CurrentLife != life-1 || actual[hero.InstanceID] != 1 || defender.HeroDamageTakenThisTurn != 1 {
		t.Fatal("the first independent hit at zero shield should deal damage normally")
	}
}

func TestEmeraldImmortalitySharesOneShieldBlockAcrossSpellTargets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		number string
		extra  bool
		damage int
	}{
		{"single", "3121001", false, 3},
		{"area partial", "3121004", false, 1},
		{"area exact", "3121004", false, 2},
		{"area overflow", "3121004", false, 3},
		{"extra target overflow", "3121001", true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			own, enemy := e.State.Players[0], e.State.Players[1]
			equipEmeraldForTest(t, e, 1)
			a := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
			b := placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)
			placeUnit(baseCard(t, "1511101"), 1, 0, 1, e)
			enemy.Deck = []*CardInstance{e.newCardInstance(baseCard(t, "1021001"), 1, 1), e.newCardInstance(baseCard(t, "1021002"), 1, 1)}
			skill := readySkill(baseCard(t, tc.number), 0)
			skill.AttackBonus = tc.damage - skill.Card.Attack
			target := SpellTarget{Type: "unit", Position: *a.Position}
			var extra []SpellTarget
			if tc.extra {
				extra = []SpellTarget{{Type: "unit", Position: *b.Position}}
			}
			units := e.spellHitUnits(0, 1, skill, target, extra)
			expectedTargets := 2
			if tc.name == "single" {
				expectedTargets = 1
			}
			if len(units) != expectedTargets {
				t.Fatalf("wanted %d targets, got %d", expectedTargets, len(units))
			}
			for _, impact := range e.decisionSpellImpacts(0, skill, tc.damage, units) {
				if impact.Damage != 0 || enemy.Shield != 2 {
					t.Fatal("the damage preview should show protection without spending shield")
				}
			}
			e.resolveSpellHit(0, skill, target, nil, extra)
			if enemy.Shield != max(0, 2-tc.damage) || enemy.ShieldBrokenThisTurn != (tc.damage >= 2) ||
				a.CurrentLife != 1 || b.CurrentLife != 2 || enemy.FriendlyUnitDamagedThisTurn || len(enemy.Graveyard) != 0 {
				t.Fatalf("all units should be protected on the same hit, shield=%d life=%d,%d", enemy.Shield, a.CurrentLife, b.CurrentLife)
			}
			if own.SpellHitsThisTurn != 1 || own.SpellHitTargetsThisTurn != expectedTargets || own.SpellDamageThisTurn != 0 {
				t.Fatal("a protected spell still hits all its targets without dealing damage")
			}
			blocks, prevents, breaks := 0, 0, 0
			for _, event := range e.log {
				if event.Type == "shield_block" {
					blocks++
				}
				if event.Type == "damage_prevented" && event.Data["amount"] == 1 {
					prevents++
				}
				if event.Data["effect"] == "ash_kelt_shield_break" {
					breaks++
				}
			}
			wantPrevents, wantBreaks := 0, 0
			if tc.damage > 2 {
				wantPrevents = expectedTargets
			}
			if tc.damage >= 2 {
				wantBreaks = 1
			}
			if blocks != 1 || prevents != wantPrevents || breaks != wantBreaks ||
				len(enemy.Hand) != 2*wantBreaks || enemy.Elements[model.ElementLight] != 2*wantBreaks {
				t.Fatalf("unexpected shield receipts: blocks=%d prevents=%d breaks=%d", blocks, prevents, breaks)
			}
		})
	}
}

func TestEmeraldImmortalityOnlyEnemySpellAttacksConsumeShield(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[1]
	equipEmeraldForTest(t, e, 1)
	unit := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	attacker := placeUnit(baseCard(t, "1021003"), 0, 0, 0, e)
	attacker.IsHorizontal, attacker.CurrentAttack = false, 3
	if err := e.HandleAction(0, ActionMessage{Action: "attack", Data: map[string]any{
		"attacker_id": attacker.InstanceID, "target_col": 0, "target_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	e.ApplyDamage(DamageRequest{Target: unit, Source: attacker, Amount: 2, Kind: "effect"})
	e.ApplyDamage(DamageRequest{Target: unit, Source: readySkill(baseCard(t, "3121001"), 1), Amount: 2, Kind: "spell"})
	unit.Statuses[StatusBurn] = 2
	e.processEndOfTurnStatuses(p)
	if unit.CurrentLife != 2 || unit.Statuses[StatusBurn] != 1 || p.Shield != 2 || p.ShieldBrokenThisTurn {
		t.Fatal("direct attacks, effects, friendly spell damage and burn cannot deplete player shield")
	}
	e.ApplyDamage(DamageRequest{Target: unit, Source: readySkill(baseCard(t, "3121001"), 0), Amount: 2, Kind: "spell"})
	e.processEndOfTurnStatuses(p)
	if p.Shield != 0 || unit.CurrentLife != 1 || unit.Statuses[StatusBurn] != 0 {
		t.Fatal("the next burn tick should damage the unit once the shield is gone")
	}
}

func TestEmeraldImmortalityOnlySpendsTheTargetPlayersShield(t *testing.T) {
	e := setupTeamMatchTest(t)
	equipEmeraldForTest(t, e, 3)
	other, defender := e.State.Players[2], e.State.Players[3]
	other.Shield = 4
	target := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	for _, caster := range []int{2, 0} {
		spell := readySkill(baseCard(t, "3121001"), caster)
		e.ApplyDamage(DamageRequest{Target: target, Source: spell, Amount: 3, Kind: "spell"})
		if target.CurrentLife != 1 || other.Shield != 4 || other.ShieldBrokenThisTurn {
			t.Fatal("the other board should remain untouched")
		}
		if caster == 2 && defender.Shield != 2 {
			t.Fatal("a teammate's spell cannot break the shield")
		}
	}
	if defender.Shield != 0 || !defender.ShieldBrokenThisTurn {
		t.Fatal("an enemy spell must break the targeted player's shield")
	}
}

func TestOtherFieldPreventionRetainsPriorityOverPlayerShield(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[1]
	p.Shield = 2
	placeUnit(baseCard(t, "1511003"), 1, 1, 0, e)
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	spell := readySkill(baseCard(t, "3121001"), 0)
	e.ApplyDamage(DamageRequest{Target: target, Source: spell, Amount: 3, Kind: "spell"})
	if p.Shield != 2 || p.ShieldBrokenThisTurn || target.CurrentLife != 1 {
		t.Fatal("Pegasus still prevents damage before shield absorption")
	}
}
