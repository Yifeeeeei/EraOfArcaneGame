package game

import (
	"testing"

	"eraofarcane/model"
)

func TestWinterBowDoesNotSpendCountersWhenObservingOtherSpells(t *testing.T) {
	e := setupTeamMatchTest(t)
	ps := e.State.Players[3]
	bow := NewCardInstance(baseCard(t, "2211002"), 3, 1)
	ps.Equipment[0] = bow
	e.triggerEffects(TriggerOnEnter, bow, nil, nil)
	for i, caster := range []int{0, 1, 2, 3, 0, 1, 2, 3, 0, 1} {
		skill := readySkill(baseCard(t, "3221001"), caster)
		e.triggerSpellObservers(TriggerOnSpellCast, caster, skill, map[string]any{"cast_player": caster})
		if got := bow.Statuses[winterBowWaterMark]; got != i+1 {
			t.Fatalf("after spell %d from seat %d: expected %d water marks, got %d", i+1, caster, i+1, got)
		}
	}
}

func TestWinterComesPaysOnceWhenDefendingWithABoundSkill(t *testing.T) {
	e := setupTeamMatchTest(t)
	attacker, defender := e.State.Players[0], e.State.Players[3]
	setAllElements(attacker, 10)
	setAllElements(defender, 10)
	attack := readySkill(baseCard(t, "3621011"), 0)
	attacker.Skills[0] = attack
	placeUnit(baseCard(t, "1421010"), 3, 1, 0, e)
	for i := 0; i < 2; i++ {
		bow := NewCardInstance(baseCard(t, "2211002"), 3, 1)
		defender.Equipment[i] = bow
		e.triggerEffects(TriggerOnEnter, bow, nil, nil)
		bow.BoundSkills[0].IsHorizontal = false
		bow.Statuses[winterBowWaterMark] = 4
	}
	first, second := defender.Equipment[0], defender.Equipment[1]
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": attack.InstanceID, "target_type": "unit", "target_owner": 3,
		"target_col": 1, "target_row": 0, "area_col": 1, "area_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if first.Statuses[winterBowWaterMark] != 5 || second.Statuses[winterBowWaterMark] != 5 {
		t.Fatalf("defender's bows should both have charged to 5: %v %v", first.Statuses, second.Statuses)
	}
	if err := e.HandleAction(3, ActionMessage{Action: "defend", Data: map[string]any{
		"skill_ids": []any{second.BoundSkills[0].InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	if first.Statuses[winterBowWaterMark] != 6 || second.Statuses[winterBowWaterMark] != 1 {
		t.Fatalf("only the chosen host should spend 5 before both bows gain 1: %v %v", first.Statuses, second.Statuses)
	}
}

func TestTeamEveCountsBothBoardsButPaysForControllersWounds(t *testing.T) {
	e := setupTeamMatchTest(t)
	p, ally := e.State.Players[0], e.State.Players[1]
	p.Hero = placeUnit(baseCard(t, "4511102"), 0, 1, 1, e)
	p.Hero.CurrentLife--
	own := placeUnit(baseCard(t, "1521001"), 0, 0, 0, e)
	own.CurrentLife--
	friend := placeUnit(baseCard(t, "1521001"), 1, 0, 0, e)
	friend.CurrentLife--
	life, load := maxLife(friend), effectiveElementsGain(friend)[model.ElementLight]
	p.Elements[model.ElementLight] = 2
	ally.Elements[model.ElementLight] = 5
	placeUnit(baseCard(t, "1021001"), 2, 0, 0, e)
	placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	action := ActionMessage{Action: "use_ability", Data: map[string]any{"instance_id": p.Hero.InstanceID, "ability_type": "ultimate"}}
	if err := e.HandleAction(0, action); err == nil || p.Hero.UltimateUsed || e.State.PendingAction != nil {
		t.Fatal("equal team unit counts cannot activate Eve")
	}
	placeUnit(baseCard(t, "1021001"), 3, 2, 0, e)
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	pa := e.State.PendingAction
	if pa == nil || pa.Cost[model.ElementLight] != 2 || !candidateContains(pa.Candidates, friend.InstanceID) || !candidateContains(pa.Candidates, own.InstanceID) {
		t.Fatal("Eve must target either friendly companion and count only her controller's wounds")
	}
	resolvePendingSelection(t, e, 0, friend.InstanceID)
	if maxLife(friend) != life+2 || effectiveElementsGain(friend)[model.ElementLight] != load+2 || p.Elements[model.ElementLight] != 0 || ally.Elements[model.ElementLight] != 5 {
		t.Fatal("Eve should spend only her controller's resources and grant both bonuses to the ally")
	}
}

func TestTeamMulingValidatesBothSidesBeforeChargingTheController(t *testing.T) {
	e := setupTeamMatchTest(t)
	p, ally, enemy := e.State.Players[0], e.State.Players[1], e.State.Players[3]
	p.Hero = placeUnit(baseCard(t, "4311003"), 0, 1, 1, e)
	friend := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	target := placeUnit(baseCard(t, "1321010"), 3, 0, 0, e)
	action := ActionMessage{Action: "use_ability", Data: map[string]any{"instance_id": p.Hero.InstanceID, "ability_type": "ultimate"}}
	p.Elements[model.ElementAir] = 1
	ally.Elements[model.ElementAir] = 8
	if err := e.HandleAction(0, action); err == nil || p.Hero.UltimateUsed || e.State.PendingAction != nil {
		t.Fatal("an unaffordable pair must not spend the ultimate or use a teammate's elements")
	}
	own := placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
	first := placeUnit(baseCard(t, "1021001"), 2, 0, 0, e)
	p.Elements[model.ElementAir], p.Elements[model.ElementArcane] = 2, 2
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	resolve := func(a, b *CardInstance, payment map[string]int) error {
		data := map[string]any{"selected": []any{a.InstanceID, b.InstanceID}}
		if payment != nil {
			data["payment"] = payment
		}
		return e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: data})
	}
	pa := e.State.PendingAction
	if pa == nil || !candidateContains(pa.Candidates, friend.InstanceID) || !candidateContains(pa.Candidates, target.InstanceID) {
		t.Fatal("Muling must be able to select one companion per side in spell range")
	}
	if err := resolve(own, friend, nil); err == nil || e.State.PendingAction != pa {
		t.Fatal("choosing two friendly units should keep the decision open")
	}
	if err := resolve(friend, target, map[string]int{model.ElementAir: 1}); err == nil || e.State.PendingAction != pa ||
		ally.Units[0][0] != friend || enemy.Units[0][0] != target || p.Elements[model.ElementAir] != 2 {
		t.Fatal("an incomplete payment must leave both boards and the payment pool unchanged")
	}
	if err := resolve(friend, target, nil); err != nil {
		t.Fatal(err)
	}
	if pa := e.State.PendingAction; pa == nil || pa.Type != "muling_payment" || pa.Cost[model.ElementAir] != 2 {
		t.Fatal("a choice of elements requires a payment prompt")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
		"selected": []any{target.InstanceID}, "payment": map[string]int{model.ElementArcane: 2},
	}}); err != nil {
		t.Fatal(err)
	}
	if !containsCardInstance(ally.Hand, friend) || !containsCardInstance(enemy.Hand, target) ||
		ally.Units[0][0] != nil || enemy.Units[0][0] != nil || p.Units[0][0] != own || e.State.Players[2].Units[0][0] != first ||
		p.Elements[model.ElementAir] != 2 || p.Elements[model.ElementArcane] != 0 || ally.Elements[model.ElementAir] != 8 {
		t.Fatal("only Muling's controller pays, and each returned companion belongs to its controller")
	}
}

