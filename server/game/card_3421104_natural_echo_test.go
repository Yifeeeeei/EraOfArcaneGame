package game

import (
	"testing"

	"eraofarcane/model"
)

func activateNaturalEcho(t *testing.T, e *Engine, echo, support *CardInstance) {
	t.Helper()
	if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
		"instance_id": echo.InstanceID, "ability_type": "per_turn",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := resolvePendingSelectionWithData(e, 0, []string{support.InstanceID}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestNaturalEchoNextUseSpendsPowerAndTargetTogether(t *testing.T) {
	for _, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		t.Run(string(role), func(t *testing.T) {
			e, echo := displaySpellDuel(t, "3421104")
			owner := e.State.Players[0]
			support := placeUnit(baseCard(t, "1421101"), 0, 0, 0, e)
			setElementsGain(support, map[string]int{model.ElementEarth: 2})
			placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			resonance := readySkill(baseCard(t, "3421013"), 0)
			strike := readySkill(baseCard(t, "3421003"), 0)
			strike.Statuses[StatusMastery] = 1
			owner.Skills[1], owner.Skills[2] = resonance, strike
			activateNaturalEcho(t, e, echo, support)
			if got := e.effectiveSkillPowerForPurpose(0, echo, role); got != echo.Card.Power+2 {
				t.Fatalf("charged power = %d", got)
			}
			if !e.hasNextDriveSpellExtraTarget(owner, echo) || e.hasNextDriveSpellExtraTarget(owner, resonance) {
				t.Fatal("the next-use target must belong to Natural Echo alone")
			}
			act := func(seat int, action ActionMessage) {
				t.Helper()
				if err := e.HandleAction(seat, action); err != nil {
					t.Fatal(err)
				}
			}
			if role == skillPurposeAttack || role == skillPurposeAttackBoost {
				// Declining the optional target also consumes this use.
				cast := modifierAttack(echo)
				if role == skillPurposeAttackBoost {
					cast = modifierAttack(resonance, strike, echo)
				}
				act(0, cast)
				if role == skillPurposeAttackBoost {
					assertDisplayedCast(t, e, 9, 1, 19)
				}
				act(1, ActionMessage{Action: "no_defend"})
			} else {
				act(0, ActionMessage{Action: "end_turn"})
				setAllElements(owner, 20)
				attack := readySkill(baseCard(t, "3121001"), 1)
				e.State.Players[1].Skills[0] = attack
				act(1, modifierAttack(attack))
				main, boost := echo, strike
				if role == skillPurposeDefenseBoost {
					main, boost = strike, echo
				}
				act(0, ActionMessage{Action: "defend", Data: map[string]any{
					"skill_ids": []any{main.InstanceID}, "boost_ids": []any{boost.InstanceID},
				}})
			}
			if e.hasNextDriveSpellExtraTarget(owner, echo) || e.allowsSameSpellExtraTarget(owner, echo) ||
				e.effectiveSpellPower(0, echo, nil) != echo.Card.Power {
				t.Fatalf("stale bonus after %s: %+v", role, owner.TempModifiers)
			}
			if role == skillPurposeAttackBoost {
				act(0, ActionMessage{Action: "end_turn"})
				act(1, ActionMessage{Action: "end_turn"})
				setAllElements(owner, 20)
				cast := modifierAttack(echo)
				cast.Data["extra_target_col"], cast.Data["extra_target_row"] = 0, 0
				act(0, cast)
				if spell := e.State.PendingSpell; spell == nil || len(spell.ExtraTargets) != 0 || spell.TotalPower != echo.Card.Power {
					t.Fatal("an earlier boost leaked an extra target into next turn's attack")
				}
			}
		})
	}
}

func TestNaturalEchoTargetRequiresActivation(t *testing.T) {
	e, echo := displaySpellDuel(t, "3421104")
	support := placeUnit(baseCard(t, "1421101"), 0, 0, 0, e)
	setElementsGain(support, map[string]int{model.ElementEarth: 2})
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	assertTargets := func(want bool) {
		t.Helper()
		info := displayedSpell(t, e)
		if info["requires_extra_target"] != false || info["extra_target_can_repeat"] != want {
			t.Fatalf("client printed and repeat flags = %v, %v", info["requires_extra_target"], info["extra_target_can_repeat"])
		}
		active := false
		for _, m := range e.GetStateForPlayer(0)["you"].(map[string]any)["temp_modifiers"].([]TemporaryModifier) {
			active = active || m.Type == TempModNextSpellExtraTarget && m.RemainingUses > 0 && m.TargetInstanceID == echo.InstanceID
		}
		if active != want {
			t.Fatalf("client extra target = %t; want %t", active, want)
		}
		obs, err := e.ObserveDecision(0)
		if err != nil {
			t.Fatal(err)
		}
		extra := false
		for _, target := range obs.Cards[echo.InstanceID].Targets {
			extra = extra || target.ExtraTarget != nil
		}
		if extra != want {
			t.Fatalf("AI extra target = %t; want %t", extra, want)
		}
	}
	assertTargets(false)
	cast := modifierAttack(echo)
	cast.Data["extra_target_col"], cast.Data["extra_target_row"] = 0, 0
	activateNaturalEcho(t, e, echo, support)
	assertTargets(true)
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if spell := e.State.PendingSpell; spell == nil || len(spell.ExtraTargets) != 1 || spell.TotalPower != echo.Card.Power+2 {
		t.Fatal("charged attack lost its target or power")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	e.resetCard(echo)
	assertTargets(false)
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if spell := e.State.PendingSpell; spell == nil || len(spell.ExtraTargets) != 0 || spell.TotalPower != echo.Card.Power {
		t.Fatal("a stale extra target must not be applied a second time")
	}
}

func TestNaturalEchoRepeatedActivationWithBloodShadow(t *testing.T) {
	for _, extra := range []int{0, 1} {
		e, echo := displaySpellDuel(t, "3421104")
		p := e.State.Players[0]
		support := placeUnit(baseCard(t, "1421101"), 0, 0, 0, e)
		setElementsGain(support, map[string]int{model.ElementEarth: 3})
		placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
		activateNaturalEcho(t, e, echo, support)
		for _, seat := range []int{0, 1} {
			if err := e.HandleAction(seat, ActionMessage{Action: "end_turn"}); err != nil {
				t.Fatal(err)
			}
		}
		setAllElements(p, 20)
		activateNaturalEcho(t, e, echo, support)
		body := placeUnit(baseCard(t, "1601101"), 0, 2, 0, e)
		moon := readySkill(baseCard(t, "3611101"), 0)
		moon.Statuses[redMoonMarkerStatus], moon.Statuses[StatusAbilityDuration] = 1, 1
		p.Skills[1] = moon
		e.refreshRedMoonState(0)
		if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
			"instance_id": body.InstanceID, "ability_type": "per_turn",
		}}); err != nil {
			t.Fatal(err)
		}
		cast := modifierAttack(echo)
		if extra == 1 {
			cast.Data["extra_target_col"], cast.Data["extra_target_row"] = 0, 0
		}
		if err := e.HandleAction(0, cast); err != nil {
			t.Fatal(err)
		}
		if s := e.State.PendingSpell; s == nil || s.TotalPower != echo.Card.Power+4 || len(s.ExtraTargets) != extra {
			t.Fatalf("expected 7 power with %d extra targets", extra)
		}
		if e.hasNextDriveSpellExtraTarget(p, echo) || e.allowsSameSpellExtraTarget(p, echo) || e.extraTargetIgnoresRange(0, echo) {
			t.Fatalf("next-cast target persisted with %d extra targets: %+v", extra, p.TempModifiers)
		}
	}
}
