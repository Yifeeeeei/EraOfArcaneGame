package bot

import (
	"eraofarcane/game"
	"slices"
	"testing"
)

func TestFinishingLineNeedsDistinctAttacksAndUnspentLoad(t *testing.T) {
	hero := &card{ID: "enemy", Life: 2, Position: &game.Position{Col: 1, Row: 1}}
	s := state{Opponent: player{Hero: hero}}
	s.Opponent.Units[1][1] = hero
	s.You.Skills = []*card{{ID: "wave"}}
	impact := game.DecisionTarget{Type: "unit", Cost: dawnLight(1), Power: 4, Impacts: []game.DecisionImpact{{InstanceID: hero.ID, Damage: 1}}}
	opts := map[string]game.DecisionCard{
		"wave": {CanCast: true, Targets: []game.DecisionTarget{impact, impact}},
		"unit": {CanConsume: true, AttackTargets: []game.Position{*hero.Position}},
	}
	p := New()
	s.You.Elements = dawnLight(2)
	if _, ok := p.finishingLine(s, opts); ok {
		t.Fatal("two centres of one area spell counted twice")
	}
	s.You.Units[0][0] = &card{ID: "unit", Type: "伙伴", Attack: 1, Gain: dawnLight(1)}
	s.You.Elements = nil
	if _, ok := p.finishingLine(s, opts); ok {
		t.Fatal("attacker cannot also tap to pay for a spell")
	}
	s.You.Elements = dawnLight(1)
	s.Opponent.Skills = []*card{{ID: "guard", CanDefend: true, DefensePower: 4, DefenseCost: dawnLight(1)}}
	s.EnemyDefenseLoad = dawnLight(1)
	if _, ok := p.finishingLine(s, opts); ok {
		t.Fatal("the equal power guard stops the second hit")
	}
	s.EnemyDefenseLoad = dawnLight(0)
	d, ok := p.finishingLine(s, opts)
	if !ok || d.Action.Action != "attack" || text(d.Action.Data["attacker_id"]) != "unit" {
		t.Fatalf("missed a funded sequence: %+v", d)
	}
	if !opts["unit"].CanConsume || s.You.Elements["光"] != 1 {
		t.Fatal("search mutated observation")
	}
	p.Reject(d)
	if _, ok := p.finishingLine(s, opts); ok {
		t.Fatal("repeated rejected payload")
	}
	p.Accept()
	s.Adventure.Node = "river"
	if _, ok := p.finishingLine(s, opts); ok {
		t.Fatal("overrode adventure behavior")
	}
}

func TestDefenseChoosesTwoSmallLoadsBeforeSpendingFour(t *testing.T) {
	s := state{Phase: "defense_window"}
	opts := map[string]game.DecisionCard{}
	for i, id := range []string{"a", "b", "large"} {
		load := 1
		if id == "large" {
			load = 4
		}
		s.You.Units[i][0] = &card{ID: id, Type: "伙伴", Gain: dawnLight(load)}
		opts[id] = game.DecisionCard{CanOverexert: true}
	}
	s.You.Strict = 1
	pay, used, ok := defensivePayment(s, opts, map[string]int{"光": 2, "无": 1}, true)
	if !ok || !slices.Equal(used, []string{"a", "b"}) || pay["光"] != 2 || pay["无"] != 1 {
		t.Fatalf("wasted load: %v %v", used, pay)
	}
}

func TestFinishingLineLeadsWithUnblockableAttack(t *testing.T) {
	e := scenario(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	own.Elements["火"] = 1
	enemy.Hero.CurrentLife = 3
	put(t, e, dawnArchmage, 0, 0, 0)
	put(t, e, "3121001", 0, 0, 0)
	p := New()
	playDawnDecision(t, e, p, 0, "attack")
	playDawnDecision(t, e, p, 0, "cast_spell")
	if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
		t.Fatal(err)
	}
	if e.State.Phase != game.PhaseGameOver || e.State.Winner != 0 {
		t.Fatal("direct attack and fireball should win together")
	}
}

func TestDefenseBudgetKeepsOffColourSourcesReady(t *testing.T) {
	s := state{Phase: "defense_window"}
	opts := map[string]game.DecisionCard{}
	for i, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "light"} {
		gain := map[string]int{"火": 1}
		if id == "light" {
			gain = dawnLight(1)
		}
		s.You.Units[i%3][i/3] = &card{ID: id, Type: "伙伴", Gain: gain}
		opts[id] = game.DecisionCard{CanOverexert: true}
	}
	if _, ids, ok := defensivePayment(s, opts, dawnLight(1), true); !ok || !slices.Equal(ids, []string{"light"}) {
		t.Fatalf("needless overexertion: %v", ids)
	}
}

