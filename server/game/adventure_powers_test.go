package game

import (
	"testing"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

func rejectPower(t *testing.T, e *Engine, seat int) {
	t.Helper()
	if e.canAdventurePower(seat) || e.HandleAction(seat, ActionMessage{Action: "adventure_power"}) == nil {
		t.Fatalf("unexpected power for seat %d at %s", seat, e.State.Phase)
	}
}

func TestAdventurePowerBoundaries(t *testing.T) {
	e := setupCoreRulesEngine(t)
	rejectPower(t, e, 0)
	rejectPower(t, adventureStart(t, 0, AdventureConfig{Node: "shoal"}), 0)
	rejectPower(t, adventureSetup(t, 0, AdventureConfig{Node: "m_rose"}), 0)
	rejectPower(t, adventureStart(t, 0, AdventureConfig{Node: "c_gate"}), 0)
	deck := e.State.Players[0].DeckDef
	duel := NewEngineWithSeed("cross-volume", nil, 123)
	if duel.SetupAdventureGame([2]MatchSeat{{Deck: deck}, {Deck: deck}}, 0, AdventureConfig{Node: "m_pool", Relics: []string{"c_key"}}) == nil {
		t.Fatal("equipped another volume's relic")
	}
}

func TestAdventureDrum(t *testing.T) {
	for _, aid := range []bool{false, true} {
		e := adventureStart(t, 0, AdventureConfig{Node: "c_throne", Aid: aid, Relics: []string{"c_flag", "c_stamp"}})
		p := e.State.Players[0]
		if e.adventure.command != 3 || adventureView(t, e, 0)["can_power"] != true {
			t.Fatal("opening flag and initial command")
		}
		rejectPower(t, e, 1)
		n, fire, shield := len(p.Hand), p.Elements[model.ElementFire], p.Shield
		adventureAction(t, e, 0, "adventure_power", nil)
		rejectPower(t, e, 0)
		spare := 0
		if aid {
			spare = 1
		}
		if e.adventure.command != spare || e.AdventureAidIndex() != spare || len(p.Hand) != n+2 || p.Elements[model.ElementFire] != fire+4 || p.Shield != shield+2 {
			t.Fatalf("drum results %+v", adventureView(t, e, 0))
		}
		adventureAction(t, e, 0, "end_turn", nil)
		rejectPower(t, e, 0)
		adventureAction(t, e, 1, "end_turn", nil)
		if e.adventure.command != spare+1 || e.canAdventurePower(0) != aid {
			t.Fatal("command not retained or flag repeated")
		}
	}
}

func TestAdventureBorrowMoon(t *testing.T) {
	e := adventureStart(t, 0, AdventureConfig{Node: "m_mirror", Aid: true, Relics: []string{"m_ink", "m_dew"}})
	p := e.State.Players[0]
	p.Hero.CurrentLife, p.Shield = 2, 3
	for i := 0; i < 2; i++ {
		n, dark := len(p.Hand), p.Elements[model.ElementShadow]
		adventureAction(t, e, 0, "adventure_power", nil)
		rejectPower(t, e, 0)
		if p.Hero.CurrentLife != 2-i || p.Shield != 3-i || len(p.Hand) != n+2 || p.Elements[model.ElementShadow] != dark+3 || e.AdventureAidIndex() != 1 {
			t.Fatalf("borrow %d: %+v", i, adventureView(t, e, 0))
		}
		adventureAction(t, e, 0, "end_turn", nil)
		adventureAction(t, e, 1, "end_turn", nil)
	}
	rejectPower(t, e, 0)
	if p.Hero.CurrentLife != 1 || e.adventure.casts != 2 {
		t.Fatal("rejected payment changed life or count")
	}
}

func TestAdventureCompanionAndLearningRelics(t *testing.T) {
	e := adventureStart(t, 0, AdventureConfig{Node: "c_gate", Relics: []string{"c_key", "c_grain"}})
	p := e.State.Players[0]
	p.Elements[model.ElementAir] = 8
	n := len(p.Hand)
	// Use an explicit cost so the second summon cannot spend the fire earned on the first.
	p.Hand[0].Card.ElementsCost = map[string]int{model.ElementAir: 1}
	for i := 0; i < 2; i++ {
		adventureAction(t, e, 0, "summon", map[string]any{"instance_id": p.Hand[0].InstanceID, "col": float64(i), "row": float64(0)})
	}
	if e.adventure.command != 2 || p.Elements[model.ElementFire] != 1 || len(p.Hand) != n-1 {
		t.Fatalf("first summon was not counted exactly once: %d command, %v elements, %d -> %d cards", e.adventure.command, p.Elements, n, len(p.Hand))
	}
	e = adventureStart(t, 0, AdventureConfig{Node: "m_pool", Relics: []string{"m_lace", "m_quill"}})
	p = e.State.Players[0]
	p.Elements[model.ElementAir] = 8
	n = len(p.Hand)
	spell := p.SkillPool[0]
	spell.Card.ElementsCost = map[string]int{model.ElementAir: 1}
	adventureAction(t, e, 0, "learn_skill", map[string]any{"instance_id": spell.InstanceID})
	if spell.IsHorizontal || len(p.Hand) != n+2 {
		t.Fatal("learning must trigger both relics")
	}
}

func TestAdventureHazardTimingAndTarget(t *testing.T) {
	for _, first := range []int{0, 1} {
		e := adventureStart(t, first, AdventureConfig{Node: "c_canal"})
		p := e.State.Players[0]
		back, front := e.newCardInstance(getCardDB()["unit_basic"], 0, 1), e.newCardInstance(getCardDB()["unit_basic"], 0, 1)
		p.Units[0][2], p.Units[2][0] = back, front
		if e.adventure.nextHazard() != 2 {
			t.Fatal("incorrect preview")
		}
		for e.adventure.enemyTurn < 2 {
			adventureAction(t, e, e.State.CurrentTurn, "end_turn", nil)
		}
		if front.Statuses[StatusFreeze] != 1 || back.Statuses[StatusFreeze] != 0 || e.adventure.nextHazard() != 4 {
			t.Fatal("freeze must hit front regardless of who started")
		}
	}
	e := adventureStart(t, 0, AdventureConfig{Node: "m_cup"})
	p := e.State.Players[0]
	p.Hero.CurrentLife = 1
	p.Shield = 5
	for e.adventure.enemyTurn < 3 && e.State.Phase != PhaseGameOver {
		adventureAction(t, e, e.State.CurrentTurn, "end_turn", nil)
	}
	if e.State.Phase != PhaseGameOver || e.State.Winner != 1 || p.Shield != 2 {
		t.Fatal("last life lost to eclipse did not immediately end the duel")
	}
}

func TestJourneyEncounterData(t *testing.T) {
	for id, v := range content.Volumes {
		if len(v.Nodes) != 8 || len(v.Relics) != 8 || len(v.Packs) != 9 || len(v.Journey.Path) != 6 {
			t.Fatalf("incomplete volume %s", id)
		}
		for key, n := range v.Nodes {
			if content.ByNode(key) != v || content.Book.Foes[key].Strategy == "" || n.Description == "" {
				t.Fatalf("incomplete encounter %s", key)
			}
			if id != "river" && (n.Every < 1 || n.From < 1 || n.HazardText == "" || n.Hazard == "") {
				t.Fatalf("incomplete hazard %s", key)
			}
		}
	}
}

func TestAdventureWaxIncludesBoundSkills(t *testing.T) {
	e := adventureStart(t, 1, AdventureConfig{Node: "m_grave", Relics: []string{"m_wax"}})
	p := e.State.Players[0]
	p.Skills[0] = e.newCardInstance(getCardDB()["spell_attack"], 0, 0)
	bound := e.newCardInstance(getCardDB()["spell_attack"], 0, 0)
	p.Hero.BoundSkills = []*CardInstance{bound}
	p.Skills[0].Statuses[StatusWeaken] = 1
	bound.Statuses[StatusWeaken] = 2
	adventureAction(t, e, 1, "end_turn", nil)
	if p.Skills[0].Statuses[StatusWeaken] != 0 || bound.Statuses[StatusWeaken] != 1 {
		t.Fatal("wax should clear one mark from each skill")
	}
}

func TestAdventurePlateAfterDecay(t *testing.T) {
	e := adventureStart(t, 0, AdventureConfig{Node: "c_throne", Relics: []string{"c_plate"}})
	p := e.State.Players[0]
	adventureAction(t, e, 0, "end_turn", nil)
	if p.Shield != 1 {
		t.Fatal("plate was consumed before it could protect")
	}
	adventureAction(t, e, 1, "end_turn", nil)
	p.Shield = 3
	adventureAction(t, e, 0, "end_turn", nil)
	if p.Shield != 2 {
		t.Fatal("plate stacked with remaining shield")
	}
}
