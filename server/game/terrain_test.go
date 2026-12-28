package game

import (
	"maps"
	"slices"
	"testing"

	"eraofarcane/cards"
	"eraofarcane/model"
)

// Embed the compiled marker interface to exercise the real dispatch path
// without adding a card to the playable pool.
type testTerrainDefinition struct {
	cards.TerrainCard
	data model.Card
}

func (d testTerrainDefinition) ID() string       { return d.data.Number }
func (d testTerrainDefinition) Name() string     { return d.data.Name }
func (d testTerrainDefinition) Element() string  { return d.data.Category }
func (d testTerrainDefinition) Kind() string     { return d.data.Type }
func (d testTerrainDefinition) Card() model.Card { return d.data }

func setupTerrainTest(t *testing.T) (*Engine, *PlayerState, *CardInstance) {
	t.Helper()
	e := setupEffectTest(t)
	def := testTerrainDefinition{data: model.Card{
		Number: "test-terrain", Name: "测试地形", Type: model.CardTypeItem, Tag: "地形-炼金",
		ElementsCost: map[string]int{model.ElementWater: 1}, Life: -1, Attack: -1, Power: -1,
	}}
	previous := cards.DefinitionDB
	cards.DefinitionDB = maps.Clone(previous)
	t.Cleanup(func() { cards.DefinitionDB = previous })
	cards.DefinitionDB[def.ID()] = def
	ps := e.State.Players[0]
	card := e.newCardInstance(&def.data, 0, 0)
	ps.Hand = []*CardInstance{card}
	ps.Elements = map[string]int{model.ElementWater: 2}
	return e, ps, card
}

func TestTerrainPlacementAndPublicBoard(t *testing.T) {
	for _, action := range []string{"place_terrain", "use_item"} {
		t.Run(action, func(t *testing.T) {
			e, ps, terrain := setupTerrainTest(t)
			unit := ps.Units[1][1]
			play := ActionMessage{Action: action, Data: map[string]any{"instance_id": terrain.InstanceID, "col": 1, "row": 1}}
			if err := e.HandleAction(0, play); err != nil {
				t.Fatal(err)
			}
			if len(ps.Hand) != 0 || ps.Elements[model.ElementWater] != 1 || ps.Terrain[1][1] != terrain ||
				unit == nil || ps.Units[1][1] != unit || terrain.Position == nil || *terrain.Position != (Position{Col: 1, Row: 1}) ||
				terrain.EnterTurn != e.State.TurnNumber {
				t.Fatal("placement must pay once, remove from hand and leave the unit in place")
			}
			if e.findUnitOnGrid(ps, terrain.InstanceID) != nil || e.findCardOnField(ps, terrain.InstanceID) != terrain ||
				!slices.Contains(e.ruleSources(ps), terrain) {
				t.Fatal("terrain must be a field rule source independent of the unit layer")
			}
			for viewer, board := range map[string]any{
				"owner": e.GetStateForPlayer(0)["you"], "opponent": e.GetStateForPlayer(1)["opponent"],
				"spectator": e.GetStateForSpectator()["you"],
			} {
				state := board.(map[string]any)
				item := state["terrain"].([3][3]any)[1][1].(map[string]any)
				hero := state["units"].([3][3]any)[1][1].(map[string]any)
				if item["instance_id"] != terrain.InstanceID || item["is_terrain"] != true || hero["instance_id"] != unit.InstanceID {
					t.Errorf("%s must see both cards in the same cell", viewer)
				}
			}
			second := e.newCardInstance(terrain.Card, 0, 0)
			ps.Hand = append(ps.Hand, second)
			play.Data["instance_id"] = second.InstanceID
			if err := e.HandleAction(0, play); err == nil || ps.Terrain[1][1] != terrain || ps.Elements[model.ElementWater] != 1 ||
				len(ps.Hand) != 1 || ps.Hand[0] != second {
				t.Fatal("occupied terrain layer must reject a second card without spending")
			}
			if !e.removeFieldCardFromGameByID(terrain.InstanceID) || ps.Units[1][1] != unit || ps.Terrain[1][1] != nil ||
				len(ps.Exile) != 1 || ps.Exile[0].InstanceID != terrain.InstanceID || ps.Exile[0].Position != nil {
				t.Fatal("removing terrain must clear only its layer and reset its position")
			}
		})
	}
}

