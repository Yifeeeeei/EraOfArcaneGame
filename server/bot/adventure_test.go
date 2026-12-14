package bot

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"

	"eraofarcane/adventure"
	"eraofarcane/adventure/content"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
)

func TestAdventureProfiles(t *testing.T) {
	fixture(t, 17)
	if len(riverEncounters) != len(content.Book.Nodes) {
		t.Fatal("missing adventure controller")
	}
	for node, meta := range content.Book.Nodes {
		profile, err := AdventureProfile(node)
		if err != nil {
			t.Fatal(err)
		}
		d, err := model.ParseDeckCode(profile.DeckCode)
		if err != nil {
			t.Fatal(err)
		}
		if err = d.Validate(cards.PlayableCardDB); err != nil {
			t.Errorf("%s: %v", node, err)
		}
		if profile.Name != meta.Enemy || cards.PlayableCardDB[d.HeroID].Category != meta.Element {
			t.Errorf("encounter %s disagrees with map", node)
		}
		for _, id := range []string{node, profile.ID} {
			if _, err := LookupProfile(id); err == nil {
				t.Errorf("adventure profile %q visible in lobby", id)
			}
			if _, err := NewForProfile(id); err == nil {
				t.Errorf("duel controller accepted %q", id)
			}
		}
	}
	for _, node := range []string{"", "adventure-altar", "other", ProfileID} {
		if _, err := AdventureProfile(node); err == nil {
			t.Errorf("accepted invalid encounter %q", node)
		}
		if _, err := NewAdventurePolicy(node); err == nil {
			t.Errorf("accepted invalid controller %q", node)
		}
	}
}

func TestAdventureBladeAndRejectedActions(t *testing.T) {
	p, err := NewAdventurePolicy("altar")
	if err != nil {
		t.Fatal(err)
	}
	var s state
	s.You.Skills = []*card{{ID: "arrow", Number: "3621004"}}
	s.Opponent.Units[1][1] = &card{ID: "hero", Type: "人物", Life: 1}
	opts := map[string]game.DecisionCard{
		"arrow": {CanCast: true, Targets: []game.DecisionTarget{{
			Type: "unit", Position: game.Position{Col: 1, Row: 1},
			Power: 3, Impacts: []game.DecisionImpact{{InstanceID: "hero", Damage: 1}},
		}}},
	}
	s.Adventure.BladeTurn = true
	if d := p.riverMain(s, opts); d.Action.Action != "end_turn" {
		t.Fatalf("extra attack on blade turn: %+v", d)
	}
	s.Adventure.BladeTurn = false
	d := p.riverMain(s, opts)
	if d.Action.Action != "cast_spell" {
		t.Fatalf("missed lethal attack: %+v", d)
	}
	p.Reject(d)
	if retry := p.riverMain(s, opts); retry.Action.Action != "end_turn" {
		t.Fatalf("repeated rejected payload: %+v", retry)
	}
	p.Accept()
	if retry := p.riverMain(s, opts); retry.Action.Action != "cast_spell" {
		t.Fatal("did not release rejection after successful action")
	}
}

func TestAdventureTactics(t *testing.T) {
	var s state
	keeper, _ := NewAdventurePolicy("gate")
	fodder := &card{Number: "1621008", Category: model.ElementShadow, Life: 3}
	if pos, ok := keeper.riverPlacement(s, fodder); !ok || pos.Row != 0 {
		t.Fatalf("gate fodder is not in the front: %v", pos)
	}
	s.Pending = &pending{Type: "blood_demon_blast"}
	if keeper.riverChoice(s, fodder, 0) <= keeper.riverChoice(s, &card{Number: "1621006", Life: 3, Attack: 1}, 0) {
		t.Fatal("sacrificed a growing attacker before an expendable body")
	}
	scribe, _ := NewAdventurePolicy("echo")
	s.Pending = &pending{Type: "weakening_curse"}
	cursed := &card{Power: 7, Statuses: map[string]int{game.StatusWeaken: 2}}
	if scribe.riverChoice(s, &card{Power: 4}, 0) <= scribe.riverChoice(s, cursed, 0) {
		t.Fatal("stacked curse instead of spreading it for Terror")
	}
	s.Adventure.EnemyTurn = 3
	normal := scribe.riverSkillLimit(s)
	s.Adventure.Hard = true
	if scribe.riverSkillLimit(s) <= normal {
		t.Fatal("hard encounter did not accelerate its opening")
	}
}

func TestAdventureDuels(t *testing.T) {
	fixture(t, 17)
	samples, _ := strconv.Atoi(os.Getenv("ARCANE_ADVENTURE_SAMPLES"))
	for _, node := range []string{"shoal", "bones", "echo", "bridge", "frost", "pillars", "gate", "altar"} {
		t.Run(node, func(t *testing.T) {
			wins, rounds := 0, 0
			played := map[string]int{}
			for seed := 1; seed <= max(samples, 1); seed++ {
				e := playAdventure(t, game.AdventureConfig{Node: node}, int64(seed), played, nil)
				if e.State.Winner == 0 {
					wins++
				}
				rounds += e.State.TurnNumber
			}
			t.Logf("%s starter wins %d/%d, mean rounds %.1f, attacks %v", node, wins, max(samples, 1), float64(rounds)/float64(max(samples, 1)), played)
		})
	}
}

