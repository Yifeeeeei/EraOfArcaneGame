package game

import (
	"encoding/json"
	"eraofarcane/model"
	"slices"
	"sync"
	"testing"
)

func setupTeamMatchTest(t *testing.T) *Engine {
	t.Helper()
	e := setupReportedBugEngine(t)
	e.State.Mode = ModeTeams
	e.State.MulliganDone = make([]bool, ModeTeams.Seats())
	e.State.Players = append(e.State.Players,
		NewPlayerState(2, "P3", &model.Deck{}),
		NewPlayerState(3, "P4", &model.Deck{}),
	)
	for seat, ps := range e.State.Players {
		ps.Hero = placeUnit(baseCard(t, "4411002"), seat, 1, 1, e)
		ps.Hero.IsHorizontal = false
	}
	return e
}

func setupTeamMulligan(t *testing.T) *Engine {
	t.Helper()
	e := setupReportedBugEngine(t)
	deck, err := model.ParseDeckCode(testDeckCode)
	if err != nil {
		t.Fatal(err)
	}
	var seats [4]MatchSeat
	for i, name := range []string{"A1", "A2", "B1", "B2"} {
		seats[i] = MatchSeat{Name: name, Deck: deck}
	}
	if err := e.SetupTeamGame(seats, 0); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestTeamMulliganFourSeatsShareOneOpeningSnapshot(t *testing.T) {
	e := setupTeamMulligan(t)
	opening := e.revision
	var wg sync.WaitGroup
	var errs [4]error
	for seat := range errs {
		wg.Go(func() {
			errs[seat] = e.HandleAction(seat, ActionMessage{
				Action: "mulligan", ExpectedRevision: &opening,
				Data: map[string]any{"keep": seat%2 == 0},
			})
		})
	}
	wg.Wait()
	for seat, err := range errs {
		if err != nil || !e.State.MulliganDone[seat] {
			t.Fatalf("seat %d did not finish: %v", seat, err)
		}
	}
	if e.revision != opening+4 || e.State.Phase != PhaseMain || e.State.TurnNumber != 1 {
		t.Fatalf("expected one game start, got revision=%d phase=%v turn=%d", e.revision, e.State.Phase, e.State.TurnNumber)
	}
}

func TestTeamMulliganOnlyRebasesIndependentOpeningChoices(t *testing.T) {
	e := setupTeamMulligan(t)
	opening := e.revision
	keep := func(seat int, expected uint64) {
		t.Helper()
		if err := e.HandleAction(seat, ActionMessage{
			Action: "mulligan", ExpectedRevision: &expected, Data: map[string]any{"keep": true},
		}); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(seat int, action string, expected uint64) {
		t.Helper()
		before := e.revision
		_, executed, err := e.HandleActionWithRevision(seat, ActionMessage{
			Action: action, ExpectedRevision: &expected, Data: map[string]any{"keep": false},
		})
		if err == nil || executed || e.revision != before {
			t.Fatalf("seat %d %s at %d should have failed preflight: %v", seat, action, expected, err)
		}
	}
	keep(0, opening)
	reject(0, "mulligan", opening)
	reject(1, "mulligan", opening-1)
	reject(1, "mulligan", e.revision+1)
	reject(1, "end_turn", opening)
	if err := e.DebugAddCard(2, "1021001", "hand", 1); err != nil {
		t.Fatal(err)
	}
	reject(2, "mulligan", opening)
	edited := e.revision
	keep(1, edited)
	reject(2, "mulligan", opening)
	keep(2, edited)
	keep(3, edited)
	reject(3, "mulligan", edited)
}

func TestOpeningHeroLoadAppliesToBothSeatsOnEitherFirstTeam(t *testing.T) {
	for team, name := range []string{"甲队先攻", "乙队先攻"} {
		t.Run(name, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			first := team * 2
			e.State.FirstPlayer, e.State.CurrentTurn, e.State.IsFirstTurn = first, first, true
			for seat, ps := range e.State.Players {
				if seat%2 == 0 {
					setElementsGain(ps.Hero, map[string]int{model.ElementFire: 3})
				} else {
					setElementsGain(ps.Hero, map[string]int{model.ElementFire: 1, model.ElementWater: 4})
				}
			}

			for turn, leader := range []int{first, 2 - first, first} {
				limited := turn == 0
				for seat := leader; seat <= leader+1; seat++ {
					ps := e.State.Players[seat]
					if e.GetStateForPlayer(seat)["hero_consume_limited"] != limited {
						t.Fatalf("seat %d received the wrong hero load state on turn %d", seat, turn)
					}
					data := map[string]any{"instance_id": ps.Hero.InstanceID}
					if limited && seat == leader+1 {
						err := e.HandleAction(seat, ActionMessage{Action: "consume", Data: data})
						if err == nil || ps.Hero.IsHorizontal || totalElementCost(ps.Elements) != 0 {
							t.Fatal("the second seat must choose its reduced mixed load before paying")
						}
						data["gain"] = map[string]int{model.ElementFire: 1, model.ElementWater: 2}
					}
					if err := e.HandleAction(seat, ActionMessage{Action: "consume", Data: data}); err != nil {
						t.Fatal(err)
					}
					fire, water := 3, 0
					if seat == leader+1 {
						fire, water = 1, 4
					}
					if limited {
						fire, water = (fire+1)/2, water/2
					}
					if ps.Elements[model.ElementFire] != fire || ps.Elements[model.ElementWater] != water {
						t.Fatalf("seat %d on turn %d gained %v, expected %d fire and %d water", seat, turn, ps.Elements, fire, water)
					}
				}
				for seat := leader; seat <= leader+1; seat++ {
					if err := e.HandleAction(seat, ActionMessage{Action: "end_turn"}); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestTeamTurnAllowsBothSeatsAndKeepsHiddenZonesPrivate(t *testing.T) {
	e := setupTeamMatchTest(t)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	revision := e.revision
	for seat := 0; seat < 2; seat++ {
		wg.Go(func() {
			errs <- e.HandleAction(seat, ActionMessage{Action: "consume", ExpectedRevision: &revision, Data: map[string]any{
				"instance_id": e.State.Players[seat].Hero.InstanceID,
			}})
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !e.State.Players[0].Hero.IsHorizontal || !e.State.Players[1].Hero.IsHorizontal {
		t.Fatal("both teammates must act during the shared main phase")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if e.State.CurrentTurn != 0 || e.mayPlay(1) || !e.mayPlay(0) {
		t.Fatal("only the teammate who ended should lose main phase actions")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "resume_turn"}); err != nil || !e.mayPlay(1) {
		t.Fatalf("withdraw ready: %v", err)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if e.State.CurrentTurn != 2 || !e.mayPlay(2) || !e.mayPlay(3) {
		t.Fatal("the shared turn should pass only once both teammates finish")
	}
	view := e.GetStateForPlayer(3)
	for _, player := range view["players"].([]map[string]any) {
		for _, zone := range []string{"hand", "skill_pool", "deck_summary"} {
			if _, found := player[zone]; found {
				t.Fatalf("public seat exposes %s", zone)
			}
		}
	}
	if _, ownerHand := view["you"].(map[string]any)["hand"]; !ownerHand {
		t.Fatal("the recipient must still see their own hand")
	}
}

func TestTeamDefenseUsesOnlyTheAssignedSeatsCardsAndResources(t *testing.T) {
	e := setupTeamMatchTest(t)
	p0, p1, p2, p3 := e.State.Players[0], e.State.Players[1], e.State.Players[2], e.State.Players[3]
	attack := readySkill(baseCard(t, "3621011"), 0)
	foreignBoost := readySkill(baseCard(t, "3121001"), 1)
	defense := readySkill(baseCard(t, "3521013"), 2)
	ownBoost := readySkill(baseCard(t, "3621013"), 2)
	foreignDefense := readySkill(baseCard(t, "3621013"), 3)
	p0.Skills[0], p1.Skills[0] = attack, foreignBoost
	p2.Skills[0], p2.Skills[1], p3.Skills[0] = defense, ownBoost, foreignDefense
	p0.Elements[model.ElementLight], p0.Elements[model.ElementShadow] = 1, 4
	p2.Elements[model.ElementLight], p2.Elements[model.ElementShadow] = 2, 2
	p3.Elements[model.ElementShadow] = 3

	target := placeUnit(baseCard(t, "1421010"), 3, 1, 0, e)
	other := placeUnit(baseCard(t, "1421010"), 2, 1, 0, e)
	declare := ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": attack.InstanceID, "target_type": "unit", "target_owner": 3,
		"target_col": 1, "target_row": 0, "area_col": 1, "area_row": 0,
		"boost_ids": []any{foreignBoost.InstanceID},
	}}
	if err := e.HandleAction(0, declare); err == nil || attack.IsHorizontal || p0.Elements[model.ElementShadow] != 4 {
		t.Fatalf("off-seat attack boost must fail before payment: %v", err)
	}
	delete(declare.Data, "boost_ids")
	if err := e.HandleAction(0, declare); err != nil {
		t.Fatal(err)
	}
	spell := e.State.PendingSpell
	if spell == nil || e.decisionPlayer() != 3 {
		t.Fatal("the targeted seat must receive the first opportunity to defend")
	}
	for _, pos := range e.pendingSpellAffectedPositions(spell) {
		if pos["owner_id"] != 3 {
			t.Fatalf("square expanded to another battlefield: %+v", pos)
		}
	}
	if err := e.HandleAction(2, ActionMessage{Action: "no_defend"}); err == nil {
		t.Fatal("a teammate cannot pass on the targeted seat's behalf")
	}
	oldWindow := int(spell.defense.id)
	if err := e.HandleAction(3, ActionMessage{Action: "delegate_defense", Data: map[string]any{"window_id": oldWindow}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(3, ActionMessage{Action: "no_defend"}); err == nil || e.decisionPlayer() != 2 {
		t.Fatal("delegation must grant exclusive authority to the alternate seat")
	}
	if err := e.HandleAction(2, ActionMessage{Action: "no_defend", Data: map[string]any{"window_id": oldWindow}}); err == nil {
		t.Fatal("the first defense window nonce must be invalid after delegation")
	}
	submit := ActionMessage{Action: "defend", Data: map[string]any{
		"skill_ids": []any{defense.InstanceID}, "boost_ids": []any{foreignDefense.InstanceID},
	}}
	if err := e.HandleAction(2, submit); err == nil || defense.IsHorizontal || p2.Elements[model.ElementLight] != 2 {
		t.Fatalf("off-seat defense boost must fail before payment: %v", err)
	}
	submit.Data["boost_ids"] = []any{ownBoost.InstanceID}
	submit.Data["overexert_ids"] = []any{p3.Hero.InstanceID}
	if err := e.HandleAction(2, submit); err == nil || p3.Hero.IsHorizontal {
		t.Fatalf("off-seat overexertion must fail before payment: %v", err)
	}
	delete(submit.Data, "overexert_ids")
	if err := e.HandleAction(2, submit); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingSpell != nil || !defense.IsHorizontal || !ownBoost.IsHorizontal ||
		p2.Elements[model.ElementShadow] != 0 || p3.Elements[model.ElementShadow] != 3 ||
		target.CurrentLife != target.Card.Life || other.CurrentLife != other.Card.Life {
		t.Fatal("a successful delegated defense must use only the defender's resources")
	}
}

func TestTeamDecisionOpponentsAndAttackOptionsFollowFacingSeats(t *testing.T) {
	e := setupTeamMatchTest(t)
	for seat := range e.State.Players {
		placeUnit(baseCard(t, "1421010"), seat, seat%2, 0, e).AttackBonus = 3
		e.State.Players[seat].Skills[0] = readySkill(baseCard(t, "3621011"), seat)
	}
	assertOpponent := func(seat, paired int) {
		t.Helper()
		snapshot, err := e.ObserveDecision(seat)
		if err != nil {
			t.Fatal(err)
		}
		var view struct {
			Opponent struct {
				ID int `json:"player_id"`
			} `json:"opponent"`
			Players json.RawMessage `json:"players"`
		}
		if err := json.Unmarshal(snapshot.State, &view); err != nil || view.Opponent.ID != paired || view.Players != nil {
			t.Fatalf("seat %d expected only opponent %d, got %+v (%v)", seat, paired, view, err)
		}
		you := e.State.Players[seat]
		facing := e.State.Players[paired].Units[paired%2][0]
		attacks := snapshot.Cards[you.Units[seat%2][0].InstanceID].AttackTargets
		if !slices.Equal(attacks, []Position{*facing.Position}) {
			t.Fatalf("seat %d has wrong attack targets: %v", seat, attacks)
		}
		targets := snapshot.Cards[you.Skills[0].InstanceID].Targets
		if !slices.ContainsFunc(targets, func(target DecisionTarget) bool { return target.InstanceID == facing.InstanceID }) {
			t.Fatalf("seat %d cannot cast on its facing opponent", seat)
		}
		for _, target := range targets {
			for _, hit := range target.Impacts {
				if e.findFieldCardByInstance(e.State.Players[paired], hit.InstanceID) == nil {
					t.Fatalf("spell target impacts another board: %+v", hit)
				}
			}
		}
	}
	for seat := range e.State.Players {
		assertOpponent(seat, seat^2)
	}
	e.State.Players[3].Defeated = true
	assertOpponent(1, 2)
}

func TestTeamDefenseCannotBeDelegatedToBot(t *testing.T) {
	e := setupTeamMatchTest(t)
	e.State.Players[3].IsBot = true
	attack := readySkill(baseCard(t, "3621011"), 0)
	e.State.Players[0].Skills[0] = attack
	e.State.Players[0].Elements[model.ElementLight], e.State.Players[0].Elements[model.ElementShadow] = 1, 4
	placeUnit(baseCard(t, "1421010"), 2, 1, 0, e)
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": attack.InstanceID, "target_type": "unit", "target_owner": 2,
		"target_col": 1, "target_row": 0, "area_col": 1, "area_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(2, ActionMessage{Action: "delegate_defense"}); err == nil || e.decisionPlayer() != 2 {
		t.Fatal("the defense must stay with the attacked player when their teammate is a bot")
	}
}

func TestTeamMatchEliminationAndSameBatchDraw(t *testing.T) {
	e := setupTeamMatchTest(t)
	p := e.State.Players
	remaining := placeUnit(baseCard(t, "1621011"), 2, 1, 0, e)
	e.ApplyDamage(DamageRequest{Target: p[2].Hero, Amount: 20, SourcePlayer: 0, SourceKnown: true})
	if !p[2].Defeated || p[3].Defeated || e.State.Phase == PhaseGameOver ||
		e.unitInOwnerGrid(remaining, 2) || len(p[2].Exile) != 1 {
		t.Fatal("single defeat removes the remaining field without ending the match")
	}
	e.ApplyDamage(DamageRequest{Target: p[0].Hero, Amount: 20, SourcePlayer: 3, SourceKnown: true})
	e.beginResolution()
	e.ApplyDamage(DamageRequest{Target: p[1].Hero, Amount: 20, SourcePlayer: 3, SourceKnown: true})
	e.ApplyDamage(DamageRequest{Target: p[3].Hero, Amount: 20, SourcePlayer: 1, SourceKnown: true})
	e.endResolution()
	if e.State.Phase != PhaseGameOver || e.State.Winner != -2 {
		t.Fatalf("simultaneous final defeats must draw, phase=%v winner=%d", e.State.Phase, e.State.Winner)
	}
}

func TestTeamSurrenderWaitsForLivingTeammates(t *testing.T) {
	e := setupTeamMatchTest(t)
	vote := ActionMessage{Action: "surrender_team"}
	for _, seat := range []int{0, 0, 1} {
		if err := e.HandleAction(seat, vote); err != nil {
			t.Fatal(err)
		}
		if e.State.Phase == PhaseGameOver {
			t.Fatal("a single active vote must not concede the match")
		}
	}
	if err := e.HandleAction(0, vote); err != nil {
		t.Fatal(err)
	}
	if e.State.Phase != PhaseGameOver || e.State.Winner != 1 {
		t.Fatal("both votes must award the match to the other team")
	}
}
