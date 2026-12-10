package game

import (
	"eraofarcane/model"
	"testing"
)

func TestDecemberFireWallAttackAndDefense(t *testing.T) {
	for _, defending := range []bool{false, true} {
		name := "attack"
		if defending {
			name = "defense"
		}
		t.Run(name, func(t *testing.T) {
			e := setupEffectTest(t)
			owner := 0
			if defending {
				owner = 1
			}
			ps := e.State.Players[owner]
			wall := readySkill(baseCard(t, "3121111"), owner)
			barrier := readySkill(baseCard(t, "3121012"), owner)
			wrongElement := readySkill(baseCard(t, "3221004"), owner)
			ps.Skills[0], ps.Skills[1], ps.Skills[2] = wall, barrier, wrongElement
			setAllElements(ps, 20)
			enemy := 1 - owner
			a := placeUnit(baseCard(t, "1021001"), enemy, 0, 0, e)
			b := placeUnit(baseCard(t, "1021001"), enemy, 1, 0, e)
			back := placeUnit(baseCard(t, "1021001"), enemy, 1, 1, e)
			a.CurrentLife, b.CurrentLife, back.CurrentLife = 5, 5, 5
			action := "cast_spell"
			data := map[string]any{"instance_id": wall.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0}
			if defending {
				action = "defend"
				data = map[string]any{"skill_ids": []any{wall.InstanceID}}
				target := placeUnit(baseCard(t, "1021001"), owner, 0, 0, e)
				spell := readySkill(baseCard(t, "3121001"), enemy)
				e.State.PendingSpell = &SpellCast{Skill: spell, AttackerID: enemy, Target: SpellTarget{Type: "unit", Position: *target.Position}, TotalPower: 3}
				e.State.Phase = PhaseDefenseWindow
			}
			data["boost_ids"] = []any{wrongElement.InstanceID}
			if err := e.HandleAction(owner, ActionMessage{Action: action, Data: data}); err == nil || wall.IsHorizontal {
				t.Fatal("wrong-element defense-only boost must be rejected before payment")
			}
			data["boost_ids"] = []any{barrier.InstanceID}
			if err := e.HandleAction(owner, ActionMessage{Action: action, Data: data}); err != nil {
				t.Fatal(err)
			}
			if !defending {
				if err := e.HandleAction(enemy, ActionMessage{Action: "no_defend"}); err != nil {
					t.Fatal(err)
				}
			}
			if a.CurrentLife != 4 || b.CurrentLife != 4 || back.CurrentLife != 5 {
				t.Fatalf("fire wall should damage the enemy front once, life=%d/%d/%d", a.CurrentLife, b.CurrentLife, back.CurrentLife)
			}
		})
	}
}

func TestDecemberDarkTornadoAllocatesLoadBeforeSacrificing(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	spell := readySkill(baseCard(t, "3621111"), 0)
	ps.Skills[0] = spell
	ps.Elements[model.ElementShadow] = 10
	fuel := placeUnit(baseCard(t, "1621101"), 0, 0, 0, e)
	setElementsGain(fuel, map[string]int{model.ElementShadow: 3})
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	other := placeUnit(baseCard(t, "1021001"), 1, 1, 1, e)
	target.CurrentLife, other.CurrentLife = 5, 5
	err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": spell.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0, "area_col": 0, "area_row": 0,
	}})
	if err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, fuel.InstanceID)
	if ps.Elements[model.ElementShadow] != 10 || spell.IsHorizontal || !e.unitStillOnField(fuel) {
		t.Fatal("the cast must wait for the complete allocation before paying and sacrificing")
	}
	if err := resolvePendingSelectionWithData(e, 0, []string{"attack", "power"}, map[string]any{
		"allocations": map[string]any{"attack": 1, "power": 2},
	}); err != nil {
		t.Fatal(err)
	}
	if e.unitStillOnField(fuel) || e.State.PendingSpell == nil || e.State.PendingSpell.TotalPower != spell.Card.Power+4 {
		t.Fatal("paying should sacrifice the companion and add twice the allocated power")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != 4 || other.CurrentLife != 4 || spell.spellSacrificePower != 0 || spell.spellSacrificeAttack != 0 {
		t.Fatal("attack allocation must hit the whole square and bonuses must clear after the cast")
	}
}

