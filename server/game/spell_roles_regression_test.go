package game

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestDuelDefenseBoostMatchesItsMainAndOwnerPreview(t *testing.T) {
	for _, tc := range []struct {
		main, boost           string
		scroll                bool
		mainPower, boostPower int
	}{
		{"3221004", "3221003", false, 4, 5}, // 激冻寒流 + 寒冰屏障
		{"2221008", "3221003", true, 4, 5},  // 激冻寒流 + 水形之束卷轴
		{"3521013", "3521102", false, 6, 7}, // 神助 + 月之辉
	} {
		t.Run(tc.main, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[1]
			setAllElements(p, 8)
			target := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
			before := target.CurrentLife
			main, boost := readySkill(baseCard(t, tc.main), 1), readySkill(baseCard(t, tc.boost), 1)
			p.Skills[0] = boost
			key := "skill_ids"
			if tc.scroll {
				p.Hand = []*CardInstance{main}
				key = "scroll_ids"
			} else {
				p.Skills[1] = main
			}
			want := tc.mainPower + tc.boostPower
			e.State.Phase = PhaseDefenseWindow
			e.State.PendingSpell = &SpellCast{AttackerID: 0, Skill: readySkill(baseCard(t, "3121001"), 0),
				Target: SpellTarget{Type: "unit", Position: *target.Position}, TotalPower: want}
			const field = "effective_defense_boost_power_by_main"
			info := e.playerStateToInfo(p, true)["skills"].([]any)[0].(map[string]any)
			powers, _ := info[field].(map[string]int)
			if powers[main.InstanceID] != tc.boostPower || info["effective_defense_boost_power"] != tc.boostPower-2 || len(powers) != 1 {
				t.Fatalf("wrong main-dependent preview: base=%v byMain=%v", info["effective_defense_boost_power"], powers)
			}
			public, err := json.Marshal(e.playerStateToInfo(p, false))
			if err != nil || bytes.Contains(public, []byte(field)) || tc.scroll && bytes.Contains(public, []byte(main.InstanceID)) {
				t.Fatalf("opponent learned a private boost choice or hand ID: %v", err)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{
				key: []any{main.InstanceID}, "boost_ids": []any{boost.InstanceID},
			}}); err != nil {
				t.Fatal(err)
			}
			if target.CurrentLife != before || e.State.PendingSpell != nil || !boost.IsHorizontal {
				t.Fatal("the matching boost must defend exactly at threshold")
			}
			for _, event := range e.log {
				if event.Type != "defense_attempt" {
					continue
				}
				sources := event.Data["power_sources"].([]SpellPowerSource)
				if event.Data["defense_power"] != want || len(sources) != 2 || !sources[0].IsMain || sources[1].IsMain ||
					sources[0].Power != tc.mainPower || sources[1].Power != tc.boostPower {
					t.Fatalf("defense power breakdown = %+v", sources)
				}
				return
			}
			t.Fatal("missing defense_attempt")
		})
	}
}

func TestDuelDefenseEstimateUsesMatchingMainBeforeSpendingCharge(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[1]
	p.Skills[0], p.Skills[1] = readySkill(baseCard(t, "3221004"), 1), readySkill(baseCard(t, "3221003"), 1)
	setAllElements(p, 8)
	e.addNextElementSpellPowerBonus(1, "水", 1)
	power := e.decisionDefenseWithOneShotBonuses(p, p.Elements, 0)
	if power == nil || *power != 10 || len(p.TempModifiers) != 1 || p.TempModifiers[0].RemainingUses != 1 {
		t.Fatalf("one-shot estimate should be 4+1 main and 3+2 boost without spending the charge, got %v", power)
	}
}