func TestTeamSpellEffectsCountEachEnemyIncludingBoundSpells(t *testing.T) {
	e := setupTeamMatchTest(t)
	first, second := e.State.Players[2], e.State.Players[3]
	a := readySkill(baseCard(t, "3121001"), 2)
	b := readySkill(baseCard(t, "3221001"), 3)
	sorcery := readySkill(baseCard(t, "3001002"), 3)
	bound := readySkill(baseCard(t, "3121002"), 3)
	ally := readySkill(baseCard(t, "3121001"), 1)
	e.State.Players[1].Skills[0] = ally
	first.Skills[0], second.Skills[0], second.Skills[1] = a, b, sorcery
	second.Hero.BoundSkills = []*CardInstance{bound}
	a.IsHorizontal, bound.IsHorizontal, ally.IsHorizontal, sorcery.IsHorizontal = true, true, true, true

	barrier := e.newCardInstance(baseCard(t, "2421107"), 0, 1)
	e.triggerEffects(TriggerOnUseItem, barrier, nil, nil)
	if e.State.Players[0].Shield != 2 || e.State.Players[1].Shield != 0 {
		t.Error("three enemy spells minus one allied spell grant only the user two shield")
	}
	spirit := placeUnit(baseCard(t, "1621013"), 0, 0, 0, e)
	e.triggerFieldEffectsWithData(TriggerOnSpellCast, 0, a, map[string]any{"cast_player": 2})
	resolvePendingSelection(t, e, 0, spirit.InstanceID)
	if a.Statuses[StatusWeaken] != 1 || bound.Statuses[StatusWeaken] != 1 || b.Statuses[StatusWeaken] != 0 {
		t.Error("Word Spirit should affect horizontal spells on both enemy boards")
	}
	book := e.newCardInstance(baseCard(t, "2601002"), 0, 1)
	e.triggerEffects(TriggerOnEnter, book, nil, nil)
	if a.Statuses[StatusWeaken] != 2 || b.Statuses[StatusWeaken] != 1 || bound.Statuses[StatusWeaken] != 2 ||
		ally.Statuses[StatusWeaken] != 0 || sorcery.Statuses[StatusWeaken] != 0 {
		t.Error("Spellbook must affect all enemy spells once, excluding allies and sorceries")
	}
	intimidation := readySkill(baseCard(t, "3621105"), 0)
	stats := e.intrinsicSpellStats(0, intimidation)
	if stats.DamageBonus != 2 || stats.PowerBonus != intimidation.Card.Power+2 {
		t.Fatalf("Intimidation should count weakened spells up to two on either board, got %+v", stats)
	}
}

