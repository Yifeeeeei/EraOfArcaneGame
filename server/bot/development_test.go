package bot

import (
	"slices"
	"testing"

	"eraofarcane/game"
)

func TestDevelopmentSeparatesLoadFromSpendableElements(t *testing.T) {
	s := state{Number: 1, HeroConsumeLimited: true}
	s.You.Elements = map[string]int{"气": 1}
	hero := &card{ID: "hero", Type: "人物", Gain: map[string]int{"气": 4}}
	friend := &card{ID: "friend", Type: "伙伴", Horizontal: true, Gain: map[string]int{"气": 3}}
	s.You.Units[1][1], s.You.Units[0][1] = hero, friend
	s.You.Equipment = []*card{{ID: "item", Gain: map[string]int{"光": 2}}}
	opts := map[string]game.DecisionCard{
		hero.ID:   {CanConsume: true},
		friend.ID: {ConsumeGain: friend.Gain},
		"item":    {CanConsume: true, ConsumeGain: map[string]int{"光": 1}},
	}
	p := New()
	if d := p.development(s, opts); d.Load != 9 || d.Liquid != 4 || d.Peak != 4 || d.Companions != 1 {
		t.Fatalf("counted unavailable resources: %+v", d)
	}
	p.commitOffense()
	delete(opts, hero.ID)
	if d := p.development(s, opts); d.Liquid != 2 || d.Peak != 4 || d.IdleRounds != 0 {
		t.Fatalf("payment lost the round peak: %+v", d)
	}
	s.Number = 3
	s.You.Units[0][1] = nil
	if d := p.development(s, opts); d.Peak != 2 || d.IdleRounds != 2 || !d.Committed {
		t.Fatalf("wrong round or commitment after a loss: %+v", d)
	}
	s.You.Units[0][1] = friend
	friend.Gain["气"]++
	if d := p.development(s, opts); d.IdleRounds != 0 {
		t.Fatalf("new load did not count as progress: %+v", d)
	}
	if New().development(s, opts).Committed {
		t.Fatal("commitment leaked across games")
	}
}

func TestTraceMatchesDecisionWithoutChangingIt(t *testing.T) {
	e := scenario(t)
	e.State.Players[0].Elements["火"] = 3
	put(t, e, "3121001", 0, 0, 0)
	obs, err := e.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	var trace EconomySnapshot
	d, ok, err := New().NextWithTrace(obs, &trace)
	if err != nil || !ok || d.Action.Action != "cast_spell" {
		t.Fatalf("trace failed: %+v %v", d, err)
	}
	if trace.Card != "3121001" || trace.Load != 4 || trace.Ready != 7 || trace.Partners != 0 {
		t.Fatalf("expected the resources before casting, got %+v", trace)
	}
	if normal := next(t, e, New(), 0); Fingerprint(normal.Action) != Fingerprint(d.Action) {
		t.Fatalf("diagnostics affected play: %+v vs %+v", normal, d)
	}
}

func TestDefensePreservesUnneededSources(t *testing.T) {
	var s state
	s.You.Units[0][0] = &card{ID: "air", Type: "伙伴", Gain: map[string]int{"气": 1}}
	s.You.Units[1][0] = &card{ID: "light", Type: "伙伴", Gain: map[string]int{"光": 1}}
	s.You.Units[1][1] = &card{ID: "hero", Type: "人物", Gain: map[string]int{"暗": 4}}
	opts := map[string]game.DecisionCard{}
	for _, c := range s.You.units() {
		opts[c.ID] = game.DecisionCard{CanOverexert: true}
	}
	for _, tc := range []struct {
		cost map[string]int
		want []string
	}{
		{map[string]int{"暗": 3}, []string{"hero"}},
		{map[string]int{"暗": 3, "光": 1}, []string{"light", "hero"}},
		{map[string]int{"气": 1, "光": 1}, []string{"air", "light"}},
	} {
		pay, ids, ok := defensivePayment(s, opts, tc.cost, true)
		if !ok || !slices.Equal(ids, tc.want) || sum(pay) != sum(tc.cost) {
			t.Fatalf("cost %v: payment %v from %v, want %v", tc.cost, pay, ids, tc.want)
		}
	}
	if _, _, ok := defensivePayment(s, opts, map[string]int{"暗": 3}, false); ok {
		t.Fatal("used protected hero")
	}
}

func TestThunderlightBuildsAirPackageBeforeOrdinaryAttack(t *testing.T) {
	for _, finish := range []bool{false, true} {
		e, p := thunderScenario(t)
		ps := e.State.Players[0]
		ps.Hero.IsHorizontal = true
		ps.Elements["气"] = 2
		put(t, e, "3321002", 0, 0, 0)
		ps.SkillPool = []*game.CardInstance{dawnTestCard("3321106", 0)}
		if finish {
			e.State.Players[1].Hero.CurrentLife = 1
		}
		d := applyNext(t, e, p)
		if (d.Action.Action == "cast_spell") != finish {
			t.Fatalf("finish=%v: %+v", finish, d)
		}
	}
}

func TestFireBoostsForLethalAgainstPublicDefense(t *testing.T) {
	e := scenario(t)
	ps, enemy := e.State.Players[0], e.State.Players[1]
	ps.Elements["火"] = 4
	enemy.Hero.CurrentLife = 1
	enemy.Elements["火"] = 2
	put(t, e, "3121001", 0, 0, 0)
	ps.Skills[1] = dawnTestCard("3121003", 0)
	ps.Skills[1].IsHorizontal = false
	put(t, e, "3121003", 1, 0, 0)
	d := applyNext(t, e, New())
	if d.Action.Action != "cast_spell" || e.State.PendingSpell == nil || e.State.PendingSpell.TotalPower <= 4 {
		t.Fatalf("missed affordable boosted finish: %+v", d)
	}
}