func TestDuelThreeBoostsPerSideCountAsUsesWithoutClaimingMainEffects(t *testing.T) {
	e := setupReportedBugEngine(t)
	a, d := e.State.Players[0], e.State.Players[1]
	setAllElements(a, 20)
	setAllElements(d, 20)
	target := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
	bow, _ := equipDuelWinterBow(t, e, 0, 0)
	main := readySkill(baseCard(t, "2221008"), 0)
	scroll := readySkill(baseCard(t, "2121003"), 0)
	a.Hand = []*CardInstance{main, scroll}
	a.Skills[0], a.Skills[1] = readySkill(baseCard(t, "3221003"), 0), readySkill(baseCard(t, "3121001"), 0)
	d.Skills[0], d.Skills[1], d.Skills[2] = readySkill(baseCard(t, "3221004"), 1), readySkill(baseCard(t, "3221103"), 1), readySkill(baseCard(t, "3221003"), 1)
	d.Hand = []*CardInstance{readySkill(baseCard(t, "2121003"), 1)}
	const field = "effective_attack_boost_power_by_main"
	owner := e.playerStateToInfo(a, true)["skills"].([]any)[0].(map[string]any)
	powers, _ := owner[field].(map[string]int)
	if len(powers) != 1 || powers[main.InstanceID] != 5 || owner["effective_attack_boost_power"] != 3 {
		t.Fatalf("attack preview must include only matching, different-power mains, got %v", powers)
	}
	if public := e.playerStateToInfo(a, false)["skills"].([]any)[0].(map[string]any); public[field] != nil {
		t.Fatal("an opposing viewer must not see a hand scroll ID")
	}
	attack := duelWinterAttack(main)
	attack.Data["boost_ids"] = []any{a.Skills[0].InstanceID, scroll.InstanceID, a.Skills[1].InstanceID}
	if err := e.HandleAction(0, attack); err != nil {
		t.Fatal(err)
	}
	if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != 16 || len(spell.BoostSkills) != 3 || len(a.Hand) != 0 || bow.Statuses[winterBowWaterMark] != 4 {
		t.Fatalf("expected 4+5+4+3 power, four spell uses and both scrolls paid, spell=%+v marks=%v", spell, bow.Statuses)
	}
	response := ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{d.Skills[0].InstanceID},
		"boost_ids": []any{d.Skills[1].InstanceID, d.Hand[0].InstanceID, d.Skills[2].InstanceID}}}
	if err := e.HandleAction(1, response); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingSpell != nil || len(d.Hand) != 0 || target.CurrentLife != target.Card.Life || d.Shield != 0 || bow.Statuses[winterBowWaterMark] != 8 {
		t.Fatalf("eight uses but no 水镜壁 main defense effect: life=%d shield=%d marks=%v", target.CurrentLife, d.Shield, bow.Statuses)
	}
	for _, source := range []*CardInstance{a.Skills[0], a.Skills[1], d.Skills[0], d.Skills[1], d.Skills[2]} {
		if !source.IsHorizontal {
			t.Fatalf("%s should be tapped", source.Card.Name)
		}
	}
	if totalSpellsCastThisTurn(a) != 4 || totalSpellsCastThisTurn(d) != 4 || a.SpellAttacksThisTurn != 1 || d.SpellAttacksThisTurn != 0 {
		t.Fatalf("only the main attack is an attack, all eight cards are uses: %v %v", a.SpellsCastThisTurn, d.SpellsCastThisTurn)
	}
	if a.LastLowCostWaterSpell == nil || a.LastLowCostWaterSpell.Card.Number != main.Card.Number ||
		d.LastLowCostWaterSpell == nil || d.LastLowCostWaterSpell.Card.Number != d.Skills[0].Card.Number {
		t.Fatal("Water Mirror must remember main spells, never the later water boosts")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if totalSpellsCastThisTurn(a) != 0 || totalSpellsCastThisTurn(d) != 0 {
		t.Fatalf("neither side may carry spell uses into the next turn: %v %v", a.SpellsCastThisTurn, d.SpellsCastThisTurn)
	}
}