func TestTeamEffectsDistinguishEnemyFrontRowFromSpellRange(t *testing.T) {
	for _, tc := range []struct {
		number  string
		trigger EffectTrigger
		status  string
		taunt   bool
	}{
		{"1221008", TriggerOnEnter, StatusFreeze, true},
		{"2511002", TriggerOnDefend, StatusStun, true},
		{"1421112", TriggerPerTurn, StatusPetrify, false},
		{"2521011", TriggerOnSpellCast, StatusStun, false},
	} {
		t.Run(tc.number, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			source := e.newCardInstance(baseCard(t, tc.number), 0, 1)
			ally := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
			a := placeUnit(baseCard(t, "1021001"), 2, 0, 0, e)
			b := placeUnit(baseCard(t, "1021001"), 3, 0, 1, e)
			behind := placeUnit(baseCard(t, "1021001"), 3, 0, 2, e)
			taunt := placeUnit(baseCard(t, "1321010"), 3, 2, 2, e)
			terrain := e.newCardInstance(baseCard(t, "2221101"), 2, 1)
			terrain.Position = &Position{}
			e.State.Players[2].Terrain[0][0] = terrain
			cast := readySkill(baseCard(t, "3121001"), 2)
			if tc.trigger == TriggerPerTurn {
				placeUnit(baseCard(t, tc.number), 0, 0, 0, e)
				e.triggerPrayerAbilities(0)
			} else {
				e.triggerEffects(tc.trigger, source, cast, map[string]any{
					"cast_player": 2, "defender": 0, "defense_success": true, "spell_source": cast,
				})
			}
			if a.Statuses[tc.status] != 1 || b.Statuses[tc.status] != 1 || e.State.Players[3].Hero.Statuses[tc.status] != 1 {
				t.Error("each board must use its own first occupied row, including the hero")
			}
			if ally.Statuses[tc.status] != 0 || behind.Statuses[tc.status] != 0 || terrain.Statuses[tc.status] != 0 ||
				(taunt.Statuses[tc.status] > 0) != tc.taunt {
				t.Fatalf("wrong range, ally=%v behind=%v terrain=%v taunt=%v", ally.Statuses, behind.Statuses, terrain.Statuses, taunt.Statuses)
			}
		})
	}
}

