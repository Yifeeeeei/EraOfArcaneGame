package bot

import (
	"encoding/json"
	"eraofarcane/game"
	"os"
	"testing"
)

func TestContenderDecksMatchPublishedRecipes(t *testing.T) {
	raw, err := os.ReadFile("../../web/assets/preconstructed-decks.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Revision string
		Decks    []struct{ ID, DeckCode string }
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	recipes := map[string]string{}
	for _, entry := range catalog.Decks {
		recipes[entry.ID] = entry.DeckCode
	}
	seen := map[string]bool{}
	for _, profile := range Profiles() {
		if seen[profile.ID] {
			t.Fatalf("duplicate profile %q", profile.ID)
		}
		seen[profile.ID] = true
	}
	for id, name := range map[string]string{
		AirAggroProfileID: "王权纷争/快攻气", BigEarthProfileID: "王权纷争/大哥地",
		TournamentFireProfileID: "冠军卡组/第二届巫师大会冠军-超科-原火焚天",
	} {
		profile, err := LookupProfile(id)
		if err != nil || !seen[id] || profile.DeckRevision != catalog.Revision || recipes[name] == "" || recipes[name] != profile.DeckCode || EnhancementForProfile(id) != "" {
			t.Errorf("unexpected %s recipe or bonus: %+v %v", name, profile, err)
		}
	}
}

func TestContenderCoachOpeningsAndPlanStage(t *testing.T) {
	// brahma keeps at exactly 9, storm uses the generic source test,
	// and bigearth uses the underlying corrosion policy.
	cards := func(ids ...string) state {
		var s state
		for _, id := range ids {
			s.You.Hand = append(s.You.Hand, &card{Number: id})
		}
		return s
	}
	p := Policy{profile: TournamentFireProfileID}
	if p.contenderKeep(cards("2121001", "1021001")) || !p.contenderKeep(cards("2121001", "1121006")) {
		t.Fatal("Brahma must keep at nine points")
	}
	p.profile = AirAggroProfileID
	s := cards("1321002", "1321002", "2321103")
	if p.contenderKeep(s) {
		t.Fatal("cheap cards alone are not load sources")
	}
	s.You.Hand[0] = &card{Number: "1321003", Gain: map[string]int{"气": 1}}
	if !p.contenderKeep(s) {
		t.Fatal("three cheap cards and a source should be kept")
	}
	p.profile = BigEarthProfileID
	if !p.contenderKeep(cards(corCommunion, corRoot)) {
		t.Fatal("missing corrosion opening")
	}
	s.Number = 3
	chimera := &card{Number: stormChimera}
	if stormPlan.liking(s, chimera) != 185 {
		t.Fatal("storm turn three must still use the early table")
	}
	s.Number++
	if stormPlan.liking(s, chimera) != 325 {
		t.Fatal("storm must switch tables on turn four")
	}
}

func TestContenderBrahmaLearnsToCloseDefenseGap(t *testing.T) {
	spell := &card{ID: "def", Number: "3121012", DefenseOnly: true, Power: 3, CanDefend: true}
	d := dawnPosition{options: map[string]game.DecisionCard{"def": {CanLearn: true}}}
	d.Number = 3
	d.You.Pool = []*card{spell}
	d.Opponent.Hero = &card{Category: "火"}
	baseline := brahmaPlan.learnScores(d)[spell.Number]
	d.Opponent.Skills = []*card{{AttackPower: 3}}
	if brahmaPlan.learnScores(d)[spell.Number] != baseline+120 {
		t.Fatal("missing purpose bonus")
	}
	d.Opponent.Hero.Category = "地"
	if brahmaPlan.learnScores(d)[spell.Number] != baseline {
		t.Fatal("purpose bonus must be limited to fast matchups")
	}
}

func TestContenderStormReplacesSpentSpellOnlyWithCastBudget(t *testing.T) {
	d := dawnPosition{options: map[string]game.DecisionCard{
		"next": {CanLearn: true, LearnReplacementIDs: []string{"spent"}, UseCost: map[string]int{"气": 2}},
	}}
	d.You.SkillSlots = 1
	d.You.Skills = []*card{{ID: "spent", Number: "3321002", Horizontal: true}}
	d.You.Pool = []*card{{ID: "next", Number: stormQuickBolt, LearnCost: map[string]int{"气": 2}}}
	d.available = map[string]int{"气": 3}
	var moves dawnMoves
	d.airQuickSwaps(&moves, nil)
	if len(moves) != 0 {
		t.Fatal("learn without enough air to cast")
	}
	d.available["气"]++
	d.airQuickSwaps(&moves, nil)
	if len(moves) != 1 || moves[0].move.Data["replace_id"] != "spent" {
		t.Fatalf("expected quick swap, got %+v", moves)
	}
}

func contenderTable(t *testing.T, id string) (*game.Engine, *Policy) {
	t.Helper()
	e, policies := profileFixture(t, id, ProfileID, 22)
	e.State.Phase, e.State.CurrentTurn, e.State.TurnNumber, e.State.IsFirstTurn = game.PhaseMain, 0, 3, false
	for _, ps := range e.State.Players {
		ps.Hand, ps.SkillPool = nil, nil
		clear(ps.Elements)
	}
	return e, policies[0]
}

func TestContenderAirDevoursSmallBodiesThenUsesFreeBolt(t *testing.T) {
	e, p := contenderTable(t, AirAggroProfileID)
	ps := e.State.Players[0]
	ps.Elements["气"] = 3
	beast := put(t, e, thunderBeast, 0, 0, 2)
	for col, num := range []string{"1321003", "1321102", "1321113"} {
		put(t, e, num, 0, col, 0).IsHorizontal = true
	}
	ps.Hand = []*game.CardInstance{dawnTestCard(stormChimera, 0)}
	playDawnDecision(t, e, p, 0, "summon")
	if ps.Units[0][2] != beast {
		t.Fatal("sacrificed the aura instead of the cheap bodies")
	}
	// The planner can prefer attacking first if Thunder Beast already
	// gives a ready spell +1. Check a fresh spell on the resulting board.
	put(t, e, "3321002", 0, 0, 0)
	ps.Hero.IsHorizontal, beast.IsHorizontal = true, true
	clear(ps.Elements)
	playDawnDecision(t, e, p, 0, "cast_spell")
}

func TestContenderAirConnectsSuToSparrow(t *testing.T) {
	e, p := contenderTable(t, AirAggroProfileID)
	ps, foe := e.State.Players[0], e.State.Players[1].Hero
	ps.Elements["气"] = 3
	foe.CurrentLife = 3
	before := foe.CurrentLife
	ps.Hand = []*game.CardInstance{dawnTestCard(suSparrow, 0), dawnTestCard(windBreath, 0), dawnTestCard("1321113", 0)}
	for _, op := range []string{"use_ability", "resolve_action", "resolve_action", "summon", "resolve_action"} {
		playDawnDecision(t, e, p, 0, op)
	}
	if foe.CurrentLife != before-3 || ps.DiscardedHandCountThisTurn != 2 {
		t.Fatal("expected one Su hit followed by two entry damage")
	}
}

func TestContenderEarthKeepsResonanceWhenReplacingGrowth(t *testing.T) {
	resonance := &card{ID: "spent", Number: "3421013", Horizontal: true, PrintedAttack: 1, Power: 5}
	growth := &card{ID: "growth", Number: corGrowth, Sorcery: true}
	shaker := &card{ID: "shaker", Number: corShaker}
	d := corrosionPosition{bigEarth: true, preparing: true, strongest: 4}
	d.economy.Committed = true
	d.Number = 6
	d.You.SkillSlots = 2
	d.You.Skills = []*card{resonance, growth}
	d.You.Pool = []*card{shaker}
	d.options = map[string]game.DecisionCard{
		shaker.ID: {CanLearn: true, LearnReplacementIDs: []string{resonance.ID, growth.ID}},
	}
	var moves dawnMoves
	d.developEarth(&moves, nil)
	if len(moves) != 1 || moves[0].move.Data["replace_id"] != growth.ID {
		t.Fatalf("expected to replace growth, got %+v", moves)
	}
}

func TestContenderEarthUsesDiscountAndRefreshesLargestBody(t *testing.T) {
	e, p := contenderTable(t, BigEarthProfileID)
	ps := e.State.Players[0]
	ps.Hero.IsHorizontal = true
	ps.Elements["地"] = 4
	rock := dawnTestCard("1421005", 0)
	ps.Hand = []*game.CardInstance{rock, dawnTestCard(corRoot, 0)}
	playDawnDecision(t, e, p, 0, "summon")
	if rock.Position == nil || ps.Elements["地"] != 0 {
		t.Fatal("missed four-earth opening")
	}
	if rock.Position.Row != 0 || rock.Position.Col != 1 {
		t.Fatal("a sturdy partner should protect the center")
	}
	put(t, e, corLizard, 0, 0, 2).IsHorizontal = true
	rock.IsHorizontal = true
	ps.Elements["地"] = 1
	ps.Hand = []*game.CardInstance{dawnTestCard("2421002", 0), dawnTestCard(corGardener, 0)}
	playDawnDecision(t, e, p, 0, "use_item")
	playDawnDecision(t, e, p, 0, "resolve_action")
	if rock.IsHorizontal {
		t.Fatal("did not reset the highest load")
	}
}

func TestContenderFireCommitsToVolleyAfterUltimate(t *testing.T) {
	e, p := contenderTable(t, TournamentFireProfileID)
	ps := e.State.Players[0]
	ps.Elements["火"] = 6
	ps.Deck = []*game.CardInstance{dawnTestCard("1011002", 0), dawnTestCard("1111001", 0)}
	put(t, e, fireBall, 0, 0, 0)
	ps.Skills[1] = dawnTestCard("3121002", 0)
	ps.Skills[1].IsHorizontal = false
	ps.Skills[2] = dawnTestCard(firePassion, 0)
	ps.Skills[2].IsHorizontal = false
	ps.SkillPool = []*game.CardInstance{dawnTestCard(primalFlame, 0)}
	playDawnDecision(t, e, p, 0, "use_ability")
	if ps.Hero.Statuses["梵天火焰命中"] == 0 {
		t.Fatal("did not arm fire hit bonus")
	}
	playDawnDecision(t, e, p, 0, "cast_spell")
	if ps.Skills[2].Statuses[game.StatusAbilityDuration] == 0 {
		t.Fatal("did not arm fire draw before attacks")
	}
	playDawnDecision(t, e, p, 0, "cast_spell")
	if e.State.Phase == game.PhaseDefenseWindow {
		if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
			t.Fatal(err)
		}
	}
	playDawnDecision(t, e, p, 0, "cast_spell")
}

