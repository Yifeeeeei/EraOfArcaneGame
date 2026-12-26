package game

import (
	"testing"

	"eraofarcane/model"
)

func TestOfferingTorchTransfersCurrentStats(t *testing.T) {
	for _, tc := range []struct {
		name, card    string
		power, attack int
	}{
		{"aura", "3121001", 4, 2},
		{"dynamic", "3101002", 5, 2},
		{"sandstorm", "3121001", 1, 0},
		{"temporary", "3121001", 3, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, source := displaySpellDuel(t, tc.card)
			p := e.State.Players[0]
			switch tc.name {
			case "aura":
				placeUnit(baseCard(t, "1011103"), 0, 0, 0, e)
			case "dynamic":
				source.PowerBonus = 5 - source.Card.Power
			case "sandstorm":
				storm := readySkill(baseCard(t, "3421015"), 1)
				storm.Statuses[StatusAbilityDuration] = 1
				e.State.Players[1].Skills[0] = storm
			case "temporary":
				rider := placeUnit(baseCard(t, "1121109"), 0, 0, 0, e)
				if err := (Card1121109DivineFireRider{}).OnEnter(e.skillContext(0, rider)); err != nil {
					t.Fatal(err)
				}
				resolvePendingSelection(t, e, 0, "attack")
			}
			display := displayedSpell(t, e)
			if display["power"] != tc.power || display["current_attack"] != tc.attack {
				t.Fatalf("source stats: %v/%v", display["power"], display["current_attack"])
			}
			e.addTemporaryModifier(0, TemporaryModifier{Type: TempModNextSkillUseAttackBonus, TargetInstanceID: source.InstanceID, Amount: 5, RemainingUses: 1})
			target := readySkill(baseCard(t, "3121002"), 0)
			p.Skills[1] = target
			torch := NewCardInstance(baseCard(t, "2121110"), 0, 1)
			p.Hand = []*CardInstance{torch}
			if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": torch.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			resolvePendingSelection(t, e, 0, source.InstanceID)
			resolvePendingSelection(t, e, 0, target.InstanceID)
			if target.PowerBonus != tc.power || target.AttackBonus != tc.attack {
				t.Fatalf("transferred %d/%d", target.PowerBonus, target.AttackBonus)
			}
		})
	}
}

func TestSnowFoxRetargetPreservesCastPierce(t *testing.T) {
	for _, mode := range []string{"boost", "main", "ordinary", "stealth"} {
		t.Run(mode, func(t *testing.T) {
			id := "3121001"
			if mode == "main" {
				id = "3121015"
			}
			e, main := displaySpellDuel(t, id)
			fox := placeUnit(baseCard(t, "1221114"), 1, 0, 0, e)
			placeUnit(baseCard(t, "1021001"), 1, 2, 0, e)
			hero := e.State.Players[1].Hero
			cast := modifierAttack(main)
			if mode == "boost" || mode == "stealth" {
				boost := readySkill(baseCard(t, "3121015"), 0)
				e.State.Players[0].Skills[1] = boost
				cast = modifierAttack(main, boost)
			}
			if mode == "boost" || mode == "main" {
				cast.Data["target_col"], cast.Data["target_row"] = 1, 1
			}
			if mode == "stealth" {
				hero.Statuses[StatusStealth] = 1
			}
			if err := e.HandleAction(0, cast); err != nil {
				t.Fatal(err)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "react_spell", Data: map[string]any{"instance_id": fox.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			resolvePendingSelection(t, e, 1, positionSelectionID(Position{Col: 0, Row: 2}))
			pending := e.State.PendingAction
			want := mode == "boost" || mode == "main"
			if pending == nil || pending.Type != "jade_faced_snow_fox_retarget" || candidateContains(pending.Candidates, hero.InstanceID) != want {
				t.Fatalf("wrong retarget candidates: %+v", pending)
			}
			if want {
				resolvePendingSelection(t, e, 0, hero.InstanceID)
				if e.State.Phase != PhaseDefenseWindow || e.State.PendingSpell == nil || e.State.PendingSpell.Target.Position != *hero.Position {
					t.Fatal("retarget did not resume defense")
				}
			}
		})
	}
}

func TestDispelDefenseOnlyBoosts(t *testing.T) {
	for _, mode := range []string{"boost", "both", "main", "decline", "attack", "other_boost"} {
		t.Run(mode, func(t *testing.T) {
			attackID, mainID := "3121001", "3121001"
			if mode == "both" || mode == "main" {
				mainID = "3121012"
			}
			if mode == "attack" {
				attackID = "3121111"
			}
			e, attack := displaySpellDuel(t, attackID)
			placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
			owner := 0
			if mode == "attack" {
				owner = 1
			}
			p := e.State.Players[owner]
			dispel := readySkill(baseCard(t, "3021010"), owner)
			p.Skills[1] = dispel
			main := readySkill(baseCard(t, mainID), 1)
			boost := readySkill(baseCard(t, "3121013"), 1)
			cast := modifierAttack(attack)
			if mode == "attack" {
				boost = readySkill(baseCard(t, "3121012"), 0)
				e.State.Players[0].Skills[1] = boost
				cast = modifierAttack(attack, boost)
			} else {
				e.State.Players[1].Skills[0], e.State.Players[1].Skills[1] = main, boost
			}
			if err := e.HandleAction(0, cast); err != nil {
				t.Fatal(err)
			}
			if mode != "attack" {
				boosts := []any{boost.InstanceID}
				if mode == "other_boost" {
					other := readySkill(baseCard(t, "3121002"), 1)
					e.State.Players[1].Skills[2] = other
					boosts = append(boosts, other.InstanceID)
				}
				if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{main.InstanceID}, "boost_ids": boosts}}); err != nil {
					t.Fatal(err)
				}
			}
			pa := e.State.PendingAction
			if pa == nil || pa.PlayerID != owner || pa.Type != "dispel_defense_spell" || !candidateContains(pa.Candidates, boost.InstanceID) || candidateContains(pa.Candidates, main.InstanceID) != (mainID == "3121012") {
				t.Fatalf("wrong dispel choices: %+v", pa)
			}
			p.Elements = map[string]int{model.ElementFire: 1}
			if mode == "decline" {
				resolvePendingSelection(t, e, owner)
				if dispel.IsHorizontal || dispel.Statuses[StatusCooldown] != 0 || p.Elements[model.ElementFire] != 1 {
					t.Fatal("spent declined reaction")
				}
				return
			}
			id := boost.InstanceID
			if mode == "main" {
				id = main.InstanceID
			}
			resolvePendingSelection(t, e, owner, id)
			if !dispel.IsHorizontal || dispel.Statuses[StatusCooldown] != 1 || !boost.IsHorizontal || p.Elements[model.ElementFire] != 0 {
				t.Fatal("wrong paid uses")
			}
			if mode == "attack" {
				s := e.State.PendingSpell
				if e.State.Phase != PhaseDefenseWindow || s == nil || len(s.BoostSkills) != 0 || len(s.attackBoostUses()) != 1 || s.TotalPower != attack.Card.Power {
					t.Fatalf("wrong attack after cancellation: %+v", s)
				}
				return
			}
			event := displaySpellEvent(t, e, "defense_attempt")
			sources := event["power_sources"].([]SpellPowerSource)
			if mode == "other_boost" {
				other := e.State.Players[1].Skills[2]
				if len(sources) != 2 || sources[0].InstanceID != main.InstanceID || sources[1].InstanceID != other.InstanceID ||
					event["defense_power"] != main.Card.Power+other.Card.Power || !other.IsHorizontal {
					t.Fatalf("remaining defense was not recalculated: %+v", sources)
				}
				return
			}
			if len(sources) != 1 || sources[0].InstanceID == id || sources[0].IsMain != (mode != "main") {
				t.Fatalf("wrong remaining sources: %+v", sources)
			}
		})
	}
}