func TestDecemberFrostBreathAddsFreezeOnlyToWaterSpells(t *testing.T) {
	e := setupEffectTest(t)
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	frost := readySkill(baseCard(t, "3221111"), 0)
	water := readySkill(baseCard(t, "3221003"), 0)
	fire := readySkill(baseCard(t, "3121001"), 0)
	e.applyExplicitSpellHitStatuses(fire, target, frost)
	if target.Statuses[StatusFreeze] != 0 {
		t.Fatal("frost breath must not freeze when it boosts a non-water spell")
	}
	e.applyExplicitSpellHitStatuses(water, target, frost)
	if target.Statuses[StatusFreeze] != 1 {
		t.Fatal("frost breath must add freeze to a water spell when boosting")
	}
}

func TestDecemberJiuxiaoEdictCountsOnlyRevealedMarks(t *testing.T) {
	e := setupEffectTest(t)
	self, opponent := e.State.Players[0], e.State.Players[1]
	self.Elements = map[string]int{model.ElementLight: 10, model.ElementAir: 10}
	self.Hand = nil
	self.Deck = []*CardInstance{NewCardInstance(baseCard(t, "1021001"), 0, 1)}
	for _, number := range []string{jiuxiaoMarkNumber, "1021001", "1021001", "1021002", "1021002", jiuxiaoMarkNumber} {
		opponent.Deck = append(opponent.Deck, NewCardInstance(baseCard(t, number), 1, 1))
	}
	opponent.Deck = opponent.Deck[len(opponent.Deck)-6:]
	edict := readySkill(baseCard(t, "3521111"), 0)
	self.Skills[0] = edict
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": edict.InstanceID, "target_type": "none"}}); err != nil {
		t.Fatal(err)
	}
	if p := e.State.PendingAction; p == nil || p.Type != "jiuxiao_edict_reveal" || len(p.Candidates) != 5 {
		t.Fatalf("edict must reveal five cards, pending=%+v", p)
	}
	resolvePendingSelection(t, e, 0)
	if self.Elements[model.ElementArcane] != 1 || len(self.Hand) != 1 || len(opponent.Deck) != 6 || edict.Statuses[StatusCooldown] != 1 {
		t.Fatal("edict must draw and gain one arcane per revealed mark and put itself on cooldown")
	}
}

func TestDecemberFenloCanPlaceDeepSwordOnDeckTop(t *testing.T) {
	e := setupEffectTest(t)
	owner := e.State.Players[0]
	fenlo := placeUnit(baseCard(t, "1011101"), 0, 0, 0, e)
	sword := NewCardInstance(baseCard(t, "2211101"), 0, 1)
	companion := NewCardInstance(baseCard(t, "1021001"), 0, 1)
	owner.Deck = []*CardInstance{companion, sword}
	e.destroyUnit(fenlo, 0)
	choice := e.State.PendingAction
	if choice == nil || len(choice.Candidates) != 1 || !candidateContains(choice.Candidates, sword.InstanceID) {
		t.Fatal("Fenlo must be able to choose the sword when rearranging its deck")
	}
	resolvePendingSelection(t, e, 0, sword.InstanceID)
	if owner.Deck[0] != sword {
		t.Fatal("the sword should move to the top for the next normal draw")
	}
}

func TestDecemberWindHoleFiresWhenShieldAbsorbsTheWholeSpell(t *testing.T) {
	e := setupEffectTest(t)
	self, opponent := e.State.Players[0], e.State.Players[1]
	spell := readySkill(baseCard(t, "3121001"), 0)
	self.Skills[0] = spell
	setAllElements(self, 10)
	target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	placeUnit(baseCard(t, "1021002"), 0, 0, 0, e)
	counter := NewCardInstance(baseCard(t, "2321111"), 1, 1)
	counter.IsSetCounter = true
	opponent.Equipment[0] = counter
	opponent.Elements[model.ElementAir] = 10
	opponent.Shield = 2
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": spell.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction == nil || e.State.PendingAction.Type != "counter_trigger" || target.CurrentLife != target.Card.Life {
		t.Fatal("an absorbed hit must offer Wind Hole while preserving the original spell")
	}
	resolvePendingSelection(t, e, 1)
	if e.State.PendingSpell != nil || e.State.Phase != PhaseMain {
		t.Fatal("declining the counter should finish the spell")
	}
}