func TestTerrainPlacementValidationBeforePayment(t *testing.T) {
	e, ps, terrain := setupTerrainTest(t)
	play := ActionMessage{Action: "place_terrain", Data: map[string]any{"instance_id": terrain.InstanceID, "col": 0, "row": 2}}
	if err := e.HandleAction(1, play); err == nil {
		t.Fatal("wrong seat placed terrain")
	}
	play.Data["col"] = 3
	if err := e.HandleAction(0, play); err == nil || ps.Elements[model.ElementWater] != 2 {
		t.Fatal("invalid coordinates must not spend elements")
	}
	play.Data["col"] = 0
	ps.Elements[model.ElementWater] = 0
	if err := e.HandleAction(0, play); err == nil || ps.Terrain[0][2] != nil || len(ps.Hand) != 1 || ps.Hand[0] != terrain || terrain.Position != nil {
		t.Fatal("insufficient elements must leave terrain in hand")
	}
}

func TestTerrainDecisionsKeepUnitAndTerrainSlotsIndependent(t *testing.T) {
	e, ps, terrain := setupTerrainTest(t)
	second := e.newCardInstance(terrain.Card, 0, 0)
	companion := e.newCardInstance(cards.PlayableCardDB["1021001"], 0, 0)
	ps.Hand = append(ps.Hand, second, companion)
	getOptions := func(card *CardInstance) DecisionCard {
		t.Helper()
		observation, err := e.ObserveDecision(0)
		if err != nil {
			t.Fatal(err)
		}
		return observation.Cards[card.InstanceID]
	}
	options := getOptions(terrain)
	if options.CanUseItem || len(options.TerrainPositions) != 9 || !slices.Contains(options.TerrainPositions, *ps.Hero.Position) {
		t.Fatal("terrain requires coordinates and may share a cell with a unit")
	}
	pos := Position{Col: 0, Row: 2}
	for _, move := range []struct {
		action string
		card   *CardInstance
	}{{"place_terrain", terrain}, {"summon", companion}} {
		if err := e.HandleAction(0, ActionMessage{Action: move.action, Data: map[string]any{
			"instance_id": move.card.InstanceID, "col": pos.Col, "row": pos.Row,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	if ps.Terrain[pos.Col][pos.Row] != terrain || ps.Units[pos.Col][pos.Row] != companion {
		t.Fatal("summoning onto terrain must preserve both layers")
	}
	options = getOptions(second)
	if options.CanUseItem || len(options.TerrainPositions) != 8 || slices.Contains(options.TerrainPositions, pos) {
		t.Fatal("only the occupied terrain layer should block a terrain position")
	}
	e.State.CurrentTurn = 1
	if len(getOptions(second).TerrainPositions) != 0 {
		t.Fatal("no terrain placement during an opponent's turn")
	}
}

func TestTerrainUsesOrdinaryItemDeckLimits(t *testing.T) {
	setupTestEngine(t)
	db := maps.Clone(cards.PlayableCardDB)
	for _, tc := range []struct {
		number, tag string
		copies      int
		valid       bool
	}{
		{"2021999", "地形-炼金", 2, true},
		{"2021999", "地形", 3, false},
		{"2021999", "传奇-地形", 1, true},
		{"2021999", "传奇-地形", 2, false},
		{"2001999", "衍生-地形", 1, false},
	} {
		deck, err := model.ParseDeckCode(testDeckCode)
		if err != nil {
			t.Fatal(err)
		}
		card := &model.Card{Number: tc.number, Type: model.CardTypeItem, Tag: tc.tag}
		db[card.Number] = card
		for i := 0; i < tc.copies; i++ {
			deck.MainDeck[i] = card.Number
		}
		if err := deck.Validate(db); (err == nil) != tc.valid {
			t.Errorf("%s x%d, valid = %t, error = %v", tc.tag, tc.copies, tc.valid, err)
		}
	}
}
