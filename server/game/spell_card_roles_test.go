package game

import (
	"testing"

	"eraofarcane/model"
)

func TestCardPowerDistinguishesMainAndBoost(t *testing.T) {
	for _, tc := range []struct {
		number string
		spell  string
		deltas [4]int
	}{
		{"2021009", "3121001", [4]int{-2, -2, 0, 0}}, // 誓约之戒
		{"2021013", "3121001", [4]int{2, 2, 0, 0}},   // 断绝之刃
		{"1121107", "3121001", [4]int{2, 0, 0, 0}},   // 失控的神火兽
		{"1521013", "3121001", [4]int{2, 0, 0, 0}},   // 神火兽
		{"2511002", "3121001", [4]int{0, 0, 2, 0}},   // 辉之盾 闪耀
		{"3221009", "3221009", [4]int{2, 2, 0, 0}},   // 冰霜利刃
		{"3521013", "3521013", [4]int{0, 0, 2, 2}},   // 月之辉
	} {
		t.Run(tc.number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			ps := e.State.Players[0]
			card := readySkill(baseCard(t, tc.spell), 0)
			ps.Skills[0] = card
			if tc.number != tc.spell {
				aura := baseCard(t, tc.number)
				if aura.IsCompanion() {
					placeUnit(aura, 0, 0, 0, e)
				} else {
					ps.Equipment[0] = NewCardInstance(aura, 0, 1)
				}
			}
			for i, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
				want := card.Card.Power + tc.deltas[i]
				if got := e.effectiveSkillPowerForPurpose(0, card, role); got != want {
					t.Errorf("%s power = %d, want %d", role, got, want)
				}
			}
			if got := e.currentSpellPower(card); got != card.Card.Power {
				t.Errorf("undeclared power = %d, want %d", got, card.Card.Power)
			}
		})
	}
}

func TestMainDefenseCostAndIntrinsicMastery(t *testing.T) {
	e := setupReportedBugEngine(t)
	ps := e.State.Players[1]
	array := readySkill(baseCard(t, "3421108"), 1)
	shelter := readySkill(baseCard(t, "3421001"), 1)
	ps.Skills[0], ps.Skills[1] = array, shelter
	for _, role := range []skillPurpose{skillPurposeDefend, skillPurposeDefenseBoost} {
		cost := e.effectiveSkillUseCostForPurpose(ps, array, role)
		want := 3
		if role == skillPurposeDefend {
			want = 2
		}
		if cost[model.ElementEarth] != want {
			t.Errorf("御守石阵 %s cost = %v, want %d earth", role, cost, want)
		}
		for level, power := range []int{2, 4, 4, 6} {
			shelter.Statuses[StatusMastery] = level
			if got := e.effectiveSkillPowerForPurpose(1, shelter, role); got != power {
				t.Errorf("森林的庇护 mastery %d as %s = %d, want %d", level, role, got, power)
			}
			if got := e.currentSpellPower(shelter); got != power {
				t.Errorf("森林的庇护 mastery %d current power = %d, want %d", level, got, power)
			}
		}
	}
}

func TestUndercurrentChecksItsOwnAttackOnly(t *testing.T) {
	e := setupReportedBugEngine(t)
	stealth := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	stealth.Statuses[StatusStealth] = 1
	target := SpellTarget{Type: "unit", Position: *stealth.Position}
	first, second := readySkill(baseCard(t, "3221106"), 0), readySkill(baseCard(t, "3221106"), 0)
	if got := e.effectiveSpellPower(0, first, []*CardInstance{second}, target); got != first.Card.Power+second.Card.Power+2 {
		t.Fatalf("暗流涌动 should add +2 once for the main attack, got %d", got)
	}
}