func TestDuelCopyPreflightChecksPhysicalSourcesBeforeAsking(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	main, sky, donor := readySkill(baseCard(t, "3011101"), 0), readySkill(baseCard(t, "3311101"), 0), readySkill(baseCard(t, "3221003"), 0)
	p.Skills[0], p.Skills[1], p.Skills[2] = main, sky, donor
	p.Elements = copyElements(sky.Card.ElementsExpense)
	p.Elements["火"] = 7
	placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
	action := duelWinterAttack(main)
	action.Data["boost_ids"] = []any{sky.InstanceID}
	if err := e.HandleAction(0, action); err == nil || e.State.PendingAction != nil || main.IsHorizontal || sky.IsHorizontal || p.Elements["火"] != 7 {
		t.Fatal("seven ordinary fire cannot pay for an arcane-only main, even with a copied boost")
	}
	p.Elements["无"] = 7
	action.Data["boost_ids"] = []any{sky.InstanceID, sky.InstanceID}
	if err := e.HandleAction(0, action); err == nil || e.State.PendingAction != nil || main.IsHorizontal || sky.IsHorizontal {
		t.Fatal("a duplicate physical boost cannot open a suspended copy choice")
	}
	action.Data["boost_ids"] = []any{sky.InstanceID}
	if err := e.HandleAction(0, action); err != nil || e.State.PendingAction == nil || e.State.PendingAction.Type != "spell_copy_choice" {
		t.Fatalf("legal strict payment must allow the copied boost, err=%v", err)
	}
}

func TestDuelCopyPreflightRetainsFriendlyTargetDiscount(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	main, sky, donor := readySkill(baseCard(t, "3121001"), 0), readySkill(baseCard(t, "3311101"), 0), readySkill(baseCard(t, "3221003"), 0)
	p.Skills[0], p.Skills[1], p.Skills[2] = main, sky, donor
	p.Equipment[0] = readySkill(baseCard(t, "2621101"), 0)
	p.Elements = copyElements(sky.Card.ElementsExpense)
	target := placeUnit(baseCard(t, "1021003"), 0, 1, 0, e)
	action := duelWinterAttack(main)
	action.Data["target_owner"] = float64(0)
	action.Data["boost_ids"] = []any{sky.InstanceID}
	action.Data["spell_copies"] = map[string]any{sky.InstanceID: donor.InstanceID}
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if !main.IsHorizontal || !sky.IsHorizontal || donor.IsHorizontal || totalElementCost(p.Elements) != 0 || target.CurrentLife != target.Card.Life-1 {
		t.Fatal("Black Pine Wand reduces the friendly main spell before the physical copy's cost is checked")
	}
}

func TestDuelBoostTransfersOnlyExplicitAttackGrants(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	main := readySkill(baseCard(t, "3121001"), 0)
	mastered := readySkill(baseCard(t, "3421003"), 0)
	mastered.Statuses[StatusMastery] = 3
	joint := readySkill(baseCard(t, "3421008"), 0)
	p.Skills[0], p.Skills[1], p.Skills[2] = main, mastered, joint
	setAllElements(p, 10)
	target := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
	action := duelWinterAttack(main)
	action.Data["boost_ids"] = []any{mastered.InstanceID, joint.InstanceID}
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != main.Card.Power+mastered.Card.Power+2+joint.Card.Power {
		t.Fatalf("mastery power should remain on the boost: %+v", spell)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != target.Card.Life-main.Card.Attack-1 {
		t.Fatalf("Joint Casting grants +1 attack, mastery modifies only the boost's own attack: life=%d", target.CurrentLife)
	}
}

func TestDuelIllegalMainAndBoostCombinationsDoNotSuspendOrSpend(t *testing.T) {
	for _, kind := range []string{"cannot boost main", "cannot boost main with scroll", "copy twice", "copy twice as boost", "scroll twice", "no main"} {
		t.Run(kind, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[1]
			setAllElements(p, 12)
			target := placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
			donor, copyCard, scroll := readySkill(baseCard(t, "3221003"), 1), readySkill(baseCard(t, "3311101"), 1), readySkill(baseCard(t, "2121003"), 1)
			p.Skills[0], p.Skills[1] = donor, copyCard
			p.Hand = []*CardInstance{scroll}
			data := map[string]any{"boost_ids": []any{copyCard.InstanceID}}
			switch kind {
			case "cannot boost main":
				p.Skills[2] = readySkill(baseCard(t, "3001001"), 1)
				data["skill_ids"] = []any{p.Skills[2].InstanceID}
				data["boost_ids"] = []any{donor.InstanceID}
			case "cannot boost main with scroll":
				p.Skills[2] = readySkill(baseCard(t, "3111102"), 1)
				data["skill_ids"] = []any{p.Skills[2].InstanceID}
				data["boost_ids"] = []any{scroll.InstanceID}
			case "copy twice":
				data["skill_ids"] = []any{copyCard.InstanceID}
			case "copy twice as boost":
				data["skill_ids"] = []any{donor.InstanceID}
				data["boost_ids"] = []any{copyCard.InstanceID, copyCard.InstanceID}
			case "scroll twice":
				data["scroll_ids"] = []any{scroll.InstanceID}
				data["boost_ids"] = []any{scroll.InstanceID}
			}
			e.State.Phase = PhaseDefenseWindow
			spell := &SpellCast{AttackerID: 0, Skill: readySkill(baseCard(t, "3121001"), 0), Target: SpellTarget{Type: "unit", Position: *target.Position}, TotalPower: 5}
			e.State.PendingSpell = spell
			before, _ := json.Marshal(p)
			if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: data}); err == nil {
				t.Fatal("illegal combination accepted")
			}
			after, _ := json.Marshal(p)
			if !bytes.Equal(before, after) || e.State.PendingAction != nil || e.State.PendingSpell != spell || e.State.Phase != PhaseDefenseWindow {
				t.Fatal("invalid declaration must not spend, prompt for copy targets or close the window")
			}
		})
	}
}