func TestDawnStopsLifeGainThatWouldPreventLethal(t *testing.T) {
	e, p := dawnScenario(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	own.Elements["光"] = 5
	dawn := put(t, e, dawnSpell, 0, 0, 0)
	dawn.PowerBonus, dawn.AttackBonus = 9, 1
	own.Skills[1] = dawnTestCard(dawnMoon, 0)
	own.Skills[1].IsHorizontal = false
	put(t, e, dawnPony, 0, 0, 2)
	put(t, e, dawnPony, 0, 2, 2)
	enemy.Hero.CurrentLife = 2
	enemy.Elements["暗"] = 3
	e.State.CurrentTurn = 1
	spell := put(t, e, moonSuck, 1, 0, 0)
	if err := e.HandleAction(1, dawnCast(&card{ID: spell.InstanceID}, game.DecisionTarget{Type: "unit", Position: *own.Hero.Position}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	playDawnDecision(t, e, p, 0, "defend")
	if dawn.IsHorizontal {
		t.Fatal("spent the winning attack")
	}
}

func TestDawnReservesMatureSpellUnlessHeroIsThreatened(t *testing.T) {
	for _, life := range []int{6, 3} {
		e, p := dawnScenario(t)
		own, enemy := e.State.Players[0], e.State.Players[1]
		own.Hero.CurrentLife = life
		own.Elements["光"] = 5
		dawn := put(t, e, dawnSpell, 0, 0, 0)
		dawn.PowerBonus, dawn.AttackBonus = 9, 2
		for i := range 3 {
			put(t, e, dawnPony, 0, i, 2)
		}
		e.State.CurrentTurn = 1
		enemy.Elements["火"] = 6
		spell := put(t, e, "3121001", 1, 0, 0)
		spell.AttackBonus = 2
		if err := e.HandleAction(1, dawnCast(&card{ID: spell.InstanceID}, game.DecisionTarget{Type: "unit", Position: *own.Hero.Position}, nil, nil)); err != nil {
			t.Fatal(err)
		}
		want := "no_defend"
		if life == 3 {
			want = "defend"
		}
		playDawnDecision(t, e, p, 0, want)
	}
}

func TestThunderlightCanBreakShieldThenFinish(t *testing.T) {
	e, p := thunderScenario(t)
	ps, enemy := e.State.Players[0], e.State.Players[1]
	enemy.Hero.CurrentLife, enemy.Shield = 1, 1
	ps.Elements["气"] = 6
	put(t, e, "3321002", 0, 0, 0)
	ps.Skills[1] = dawnTestCard("3321004", 0)
	ps.Skills[1].IsHorizontal = false
	p.commitOffense()
	for i := range 2 {
		playDawnDecision(t, e, p, 0, "cast_spell")
		if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
			t.Fatal(err)
		}
		if i == 0 && (enemy.Shield != 0 || enemy.Hero.CurrentLife != 1) {
			t.Fatal("first spell should break the shield")
		}
	}
	if e.State.Phase != game.PhaseGameOver || e.State.Winner != 0 {
		t.Fatal("did not finish with second spell")
	}
}

func TestDirectAttackFinishesThroughSpellShield(t *testing.T) {
	e, p := thunderScenario(t)
	w := put(t, e, "1321111", 0, 1, 0)
	w.AttackBonus = 2
	e.State.Players[1].Hero.CurrentLife = 1
	e.State.Players[1].Shield = 8
	playDawnDecision(t, e, p, 0, "attack")
	if e.State.Phase != game.PhaseGameOver || e.State.Winner != 0 {
		t.Fatal("missed direct finish")
	}
}

func TestPetrifiedScarletWingCannotJustifyEmptyRite(t *testing.T) {
	e, p := moonScenario(t, 2, moonRite)
	wing := put(t, e, moonWing, 0, 0, 2)
	wing.Statuses[game.StatusPetrify] = 1
	e.State.Players[1].Hero.CurrentLife = 1
	playDawnDecision(t, e, p, 0, "end_turn")
}

func TestTimeCycleStopsBotsFromFundingForbiddenCards(t *testing.T) {
	for _, id := range []string{ProfileID, ThunderlightProfileID, CorrosionProfileID, RedMoonProfileID, DreamWaterProfileID, DawnProfileID} {
		e, policies := profileFixture(t, id, ProfileID, 31)
		e.State.Phase, e.State.CurrentTurn, e.State.TurnNumber = game.PhaseMain, 0, 3
		ps := e.State.Players[0]
		ps.Hand, ps.SkillPool = nil, nil
		clear(ps.Elements)
		for _, n := range []string{"1021001", "2121006", "2321104", "2421109", "2621105", "2021003", "2521104", "2021101", "2321103"} {
			handCard(t, e, n)
		}
		clock := put(t, e, "3411101", 1, 0, 0)
		clock.Statuses[game.StatusAbilityDuration] = 1
		if d := next(t, e, policies[0], 0); d.Action.Action != "end_turn" {
			t.Errorf("%s funded a restricted card: %+v", id, d)
		}
	}
}