func TestMoonlitSpiritAndIllusionRequireMainAttack(t *testing.T) {
	for _, tc := range []struct {
		purpose skillPurpose
		number  string
		attack  bool
	}{
		{skillPurposeAttack, "3121001", true},
		{skillPurposeAttackBoost, "3121001", false},
		{skillPurposeDefend, "3121001", false},
		{skillPurposeDefenseBoost, "3121001", false},
		{skillPurposeAttack, "3021002", false}, // A sorcery shares the casting action.
	} {
		t.Run(string(tc.purpose)+tc.number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			spirit := placeUnit(baseCard(t, "1521101"), 0, 0, 0, e)
			illusion := NewCardInstance(baseCard(t, "2321010"), 1, 1)
			spell := readySkill(baseCard(t, tc.number), 0)
			e.State.PendingSpell = &SpellCast{Skill: spell, AttackerID: 0}
			data := map[string]any{"cast_player": 0, "attacker": 0, "purpose": string(tc.purpose), "boost_use": isBoostPurpose(tc.purpose)}
			e.triggerEffects(TriggerOnSpellCast, spirit, spell, data)
			if spirit.Statuses[moonlitSpiritAuraSpentStatus] != 0 {
				t.Fatal("月霞之灵 lost its aura before the attack resolved")
			}
			if got := e.counterTrapConditionMet(illusion, TriggerOnSpellCast, spell, data); got != tc.attack {
				t.Errorf("幻术卷轴 counter = %v", got)
			}
			e.completePendingSpell(e.State.PendingSpell)
			if got := spirit.Statuses[moonlitSpiritAuraSpentStatus] > 0; got != tc.attack {
				t.Errorf("月霞之灵 aura spent = %v", got)
			}
		})
	}
}