// Exercise the actual recommended swaps on a legal first-run route. The
// post-bridge encounters must still work after acquiring a legendary skill.
func TestAdventureWithRewards(t *testing.T) {
	fixture(t, 17)
	samples, _ := strconv.Atoi(os.Getenv("ARCANE_ADVENTURE_SAMPLES"))
	for _, stage := range []struct {
		node          string
		packs, relics []string
		hard          bool
	}{
		{"bridge", []string{"pursuit"}, []string{"clasp"}, false},
		{"frost", []string{"pursuit", "dawn"}, []string{"clasp"}, false},
		{"gate", []string{"pursuit", "dawn"}, []string{"clasp", "mantle"}, false},
		{"altar", []string{"pursuit", "dawn", "reinforce"}, []string{"clasp", "mantle"}, false},
		{"altar", []string{"march", "pegasus", "cleanse"}, []string{"flask", "shield"}, true},
	} {
		t.Run(stage.node, func(t *testing.T) {
			cfg := game.AdventureConfig{Node: stage.node, Hard: stage.hard, Relics: stage.relics, Aid: stage.node == "altar"}
			wins, rounds := 0, 0
			for seed := 1; seed <= max(1, samples); seed++ {
				e := playAdventure(t, cfg, int64(seed+1), map[string]int{}, stage.packs)
				if e.State.Winner == 0 {
					wins++
				}
				rounds += e.State.TurnNumber
			}
			t.Logf("%s hard=%t packs=%v wins %d/%d, mean rounds %.1f", stage.node, stage.hard, stage.packs, wins, max(samples, 1), float64(rounds)/float64(max(samples, 1)))
		})
	}
}

func playAdventure(t *testing.T, cfg game.AdventureConfig, seed int64, played map[string]int, packs []string) *game.Engine {
	t.Helper()
	profile, err := AdventureProfile(cfg.Node)
	if err != nil {
		t.Fatal(err)
	}
	enemy, err := model.ParseDeckCode(profile.DeckCode)
	if err != nil {
		t.Fatal(err)
	}
	light, err := model.ParseDeckCode(adventure.Starter)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range packs {
		pack := content.Book.Packs[id]
		for i, out := range pack.Out {
			list := light.MainDeck
			if cards.PlayableCardDB[out].IsSkill() {
				list = light.SkillPool
			}
			at := slices.Index(list, out)
			if at < 0 {
				t.Fatalf("pack %s: %s absent", id, out)
			}
			list[at] = pack.Cards[i]
		}
	}
	slices.Sort(light.MainDeck)
	slices.Sort(light.SkillPool)
	if err = light.Validate(cards.PlayableCardDB); err != nil {
		t.Fatal(err)
	}
	e := game.NewEngineWithSeed(fmt.Sprintf("river-%s-%d", cfg.Node, seed), nil, seed)
	if err = e.SetupAdventureGame([2]game.MatchSeat{{Deck: light, Name: "蕾曦娅"}, {Deck: enemy, Name: profile.Name, IsBot: true}}, int(seed%2), cfg); err != nil {
		t.Fatal(err)
	}
	if e.State.Players[1].Hero.Card.Name != profile.Name {
		t.Fatal("wrong adventure hero")
	}
	ai, err := NewAdventurePolicy(cfg.Node)
	if err != nil {
		t.Fatal(err)
	}
	starter, err := NewForProfile(DawnProfileID)
	if err != nil {
		t.Fatal(err)
	}
	policies := [2]*Policy{starter, ai}
	rejected := 0
	for step := 0; step < 1500; step++ {
		if e.State.Phase == game.PhaseGameOver {
			return e
		}
		player := 0
		if e.State.Phase == game.PhaseMulligan {
			if e.State.MulliganDone[0] {
				player = 1
			}
		} else {
			player = e.GetStateForPlayer(0)["decision_player"].(int)
		}
		d := next(t, e, policies[player], player)
		if player == 0 && cfg.Aid && d.Action.Action == "end_turn" {
			info := asMap(e.GetStateForPlayer(0)["adventure"])
			if info["can_aid"] == true && info["aid_enabled"] != true && number(info["warning"]) >= 7 {
				d.Action.Action = "adventure_aid"
				d.Action.Data = map[string]any{"enabled": true}
			}
		}
		if e.State.TurnNumber > 30 {
			t.Fatalf("excessive duel length")
		}
		if d.Action.Action == "surrender" {
			t.Fatalf("unexpected surrender, seed=%d player=%d step=%d", seed, player, step)
		}
		if _, executed, err := e.HandleActionWithRevision(player, d.Action); err != nil || !executed {
			policies[player].Reject(d)
			rejected++
			t.Logf("seed=%d step=%d player=%d turn=%d %s: %v", seed, step, player, e.State.TurnNumber, Fingerprint(d.Action), err)
			if player == 1 || rejected > 5 {
				t.Fatal("too many rejections")
			}
		} else {
			policies[player].Accept()
			if player == 1 && d.Action.Action == "cast_spell" {
				played[d.Reason]++
			}
		}
	}
	t.Fatalf("unfinished encounter, seed=%d phase=%s turn=%d", seed, e.State.Phase, e.State.TurnNumber)
	return nil
}
