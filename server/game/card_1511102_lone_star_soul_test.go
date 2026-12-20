package game

import "testing"

func TestLoneStarSoulCounterattack(t *testing.T) {
	// Acting first or second must not change the lifetime of the bonus.
	for _, first := range []int{0, 1} {
		e := setupReportedBugEngine(t)
		e.State.CurrentTurn, e.State.FirstPlayer = 1, first
		for seat, p := range e.State.Players {
			p.Hero = placeUnit(baseCard(t, "4311003"), seat, 1, 1, e)
		}
		soul := placeUnit(baseCard(t, "1511102"), 0, 1, 0, e)
		enemy := placeUnit(baseCard(t, "1021013"), 1, 1, 0, e)
		attack := func(unit *CardInstance) {
			t.Helper()
			if err := e.HandleAction(unit.OwnerID, ActionMessage{Action: "attack", Data: map[string]any{
				"attacker_id": unit.InstanceID, "target_col": 1, "target_row": 0,
			}}); err != nil {
				t.Fatal(err)
			}
		}
		endTurn := func(seat int) {
			t.Helper()
			if err := e.HandleAction(seat, ActionMessage{Action: "end_turn"}); err != nil {
				t.Fatal(err)
			}
		}

		attack(enemy)
		if e.State.Players[0].Shield != 1 || effectiveCurrentAttack(soul) != 2 {
			t.Fatal("expected one shield and one attack on taking enemy damage")
		}
		endTurn(1)
		if got := e.cardToInfo(soul)["current_attack"]; got != 2 {
			t.Fatalf("first seat %d: attack shown on own turn = %v, want 2", first, got)
		}
		attack(soul)
		if damage := enemy.Card.Life - enemy.CurrentLife; damage != 2 {
			t.Fatalf("counterattack did %d damage, want 2", damage)
		}
		endTurn(0)
		if got := e.cardToInfo(soul)["current_attack"]; got != 1 {
			t.Fatalf("attack after own turn = %v, want 1", got)
		}
	}
}

func TestLoneStarSoulBonusesExpireIndependently(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.State.CurrentTurn = 1
	soul := placeUnit(baseCard(t, "1511102"), 0, 0, 0, e)
	soul.AttackBonus = 1
	enemy := &EffectContext{Engine: e, PlayerID: 1, Source: readySkill(baseCard(t, "3121001"), 1)}
	enemy.DealDamage(soul, 2)
	if effectiveCurrentAttack(soul) != 3 || e.State.Players[0].Shield != 1 {
		t.Fatal("two damage in one hit should grant just one attack and one shield")
	}
	e.advanceTurn()
	enemy.DealDamage(soul, 1)
	if effectiveCurrentAttack(soul) != 4 || e.State.Players[0].Shield != 2 {
		t.Fatal("enemy effect during own turn should stack with the previous bonus")
	}
	e.advanceTurn()
	if effectiveCurrentAttack(soul) != 3 {
		t.Fatal("only the bonus from the first hit should expire")
	}
	e.advanceTurn()
	if effectiveCurrentAttack(soul) != 2 {
		t.Fatal("the second bonus should expire without removing permanent attack")
	}
	e.healUnit(soul, 2, nil)
	enemy.DealDamage(soul, 1)
	e.returnUnitToHand(soul, 0)
	returned := e.State.Players[0].Hand[0]
	if effectiveCurrentAttack(returned) != 1 {
		t.Fatal("returning to hand must clear all field bonuses")
	}
	e.State.Players[0].Hand = e.State.Players[0].Hand[1:]
	returned.Position = &Position{Col: 0, Row: 0}
	e.State.Players[0].Units[0][0] = returned
	e.advanceTurn()
	if effectiveCurrentAttack(returned) != 1 {
		t.Fatal("the previous visit must not grant attack after re-entry")
	}
}

func TestLoneStarSoulCarriesEachHitAcrossTeamTurns(t *testing.T) {
	e := setupTeamMatchTest(t)
	soul := placeUnit(baseCard(t, "1511102"), 3, 0, 0, e)
	for _, seat := range []int{0, 1, 2} {
		e.ApplyDamage(DamageRequest{Source: e.State.Players[seat].Hero, Target: soul, Kind: "effect", Amount: 1})
	}
	if e.State.Players[3].Shield != 2 || effectiveCurrentAttack(soul) != 3 {
		t.Fatal("each enemy hit should count once, and allied damage should not count")
	}
	for seat, want := range []int{3, 3, 3, 1} {
		if err := e.HandleAction(seat, ActionMessage{Action: "end_turn"}); err != nil {
			t.Fatal(err)
		}
		if got := effectiveCurrentAttack(soul); got != want {
			t.Fatalf("after seat %d ended: attack = %d, want %d", seat, got, want)
		}
	}
}