func TestDreamDefenseIncludesFreezingCurrentContribution(t *testing.T) {
	e := scenario(t)
	e.State.CurrentTurn = 1
	own := e.State.Players[0]
	cold := put(t, e, dreamCold, 0, 0, 0)
	ice := put(t, e, dreamIcicle, 0, 0, 0)
	own.Skills[1] = cold
	own.Elements["水"] = 4
	own.Hero.CurrentLife = 1
	strike := put(t, e, dreamMind, 1, 0, 0)
	strike.PowerBonus = 2
	e.State.Players[1].Elements["水"] = 3
	cast := action("cast_spell", map[string]any{"instance_id": strike.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 1})
	if err := e.HandleAction(1, cast); err != nil {
		t.Fatal(err)
	}
	p, _ := NewForProfile(DreamWaterProfileID)
	d := playDawnDecision(t, e, p, 0, "defend")
	main, _ := d.Action.Data["skill_ids"].([]any)
	boost, _ := d.Action.Data["boost_ids"].([]any)
	if len(main) != 1 || main[0] != ice.InstanceID || len(boost) != 1 || boost[0] != cold.InstanceID || own.Hero.CurrentLife != 1 {
		t.Fatalf("wrong 3+5 defense: %+v", d)
	}
	if waterBoost(&card{Category: "火"}, &card{Number: dreamCold}) != 0 {
		t.Fatal("bonus applied to a non-water main")
	}
}

func TestFirePlaysRiderBeforeAttackWhenBothAffordable(t *testing.T) {
	e := scenario(t)
	own := e.State.Players[0]
	rider := dawnTestCard("1121109", 0)
	own.Hand = []*game.CardInstance{rider}
	own.Hero.IsHorizontal = true
	put(t, e, "3121001", 0, 0, 0)
	own.Elements["火"] = 4
	p := New()
	playDawnDecision(t, e, p, 0, "summon")
	d := playDawnDecision(t, e, p, 0, "resolve_action")
	chosen, _ := d.Action.Data["selected"].([]any)
	if len(chosen) != 1 || chosen[0] != "attack" {
		t.Fatalf("rider should add attack against no known defense: %+v", d)
	}
	playDawnDecision(t, e, p, 0, "cast_spell")
	if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
		t.Fatal(err)
	}
	if hp := e.State.Players[1].Hero.CurrentLife; hp != 4 {
		t.Fatalf("expected two damage, hero at %d", hp)
	}
}

func TestDawnPressesWithFundedResetAgainstPublicGuard(t *testing.T) {
	e, p := dawnScenario(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	own.Hero.IsHorizontal = true
	own.Elements["光"] = 3
	dawn := put(t, e, dawnSpell, 0, 0, 0)
	dawn.PowerBonus, dawn.IsHorizontal = 8, true
	mage := put(t, e, dawnSunwheel, 0, 0, 0)
	mage.IsHorizontal = true
	guard := put(t, e, "3121001", 1, 0, 0)
	guard.PowerBonus = 12
	enemy.Elements["火"] = 1
	playDawnDecision(t, e, p, 0, "use_ability")
	playDawnDecision(t, e, p, 0, "resolve_action")
	playDawnDecision(t, e, p, 0, "cast_spell")
}

func TestDreamDragonCanWinByDefendingMinorHit(t *testing.T) {
	e := scenario(t)
	e.State.CurrentTurn = 1
	own, enemy := e.State.Players[0], e.State.Players[1]
	own.Elements["水"] = 5
	dragon := put(t, e, dreamDragon, 0, 0, 0)
	put(t, e, dreamMirrorWall, 0, 0, 0)
	own.Skills[1] = dragon
	enemy.Hero.CurrentLife = 1
	bolt := put(t, e, "3121001", 1, 0, 0)
	enemy.Elements["火"] = 1
	cast := action("cast_spell", map[string]any{"instance_id": bolt.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 1})
	if err := e.HandleAction(1, cast); err != nil {
		t.Fatal(err)
	}
	p, _ := NewForProfile(DreamWaterProfileID)
	d := playDawnDecision(t, e, p, 0, "defend")
	if e.State.Phase != game.PhaseGameOver || e.State.Winner != 0 {
		t.Fatalf("missed dragon retaliation: %+v", d)
	}
}