func TestFrontRowTargetedItemsRespectStealthOnEitherBoard(t *testing.T) {
	for _, number := range []string{"2201103", "2021116"} {
		t.Run(number, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			a := placeUnit(baseCard(t, "1021002"), 2, 0, 0, e)
			b := placeUnit(baseCard(t, "1021003"), 3, 0, 1, e)
			hidden := placeUnit(baseCard(t, "1021001"), 2, 2, 0, e)
			hidden.Statuses[StatusStealth] = 1
			e.triggerEffects(TriggerOnUseItem, e.newCardInstance(baseCard(t, number), 0, 1), nil, nil)
			pa := e.State.PendingAction
			if pa == nil || !candidateContains(pa.Candidates, b.InstanceID) || candidateContains(pa.Candidates, hidden.InstanceID) {
				t.Fatal("both front rows should be selectable except for hidden units")
			}
			if number == "2201103" {
				if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
					"selected": []any{a.InstanceID, b.InstanceID}, "allocations": map[string]any{a.InstanceID: 1, b.InstanceID: 2},
				}}); err != nil {
					t.Fatal(err)
				}
				if a.CurrentLife != 1 {
					t.Fatal("the first enemy should take the assigned one damage")
				}
			} else {
				resolvePendingSelection(t, e, 0, b.InstanceID)
			}
			if b.CurrentLife != 1 || hidden.CurrentLife != 1 {
				t.Fatal("two damage should land on the chosen enemy")
			}
		})
	}
}

func TestSkySenseUsesTheDeclaredTargetBoard(t *testing.T) {
	e := setupTeamMatchTest(t)
	sense := readySkill(baseCard(t, "3321012"), 0)
	sense.Statuses[StatusAbilityDuration] = 1
	e.State.Players[0].Skills[0] = sense
	main := readySkill(baseCard(t, "3121001"), 0)
	placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	a, b := 2, 3
	left := SpellTarget{Type: "unit", Position: Position{Col: 1, Row: 1}, OwnerID: &a}
	right := SpellTarget{Type: "unit", Position: left.Position, OwnerID: &b}
	if got := e.effectiveSpellPower(0, main, nil, left); got != main.Card.Power {
		t.Fatalf("the first enemy hero is in front, got %d", got)
	}
	if got := e.effectiveSpellPower(0, main, nil, right); got != main.Card.Power+2 {
		t.Fatalf("the second enemy hero is behind its own front, got %d", got)
	}
}

func TestDragonSnowfieldChoiceBelongsToCasterAndSummonToOwner(t *testing.T) {
	e := setupTeamMatchTest(t)
	snow := readySkill(baseCard(t, "3211102"), 0)
	snow.Statuses[StatusAbilityDuration] = 1
	snow.Statuses[dragonSnowfieldTriggerStatus] = 4
	e.State.Players[0].Skills[0] = snow
	cast := readySkill(baseCard(t, "3121001"), 2)
	onSecondBoard := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	ally := placeUnit(baseCard(t, "1021001"), 3, 0, 2, e)
	hidden := placeUnit(baseCard(t, "1021001"), 1, 2, 0, e)
	hidden.Statuses[StatusStealth] = 1
	e.triggerFieldEffectsWithData(TriggerOnSpellHit, 0, cast, map[string]any{"attacker": 2, "spell_source": cast})
	pa := e.State.PendingAction
	if pa == nil || pa.PlayerID != 2 || !candidateContains(pa.Candidates, onSecondBoard.InstanceID) ||
		!candidateContains(pa.Candidates, ally.InstanceID) || candidateContains(pa.Candidates, hidden.InstanceID) {
		t.Fatal("the caster should choose among all units in that caster's spell range")
	}
	resolvePendingSelection(t, e, 2, onSecondBoard.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.PlayerID != 0 || onSecondBoard.Statuses[StatusFreeze] != 1 {
		t.Fatal("only the Snowfield owner may summon the fifth-trigger dragon")
	}
	resolvePendingSelection(t, e, 0, positionSelectionID(Position{}))
	if unit := e.State.Players[0].Units[0][0]; unit == nil || unit.Card.Number != "1201101" {
		t.Fatal("the dragon should enter its controller's own grid")
	}
}
