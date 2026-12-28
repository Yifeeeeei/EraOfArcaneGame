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
	put(t, e, "3321002", 0, 0, 0)
	playDawnDecision(t, e, p, 0, "summon")
	if ps.Units[0][2] != beast {
		t.Fatal("sacrificed the aura instead of the cheap bodies")
	}
	playDawnDecision(t, e, p, 0, "cast_spell")
}
func TestContenderAirConnectsSuToSparrow(t *testing.T) {
	e, p := contenderTable(t, AirAggroProfileID)
	ps, foe := e.State.Players[0], e.State.Players[1].Hero
	ps.Elements["气"] = 3
	before := foe.CurrentLife
	ps.Hand = []*game.CardInstance{dawnTestCard(suSparrow, 0), dawnTestCard(windBreath, 0), dawnTestCard("1321113", 0)}
	for _, op := range []string{"use_ability", "resolve_action", "resolve_action", "summon", "resolve_action"} {
		playDawnDecision(t, e, p, 0, op)
	}
	if foe.CurrentLife != before-3 || ps.DiscardedHandCountThisTurn != 2 {
		t.Fatal("expected one Su hit followed by two entry damage")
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
	put(t, e, corLizard, 0, 1, 0).IsHorizontal = true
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