func TestDispelKeepsOtherBoostsAfterIceDissolve(t *testing.T) {
	e, _, ice, _ := iceBoostDuel(t, 1)
	attacker, defender := e.State.Players[0], e.State.Players[1]
	main := readySkill(baseCard(t, "3121111"), 0)
	first := readySkill(baseCard(t, "3121012"), 0)
	later := readySkill(baseCard(t, "3121013"), 0)
	attacker.Skills[0], attacker.Skills[1], attacker.Skills[2] = main, first, later
	dispel := readySkill(baseCard(t, "3021010"), 1)
	defender.Skills[0] = dispel
	if err := e.HandleAction(0, modifierAttack(main, first)); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 1)
	if err := e.HandleAction(1, ActionMessage{Action: "react_spell", Data: map[string]any{"instance_id": ice.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 1, main.InstanceID)
	resolvePendingSelection(t, e, 0, later.InstanceID)
	pa := e.State.PendingAction
	if pa == nil || pa.Type != "dispel_defense_spell" || len(pa.Candidates) != 1 || !candidateContains(pa.Candidates, later.InstanceID) {
		t.Fatalf("expected only newly added boost: %+v", pa)
	}
	resolvePendingSelection(t, e, 1, later.InstanceID)
	spell := e.State.PendingSpell
	if spell == nil || e.State.Phase != PhaseDefenseWindow || len(spell.BoostSkills) != 1 || spell.BoostSkills[0] != first ||
		len(spell.attackBoostUses()) != 2 || spell.TotalPower != first.Card.Power || spell.PowerSources[0].Power != 0 {
		t.Fatalf("wrong remaining power or uses: %+v", spell)
	}
}

func TestDispelZeroPowerDefenseWithIceDissolveReady(t *testing.T) {
	e, attack, ice, _ := iceBoostDuel(t, 0)
	p := e.State.Players[0]
	dispel := readySkill(baseCard(t, "3021010"), 0)
	p.Skills[1], p.Skills[4] = ice, dispel
	defense := readySkill(baseCard(t, "3121012"), 1)
	defense.PowerBonus = -defense.Card.Power
	e.State.Players[1].Skills[0] = defense
	if err := e.HandleAction(0, modifierAttack(attack)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{defense.InstanceID}}}); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction == nil || !candidateContains(e.State.PendingAction.Candidates, defense.InstanceID) {
		t.Fatal("zero-power defense should be eligible for dispel")
	}
	resolvePendingSelection(t, e, 0, defense.InstanceID)
	if !dispel.IsHorizontal || ice.IsHorizontal {
		t.Fatal("wrong reaction spent")
	}
}
