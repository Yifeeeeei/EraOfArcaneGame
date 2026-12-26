package game

import (
	"reflect"
	"testing"

	"eraofarcane/model"
)

func publicSearchResultForTest(ci *CardInstance) map[string]any {
	c := ci.Card
	return map[string]any{
		"number": c.Number, "name": c.Name, "category": c.Category, "type": c.Type,
		"tag": c.Tag, "output_path": c.OutputPath, "description": c.Description,
		"elements_cost": c.ElementsCost, "elements_expense": c.ElementsExpense, "elements_gain": c.ElementsGain,
		"life": c.Life, "attack": c.Attack, "power": c.Power,
	}
}

func TestSearchRevealKeepsUnseenSourcesHidden(t *testing.T) {
	for _, zone := range []string{"hand", "counter", "deck", "skill_pool"} {
		t.Run(zone, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			source := e.newCardInstance(baseCard(t, "2221010"), 0, 1)
			chosen := e.newCardInstance(baseCard(t, "1221003"), 0, 1)
			p.Deck = []*CardInstance{chosen}
			moved := *source
			switch zone {
			case "hand":
				p.Hand = []*CardInstance{&moved}
			case "counter":
				moved.IsSetCounter = true
				p.Equipment[0] = &moved
			case "deck":
				p.Deck = append(p.Deck, &moved)
			case "skill_pool":
				p.SkillPool = []*CardInstance{&moved}
			}
			e.searchDeckToHand(0, chosen.InstanceID, source)
			var shown int
			for _, event := range e.log {
				if event.Type == "search_reveal" {
					shown++
					want := map[string]any{"player": 0, "card": publicSearchResultForTest(chosen)}
					if !reflect.DeepEqual(event.Data, want) {
						t.Fatalf("unexpected data for hidden source: %+v", event.Data)
					}
				}
			}
			if shown != 1 {
				t.Fatalf("expected one result, got %d", shown)
			}
		})
	}
}

// Check the full public payload, not just the names. Candidates, instance
// IDs, other hand cards, ordering and per-instance state must stay private.
func checkSearchFaces(t *testing.T, e *Engine, seat int, source *CardInstance, want ...*CardInstance) {
	t.Helper()
	face := func(c *CardInstance) map[string]any {
		return map[string]any{
			"number": c.Card.Number, "name": c.Card.Name, "category": c.Card.Category,
			"type": c.Card.Type, "tag": c.Card.Tag, "output_path": c.Card.OutputPath,
		}
	}
	seen := 0
	for _, event := range e.log {
		switch event.Type {
		case "search_card":
			if event.Player != seat {
				t.Fatal("the full hand instance belongs to the searcher's private feed")
			}
		case "search_reveal":
			if seen >= len(want) {
				t.Fatalf("unexpected public search: %+v", event)
			}
			data := map[string]any{"player": seat, "source": face(source), "card": publicSearchResultForTest(want[seen])}
			if event.Player != -1 || !reflect.DeepEqual(event.Data, data) {
				t.Fatalf("got %+v, want public search %v", event, data)
			}
			seen++
		}
	}
	if seen != len(want) {
		t.Fatalf("got %d public searches, want %d", seen, len(want))
	}
}

func TestSearchRevealChosenCardOnly(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	ship := placeUnit(baseCard(t, "1221015"), 0, 0, 0, e)
	chosen := e.newCardInstance(baseCard(t, "1221003"), 0, 1)
	other := e.newCardInstance(baseCard(t, "1221012"), 0, 1)
	p.Deck = []*CardInstance{other, chosen}
	p.Hand = []*CardInstance{e.newCardInstance(baseCard(t, "1021003"), 0, 1)}
	e.executePrayerAbility(0, ship)
	checkSearchFaces(t, e, 0, ship)
	resolvePendingSelection(t, e, 0, chosen.InstanceID)
	checkSearchFaces(t, e, 0, ship, chosen)
	if p.RevealedHand[chosen.InstanceID] || p.DrawCountThisTurn != 1 {
		t.Fatal("revealing the search should not track the card in hand or draw twice")
	}
	resolvePendingSelection(t, e, 0, chosen.InstanceID)
	checkSearchFaces(t, e, 0, ship, chosen)
}

func TestSearchRevealDivinationDoesNotShowDeckOrder(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	source := readySkill(baseCard(t, "3221007"), 0)
	chosen := e.newCardInstance(baseCard(t, "1221003"), 0, 1)
	first := e.newCardInstance(baseCard(t, "1021002"), 0, 1)
	last := e.newCardInstance(baseCard(t, "1021003"), 0, 1)
	sword := e.newCardInstance(baseCard(t, "2211101"), 0, 1)
	p.Deck = []*CardInstance{last, chosen, first, sword}
	if err := (Card3221007WaterDivination{}).OnSpellCast(e.skillContext(0, source)); err != nil {
		t.Fatal(err)
	}
	checkSearchFaces(t, e, 0, source)
	if err := resolvePendingSelectionWithData(e, 0, []string{chosen.InstanceID}, map[string]any{
		"top_order": []any{first.InstanceID, sword.InstanceID}, "bottom_order": []any{last.InstanceID},
	}); err != nil {
		t.Fatal(err)
	}
	checkSearchFaces(t, e, 0, source, chosen)
	promptWaterDivination(e, 0, source)
	resolvePendingSelection(t, e, 0)
	if e.searchDeckToHand(0, sword.InstanceID, source) || e.searchDeckToHand(0, chosen.InstanceID, source) {
		t.Fatal("ineligible or missing cards must not be searchable")
	}
	checkSearchFaces(t, e, 0, source, chosen)
}

func TestSearchRevealAutomaticPerSuccessfulCard(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[1]
	source := e.newCardInstance(baseCard(t, "1211001"), 1, 1)
	a := e.newCardInstance(baseCard(t, "1221003"), 1, 1)
	b := e.newCardInstance(baseCard(t, "1221003"), 1, 1)
	p.Deck = []*CardInstance{a, b}
	search := SearchDeckAndDraw(func(*model.Card) bool { return true })
	for range 3 {
		if err := search(e.skillContext(1, source)); err != nil {
			t.Fatal(err)
		}
	}
	p.Deck = []*CardInstance{e.newCardInstance(baseCard(t, "1021002"), 1, 1), e.newCardInstance(baseCard(t, "1021003"), 1, 1)}
	e.drawCards(1, 1)
	e.flipDeckMatchesToHand(1, 1, 0, nil)
	checkSearchFaces(t, e, 1, source, a, b)
}