func TestDefendingSpellsRetainAuraAndAllGeneralCastTriggers(t *testing.T) {
	e := setupReportedBugEngine(t)
	a, d := e.State.Players[0], e.State.Players[1]
	spirit := placeUnit(baseCard(t, "1521101"), 1, 0, 0, e)
	bow := NewCardInstance(baseCard(t, "2211002"), 1, 1)
	d.Equipment[0] = bow
	a.Skills[0] = readySkill(baseCard(t, "3121001"), 0)
	a.Skills[1] = readySkill(baseCard(t, "3121001"), 0)
	a.Elements[model.ElementFire] = 2
	d.Elements[model.ElementFire] = 3
	for i := 0; i < 3; i++ {
		d.Skills[i] = readySkill(baseCard(t, "3121001"), 1)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": a.Skills[0].InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0,
		"boost_ids": []any{a.Skills[1].InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{
		"skill_ids": []any{d.Skills[0].InstanceID}, "boost_ids": []any{d.Skills[1].InstanceID, d.Skills[2].InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	if spirit.Statuses[moonlitSpiritAuraSpentStatus] != 0 {
		t.Fatal("defending or boosting defense spent 月霞之灵")
	}
	if marks := bow.Statuses[winterBowWaterMark]; marks != 5 {
		t.Fatalf("嗜魔弓 should count both main spells and all three boosts, got %d", marks)
	}
}

func TestBoostCannotClaimMainDefenseOutcome(t *testing.T) {
	for _, number := range []string{"3121013", "3121101", "2121109", "3221102", "3121102", "3221014", "3321104", "3621014", "3201001", "3221103", "3321015", "3121111", "3621109"} {
		t.Run(number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			a, d := e.State.Players[0], e.State.Players[1]
			a.Hero = placeUnit(baseCard(t, "4311003"), 0, 0, 0, e)
			attack := readySkill(baseCard(t, "3321002"), 0)
			main := readySkill(baseCard(t, "3121001"), 1)
			boost := readySkill(baseCard(t, number), 1)
			a.Skills[0], d.Skills[0] = attack, main
			hp := a.Hero.CurrentLife
			data := map[string]any{
				"attacker": 0, "defender": 1, "attack_skill": attack,
				"defense_skills": []*CardInstance{main}, "defense_boosts": []*CardInstance{boost},
				"defense_success": number != "3321015", "attack_power": 1, "defense_power": 9,
			}
			triggered := func() bool {
				return e.State.PendingAction != nil || d.Shield != 0 || d.Elements[model.ElementWater] != 0 || len(d.TempModifiers) != 0 ||
					a.Hero.CurrentLife != hp || a.Hero.Statuses[StatusBurn]+a.Hero.Statuses[StatusFreeze]+a.Hero.Statuses[StatusStun] != 0 ||
					attack.Statuses[StatusWeaken] != 0 || main.PowerBonus != 0
			}
			e.triggerEffects(TriggerOnDefend, boost, nil, data)
			if triggered() {
				t.Fatalf("%s obtained a main spell outcome while only boosting", boost.Card.Name)
			}
			data["defense_skills"], data["defense_boosts"] = data["defense_boosts"], data["defense_skills"]
			e.triggerEffects(TriggerOnDefend, boost, nil, data)
			if !triggered() {
				t.Fatalf("%s should still trigger when acting as the main defender", boost.Card.Name)
			}
		})
	}
}

func TestExplicitWeakenIncludesDefenseBoosts(t *testing.T) {
	for _, number := range []string{"2601001", "3621109"} {
		t.Run(number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			attack := readySkill(baseCard(t, "3621109"), 0)
			source, amount := attack, 1
			if number == "2601001" {
				source, amount = NewCardInstance(baseCard(t, number), 0, 1), 2
			}
			main := readySkill(baseCard(t, "3121001"), 1)
			boosts := []*CardInstance{readySkill(baseCard(t, "3121001"), 1), readySkill(baseCard(t, "3321002"), 1)}
			e.triggerEffects(TriggerOnDefend, source, nil, map[string]any{
				"attacker": 0, "defender": 1, "attack_skill": attack, "defense_success": true,
				"defense_skills": []*CardInstance{main}, "defense_boosts": boosts,
			})
			for _, spell := range append([]*CardInstance{main}, boosts...) {
				if got := spell.Statuses[StatusWeaken]; got != amount {
					t.Fatalf("%s should weaken main and boosts by %d, got %d", source.Card.Name, amount, got)
				}
			}
		})
	}
}

func TestQuicksandCooldownAndPrintedPower(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		defend, shield, boost, skipPrinted bool
		external, wantCooldown             int
	}{
		{name: "hit", wantCooldown: 1},
		{name: "prevented hit", shield: true, wantCooldown: 1},
		{name: "miss", defend: true},
		{name: "miss with added cooldown", defend: true, external: 2, wantCooldown: 2},
		{name: "miss with printed cooldown skipped", defend: true, skipPrinted: true, external: 2, wantCooldown: 2},
		{name: "boost", defend: true, boost: true, external: 2, wantCooldown: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			a, d := e.State.Players[0], e.State.Players[1]
			sand := readySkill(baseCard(t, "3421014"), 0)
			a.Skills[0] = sand
			a.Elements[model.ElementEarth], a.Elements[model.ElementFire] = 3, 1
			target := placeUnit(baseCard(t, "1021004"), 1, 0, 0, e)
			if tc.shield {
				d.Shield = 10
			}
			data := map[string]any{"instance_id": sand.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0, "area_col": 0, "area_row": 0}
			power := sand.Card.Power
			if tc.boost {
				fire := readySkill(baseCard(t, "3121001"), 0)
				a.Skills[1] = fire
				data = map[string]any{"instance_id": fire.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0, "boost_ids": []any{sand.InstanceID}}
				power += fire.Card.Power
			}
			if tc.external > 0 {
				e.addTemporaryModifier(0, TemporaryModifier{Type: TempModSkillUseCooldownAdd, TargetInstanceID: sand.InstanceID, Amount: tc.external})
			}
			if tc.skipPrinted {
				e.addTemporaryModifier(0, TemporaryModifier{Type: TempModNextNoCooldown, RemainingUses: 1})
			}
			if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: data}); err != nil {
				t.Fatal(err)
			}
			if pending := e.State.PendingSpell; pending == nil || pending.TotalPower != power {
				t.Fatalf("千里流沙 must contribute its printed 6 power, got %+v", pending)
			}
			response := ActionMessage{Action: "no_defend"}
			if tc.defend {
				wall := readySkill(baseCard(t, "3121012"), 1)
				wall.PowerBonus = 10
				d.Skills[0] = wall
				d.Elements[model.ElementFire] = 10
				response = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{wall.InstanceID}}}
			}
			before := target.CurrentLife
			if err := e.HandleAction(1, response); err != nil {
				t.Fatal(err)
			}
			if e.State.PendingSpell != nil || !sand.IsHorizontal || sand.Statuses[StatusCooldown] != tc.wantCooldown {
				t.Fatalf("expected a completed use with cooldown %d, got %d", tc.wantCooldown, sand.Statuses[StatusCooldown])
			}
			if sand.printedCooldownApplied != 0 {
				t.Fatal("the next spell use must not inherit a previous cooldown refund")
			}
			if (target.CurrentLife < before) != (!tc.defend && !tc.shield) {
				t.Fatalf("unexpected hit, life %d -> %d", before, target.CurrentLife)
			}
		})
	}
}
