package game

import (
	"eraofarcane/model"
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
