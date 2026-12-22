package game

import (
	"reflect"
	"slices"
	"testing"

	"eraofarcane/model"
)

func devourFixture(t *testing.T, number string) (*Engine, *PlayerState, *CardInstance) {
	t.Helper()
	e := setupReportedBugEngine(t)
	ps := e.State.Players[0]
	card := e.newCardInstance(baseCard(t, number), 0, 1)
	ps.Hand = []*CardInstance{card}
	ps.GainElements(card.Card.ElementsCost)
	return e, ps, card
}

func checkDevourChoices(t *testing.T, e *Engine, card *CardInstance, allowed ...*CardInstance) {
	t.Helper()
	observation, err := e.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	got := observation.Cards[card.InstanceID].DevourCandidates
	if len(got) != len(allowed) {
		t.Fatalf("%s: got %d candidates, expected %d", card.Card.Number, len(got), len(allowed))
	}
	for _, candidate := range allowed {
		if !slices.Contains(got, candidate.InstanceID) {
			t.Fatalf("missing candidate %s", candidate.Card.Number)
		}
	}
}

func devourAction(card *CardInstance, ids ...any) ActionMessage {
	return ActionMessage{Action: "summon", Data: map[string]any{
		"instance_id": card.InstanceID, "col": 0, "row": 0, "devour_ids": ids,
	}}
}

func rejectDevour(t *testing.T, e *Engine, action ActionMessage) {
	t.Helper()
	before := e.GetStateForPlayer(0)
	if err := e.HandleAction(0, action); err == nil {
		t.Fatal("accepted invalid devour selection")
	}
	after := e.GetStateForPlayer(0)
	before["revision"] = after["revision"]
	if !reflect.DeepEqual(before, after) {
		t.Fatal("rejected selection changed the battlefield, payment or card zones")
	}
}

func TestDevourDemonChildNeedsExactlyOneShadowCompanion(t *testing.T) {
	e, ps, child := devourFixture(t, "1621108")
	first := placeUnit(baseCard(t, "1621002"), 0, 0, 0, e)
	second := placeUnit(baseCard(t, "1611002"), 0, 2, 0, e)
	other := placeUnit(baseCard(t, "1021001"), 0, 1, 0, e)
	enemy := placeUnit(baseCard(t, "1621001"), 1, 0, 0, e)
	ps.Equipment[0] = e.newCardInstance(baseCard(t, "2621007"), 0, 1)
	checkDevourChoices(t, e, child, first, second)
	for _, invalid := range []any{second.InstanceID, other.InstanceID, enemy.InstanceID, ps.Equipment[0].InstanceID, nil} {
		rejectDevour(t, e, devourAction(child, first.InstanceID, invalid))
	}
	rejectDevour(t, e, devourAction(child, ps.Equipment[0].InstanceID))
	if err := e.HandleAction(0, devourAction(child, first.InstanceID)); err != nil {
		t.Fatal(err)
	}
	if ps.Units[0][0] != child || ps.Units[2][0] != second || len(ps.Graveyard) != 1 ||
		!containsCardInstance(ps.Graveyard, first) || ps.Elements[model.ElementShadow] != 0 {
		t.Fatal("expected one shadow companion in the graveyard and one shadow paid")
	}
}

func TestDevourLoadRequiresPositiveContributionFromEachFieldCard(t *testing.T) {
	e, ps, chimera := devourFixture(t, "1321010")
	unit := placeUnit(baseCard(t, "1021002"), 0, 0, 0, e) // 1 air
	other := placeUnit(baseCard(t, "1021001"), 0, 1, 0, e)
	ps.Hero = placeUnit(baseCard(t, "4311003"), 0, 1, 1, e)
	item := e.newCardInstance(baseCard(t, "2321004"), 0, 1) // 1 air
	item.IsHorizontal = true
	ps.Equipment[0] = item
	skill := readySkill(baseCard(t, "3321002"), 0)
	setElementsGain(skill, map[string]int{model.ElementAir: 2})
	ps.Skills[0] = skill
	bound := readySkill(baseCard(t, "3321003"), 0)
	setElementsGain(bound, map[string]int{model.ElementAir: 3})
	ps.Hero.BoundSkills = []*CardInstance{bound}
	checkDevourChoices(t, e, chimera, unit, item, skill)
	rejectDevour(t, e, devourAction(chimera, unit.InstanceID, item.InstanceID))
	for _, invalid := range []any{other.InstanceID, ps.Hero.InstanceID, bound.InstanceID, unit.InstanceID, nil, ""} {
		rejectDevour(t, e, devourAction(chimera, unit.InstanceID, skill.InstanceID, invalid))
	}
	// All three sources contribute. A total of four air may pay a cost of three.
	if err := e.HandleAction(0, devourAction(chimera, unit.InstanceID, item.InstanceID, skill.InstanceID)); err != nil {
		t.Fatal(err)
	}
	if ps.Units[0][0] != chimera || ps.Equipment[0] != nil || ps.Skills[0] != nil ||
		ps.Elements[model.ElementAir] != 0 || len(ps.Graveyard) != 3 {
		t.Fatal("expected the selected cards to leave before placement and the printed cost to be paid once")
	}
	for _, paid := range []*CardInstance{unit, item, skill} {
		if !containsCardInstance(ps.Graveyard, paid) {
			t.Fatalf("%s did not reach the graveyard", paid.Card.Number)
		}
	}
}

func TestDevourFearDemonUsesCurrentLife(t *testing.T) {
	e, ps, demon := devourFixture(t, "1621003")
	wounded := placeUnit(baseCard(t, "1021004"), 0, 0, 0, e)
	wounded.CurrentLife = 1 // Printed life is 3.
	other := placeUnit(baseCard(t, "1021002"), 0, 1, 0, e)
	item := e.newCardInstance(baseCard(t, "2321013"), 0, 1)
	ps.Equipment[0] = item // Three air contribute no life.
	checkDevourChoices(t, e, demon, wounded, other)
	rejectDevour(t, e, devourAction(demon, wounded.InstanceID))
	rejectDevour(t, e, devourAction(demon, wounded.InstanceID, other.InstanceID, item.InstanceID))
	if err := e.HandleAction(0, devourAction(demon, wounded.InstanceID, other.InstanceID)); err != nil {
		t.Fatal(err)
	}
	if ps.Units[0][0] != demon || ps.Equipment[0] != item || len(ps.Graveyard) != 2 {
		t.Fatal("expected only the two companions contributing 1+2 current life to leave")
	}
}

func TestDevourCatalogMatchesPlayableRequirements(t *testing.T) {
	for _, number := range []string{"1111001", "1321010", "1621003", "1621010", "1621108"} {
		_, _, card := devourFixture(t, number)
		catalog, instance := CardRuleInfo(card.Card), cardToInfo(card)
		for _, key := range []string{"devour_requirement", "devour_card_requirement"} {
			if !reflect.DeepEqual(catalog[key], instance[key]) {
				t.Fatalf("%s %s differs between printed and in-game metadata", number, key)
			}
		}
	}
}