func TestContenderFireTransfersSpentPrimalToFireball(t *testing.T) {
	e, p := contenderTable(t, TournamentFireProfileID)
	ps := e.State.Players[0]
	ps.Elements["火"] = 6
	ball := put(t, e, fireBall, 0, 0, 0)
	flame := dawnTestCard(primalFlame, 0)
	flame.AttackBonus, flame.PowerBonus, flame.IsHorizontal = 1, 2, true
	ps.Skills[1] = flame
	ps.Hand = []*game.CardInstance{dawnTestCard(offeringTorch, 0)}
	for _, op := range []string{"use_item", "resolve_action", "resolve_action"} {
		playDawnDecision(t, e, p, 0, op)
	}
	if ball.AttackBonus != 3 || ball.PowerBonus != 8 {
		t.Fatalf("torch failed to transfer growth: %+v", ball)
	}
}

func TestContenderPrimalCannotTakeBoostsInDefense(t *testing.T) {
	e, p := contenderTable(t, TournamentFireProfileID)
	ps := e.State.Players[0]
	ps.Elements["火"] = 5
	ps.Hero.CurrentLife = 1
	put(t, e, primalFlame, 0, 0, 0)
	ps.Skills[1] = dawnTestCard(fireBall, 0)
	ps.Skills[1].IsHorizontal = false
	incomingHeroSpell(t, e, fireBall)
	e.State.PendingSpell.TotalPower = 8
	playDawnDecision(t, e, p, 0, "no_defend")
}