func TestDuelOnlyMainAttackSuppressesOpponentSpellTriggers(t *testing.T) {
	for _, role := range []string{"main attack", "attack boost", "main defense", "defense boost"} {
		t.Run(role, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			a, d := e.State.Players[0], e.State.Players[1]
			setAllElements(a, 20)
			setAllElements(d, 20)
			placeUnit(baseCard(t, "1021003"), 1, 1, 0, e)
			own, _ := equipDuelWinterBow(t, e, 0, 0)
			other, _ := equipDuelWinterBow(t, e, 1, 0)
			a.Skills[0] = readySkill(baseCard(t, "3121001"), 0)
			d.Skills[0] = readySkill(baseCard(t, "3221103"), 1)
			attack := duelWinterAttack(a.Skills[0])
			defense := ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{d.Skills[0].InstanceID}}}
			wantOther, wantOwn, wantShield := 3, 3, 1
			if role == "main attack" || role == "attack boost" {
				scroll := readySkill(baseCard(t, "2121111"), 0)
				a.Hand = []*CardInstance{scroll}
				if role == "main attack" {
					attack = duelWinterAttack(scroll)
					attack.Data["boost_ids"] = []any{a.Skills[0].InstanceID}
					d.Skills[0].PowerBonus = 10
					counter := readySkill(baseCard(t, "2021018"), 1)
					counter.IsSetCounter = true
					d.Equipment[1] = counter
					wantOther, wantShield = 0, 0
				} else {
					attack.Data["boost_ids"] = []any{scroll.InstanceID}
					d.Skills[0].PowerBonus = 10
				}
			} else {
				scroll := readySkill(baseCard(t, "2121111"), 1)
				d.Hand = []*CardInstance{scroll}
				if role == "main defense" {
					defense.Data = map[string]any{"scroll_ids": []any{scroll.InstanceID}}
					wantOther, wantOwn, wantShield = 2, 2, 0
				} else {
					defense.Data["boost_ids"] = []any{scroll.InstanceID}
				}
			}
			if err := e.HandleAction(0, attack); err != nil {
				t.Fatal(err)
			}
			if e.State.PendingAction != nil || e.State.Phase != PhaseDefenseWindow {
				t.Fatal("the attacking scroll must suppress opposing counters on its boosts")
			}
			if err := e.HandleAction(1, defense); err != nil {
				t.Fatal(err)
			}
			if e.State.PendingSpell != nil || own.Statuses[winterBowWaterMark] != wantOwn || other.Statuses[winterBowWaterMark] != wantOther || d.Shield != wantShield {
				t.Fatalf("wrong suppression for %s: attacker marks=%v defender marks=%v shield=%d", role, own.Statuses, other.Statuses, d.Shield)
			}
		})
	}
}
