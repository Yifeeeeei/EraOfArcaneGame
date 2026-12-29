package game

import "testing"

func castElementalEnchant(t *testing.T, status, attackID string) (*Engine, *CardInstance) {
	t.Helper()
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	setAllElements(p, 20)
	setAllElements(e.State.Players[1], 20)
	p.Skills[0] = readySkill(baseCard(t, "3021007"), 0)
	p.Skills[1] = readySkill(baseCard(t, attackID), 0)
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": p.Skills[0].InstanceID, "target_type": "none",
	}}); err != nil {
		t.Fatal(err)
	}
	if pa := e.State.PendingAction; pa == nil || pa.Type != "elemental_enchant_status" {
		t.Fatalf("expected a choice of enchantment, got %+v", pa)
	}
	resolvePendingSelection(t, e, 0, status)
	if len(p.TempModifiers) != 1 || p.TempModifiers[0].Status != status {
		t.Fatalf("missing enchantment %s: %+v", status, p.TempModifiers)
	}
	return e, p.Skills[1]
}

func hitWithEnchantedSpell(t *testing.T, e *Engine, skill *CardInstance) {
	t.Helper()
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingSpell == nil || e.State.PendingAction != nil {
		t.Fatal("expected defense before choosing a spell to weaken")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
}

func chooseEnchantWeakenTarget(t *testing.T, e *Engine, target *CardInstance) {
	t.Helper()
	pa := e.State.PendingAction
	if pa == nil || pa.Type != "elemental_enchant_weaken" || pa.PlayerID != 0 || pa.MinSelect != 1 || pa.MaxSelect != 1 {
		t.Fatalf("expected caster to choose one enemy spell, got %+v", pa)
	}
	resolvePendingSelection(t, e, 0, target.InstanceID)
	if target.Statuses[StatusWeaken] != 1 || e.State.PendingAction != nil || e.State.PendingSpell != nil || e.State.Phase != PhaseMain {
		t.Fatalf("expected one weaken and no further prompts, statuses=%v pending=%+v phase=%v", target.Statuses, e.State.PendingAction, e.State.Phase)
	}
}

func TestElementalEnchantWeakenChoosesOneEnemySpellPerAreaHit(t *testing.T) {
	e, skill := castElementalEnchant(t, StatusWeaken, "3121004")
	front := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	other := placeUnit(baseCard(t, "1021001"), 1, 1, 0, e)
	front.CurrentLife, other.CurrentLife = 8, 8
	slotted := readySkill(baseCard(t, "3121001"), 1)
	sorcery := readySkill(baseCard(t, "3521001"), 1)
	bound := readySkill(baseCard(t, "3121003"), 1)
	e.State.Players[1].Skills[0], e.State.Players[1].Skills[1] = slotted, sorcery
	front.BoundSkills = []*CardInstance{bound}
	if got := e.decisionSpellHitStatuses(skill, front)[StatusWeaken]; got != 0 {
		t.Fatalf("preview showed %d weaken on a unit", got)
	}
	hitWithEnchantedSpell(t, e, skill)
	pa := e.State.PendingAction
	if pa == nil || len(pa.Candidates) != 2 {
		t.Fatalf("expected slotted and bound spells, got %+v", pa)
	}
	want := map[string]string{slotted.InstanceID: "skill", bound.InstanceID: "bound_skill"}
	for _, c := range pa.Candidates {
		id, _ := c["instance_id"].(string)
		if c["zone"] != want[id] || c["side"] != "enemy" {
			t.Fatalf("unexpected weaken candidate: %+v", c)
		}
		delete(want, id)
	}
	if err := resolvePendingSelectionWithData(e, 0, []string{sorcery.InstanceID}, nil); err == nil {
		t.Fatal("should not be able to weaken a sorcery")
	}
	chooseEnchantWeakenTarget(t, e, bound)
	if front.CurrentLife >= 8 || other.CurrentLife >= 8 {
		t.Fatal("expected spell to hit both front row units")
	}
	for _, card := range []*CardInstance{front, other, slotted, sorcery, skill} {
		if card.Statuses[StatusWeaken] != 0 {
			t.Fatalf("unexpected weaken on %s", card.Card.Name)
		}
	}
}

func TestElementalEnchantWeakenWaitsForHit(t *testing.T) {
	e, skill := castElementalEnchant(t, StatusWeaken, "3121001")
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	target.CurrentLife = 8
	moon := readySkill(baseCard(t, "3521013"), 1)
	e.State.Players[1].Skills[0] = moon
	if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{
		"skill_ids": []any{moon.InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != 8 || e.State.PendingAction != nil || moon.Statuses[StatusWeaken] != 0 || len(e.State.Players[0].TempModifiers) != 1 {
		t.Fatal("a successful defense should preserve the enchantment")
	}
	next := readySkill(baseCard(t, "3121002"), 0)
	e.State.Players[0].Skills[2] = next
	hitWithEnchantedSpell(t, e, next)
	chooseEnchantWeakenTarget(t, e, moon)
}

func TestElementalEnchantWeakenNoEnemySpell(t *testing.T) {
	e, skill := castElementalEnchant(t, StatusWeaken, "3121001")
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	target.CurrentLife = 8
	e.State.Players[1].Skills[0] = readySkill(baseCard(t, "3521001"), 1)
	hitWithEnchantedSpell(t, e, skill)
	if target.CurrentLife >= 8 || e.State.PendingAction != nil || e.State.Phase != PhaseMain || len(e.State.Players[0].TempModifiers) != 0 {
		t.Fatalf("hit should consume the enchantment without blocking play, pending=%+v", e.State.PendingAction)
	}
}

func TestElementalEnchantWeakenWithoutSurvivingUnit(t *testing.T) {
	for _, scenario := range []string{"lethal", "terrain"} {
		t.Run(scenario, func(t *testing.T) {
			e, skill := castElementalEnchant(t, StatusWeaken, "3121001")
			enemy := e.State.Players[1]
			enemy.Skills[0] = readySkill(baseCard(t, "3121003"), 1)
			if scenario == "terrain" {
				placeSpellTerrain(e, 1, Position{}, true)
			} else {
				placeUnit(baseCard(t, "1021001"), 1, 0, 0, e).CurrentLife = 1
			}
			hitWithEnchantedSpell(t, e, skill)
			chooseEnchantWeakenTarget(t, e, enemy.Skills[0])
			if enemy.Terrain[0][0] != nil || enemy.Units[0][0] != nil {
				t.Fatal("the original target should have been destroyed")
			}
		})
	}
}

func TestElementalEnchantStunStillAppliesToEachUnit(t *testing.T) {
	e, skill := castElementalEnchant(t, StatusStun, "3121004")
	front := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	other := placeUnit(baseCard(t, "1021001"), 1, 1, 0, e)
	front.CurrentLife, other.CurrentLife = 8, 8
	e.State.Players[1].Skills[0] = readySkill(baseCard(t, "3121001"), 1)
	hitWithEnchantedSpell(t, e, skill)
	if e.State.PendingAction != nil || front.Statuses[StatusStun] != 1 || other.Statuses[StatusStun] != 1 {
		t.Fatalf("expected both units stunned, statuses=%v/%v pending=%+v", front.Statuses, other.Statuses, e.State.PendingAction)
	}
}
