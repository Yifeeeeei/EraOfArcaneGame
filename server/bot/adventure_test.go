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

func TestRiverDeploysFrontLineAndProtectsBackLine(t *testing.T) {
	guard, _ := NewAdventurePolicy("frost")
	var s state
	s.You.Units[1][1] = &card{Type: "人物"}
	s.You.Units[1][0] = &card{Type: "伙伴"}
	for _, tc := range []struct {
		unit card
		row  int
	}{
		{card{Number: "1221004", Attack: -1}, 0},                              // frost golem blocks
		{card{Number: "1221009", Attack: 1, Gain: map[string]int{"水": 2}}, 0}, // melee
		{card{Number: "1221103", Attack: 1}, 2},                               // ranged
		{card{Number: "1221109", Attack: -1}, 2},                              // stealth grants load
		{card{Number: "1221007", Attack: -1, Gain: map[string]int{"水": 2}}, 2},
	} {
		pos, ok := guard.riverPlacement(s, &tc.unit)
		if !ok || pos.Row != tc.row || s.You.Units[pos.Col][pos.Row] != nil {
			t.Fatalf("%s deployed at %v, expected an empty spot in row %d", tc.unit.Number, pos, tc.row)
		}
	}
	s.You.Units[0][0], s.You.Units[2][0] = &card{}, &card{}
	if _, ok := guard.riverPlacement(s, &card{Number: "1221004", Attack: -1}); ok {
		t.Fatal("spent the blocker behind a full front row")
	}
}

func TestRiverOpeningAndBreakthrough(t *testing.T) {
	p, _ := NewAdventurePolicy("shoal")
	var s state
	s.Number, s.Adventure.EnemyTurn, s.You.SkillSlots = 1, 1, 5
	s.You.Elements = map[string]int{"水": 2}
	ice := &card{ID: "ice", Number: "3221002", LearnCost: map[string]int{"水": 2}}
	s.You.Pool = []*card{ice}
	opts := map[string]game.DecisionCard{"ice": {CanLearn: true}}
	if d := p.riverMain(s, opts); d.Action.Action != "learn_skill" || d.Action.Data["instance_id"] != "ice" {
		t.Fatalf("missed opening: %+v", d)
	}
	s.Number, s.Adventure.EnemyTurn, s.You.Pool = 2, 2, nil
	s.You.Skills = []*card{ice, {ID: "boost", Number: "3221003"}}
	s.Opponent.Units[1][1] = &card{ID: "hero", Type: "人物", Life: 5}
	opts["ice"] = game.DecisionCard{CanCast: true, Targets: []game.DecisionTarget{{
		Type: "unit", Position: game.Position{Col: 1, Row: 1}, Cost: map[string]int{"水": 1},
		Power: 3, Impacts: []game.DecisionImpact{{InstanceID: "hero", Damage: 1}},
	}}}
	opts["boost"] = game.DecisionCard{CanAttackBoost: true, AttackBoostCost: map[string]int{"水": 1}, AttackBoostPower: 3}
	visible := 5
	s.EnemyDefensePower = &visible
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" || fmt.Sprint(d.Action.Data["boost_ids"]) != "[boost]" {
		t.Fatalf("missed early boost over a ready defense: %+v", d)
	}
	visible = 2
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" || d.Action.Data["boost_ids"] != nil {
		t.Fatalf("unnecessary boost: %+v", d)
	}
}

func TestRiverCurseReservesTerrorCost(t *testing.T) {
	var d dawnPosition
	d.You.Skills = []*card{{ID: "terror", Number: "3621105"}}
	cost := map[string]int{"暗": 2}
	d.options = map[string]game.DecisionCard{"terror": {CanCast: true, UseCost: cost}}
	d.Opponent.Skills = []*card{{ID: "main"}}
	d.available = cost
	if canCurseForTerror(d, cost) {
		t.Fatal("spent last attack budget on a curse")
	}
	d.available = plus(cost, cost)
	if !canCurseForTerror(d, cost) {
		t.Fatal("skipped affordable curse + terror")
	}
	for i := 0; i < 2; i++ {
		d.Opponent.Skills = append(d.Opponent.Skills, &card{Statuses: map[string]int{game.StatusWeaken: 1}})
	}
	if canCurseForTerror(d, cost) {
		t.Fatal("Terror already has its maximum bonus")
	}
}

func TestRiverGateKeepsEnoughShadowForBlast(t *testing.T) {
	p, _ := NewAdventurePolicy("gate")
	var s state
	s.You.Skills = []*card{{ID: "blast", Number: "3621010", Sorcery: true}}
	s.You.Elements = map[string]int{"暗": 3}
	s.You.Hand = []*card{
		{ID: "knight", Number: "1621011", Type: "伙伴", Category: model.ElementShadow, MaxLife: 1, Cost: map[string]int{"暗": 1}, Gain: map[string]int{"暗": 1}},
		{ID: "slave", Number: "1621008", Type: "伙伴", Category: model.ElementShadow, MaxLife: 3, Cost: map[string]int{"暗": 1}},
	}
	opts := map[string]game.DecisionCard{
		"blast": {CanCast: true, UseCost: map[string]int{"暗": 2}},
		"slave": {CanSummon: true}, "knight": {CanSummon: true},
	}
	if d := p.riverMain(s, opts); d.Action.Action != "summon" || d.Action.Data["instance_id"] != "slave" || number(d.Action.Data["row"]) != 0 {
		t.Fatalf("did not set up a three-damage blast: %+v", d)
	}
	slave := s.You.Hand[1]
	slave.Position = &game.Position{Col: 1}
	s.You.Units[1][0], s.You.Hand, s.You.Elements["暗"] = slave, s.You.Hand[:1], 2
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" || d.Reason != "血魔爆" {
		t.Fatalf("spent remaining shadow on another summon: %+v", d)
	}
}

func TestRiverAltarUsesBladeTurnToPreparePiercingAttack(t *testing.T) {
	p, _ := NewAdventurePolicy("altar")
	var s state
	s.Adventure.EnemyTurn, s.Adventure.BladeTurn, s.You.SkillSlots = 4, true, 5
	s.You.Elements = map[string]int{"暗": 6, "光": 1}
	s.You.Pool = []*card{{ID: "burst", Number: "3621011", LearnCost: map[string]int{"暗": 6, "光": 1}}, {ID: "arrow", Number: "3621004", LearnCost: map[string]int{"暗": 2}}}
	s.You.Skills = []*card{{ID: "bolt", Number: "3621005"}}
	opts := map[string]game.DecisionCard{"arrow": {CanLearn: true}, "burst": {CanLearn: true}}
	if d := p.riverMain(s, opts); d.Action.Action != "learn_skill" || d.Action.Data["instance_id"] != "burst" {
		t.Fatalf("did not use blade turn to develop a strong attack: %+v", d)
	}
	delete(s.You.Elements, "光")
	if d := p.riverMain(s, opts); d.Action.Action != "learn_skill" || d.Action.Data["instance_id"] != "arrow" {
		t.Fatalf("did not use fallback when light unavailable: %+v", d)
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

// Two sample players build different decks from the same route. These edits
// are only test fixtures, not a server-side prescription for a pack.
var riverTestTrades = map[string][][2]string{
	"pursuit":   {{"1521001", "1521011"}, {"1521016", "1521011"}, {"3521004", "3521103"}},
	"dawn":      {{"1521010", "1521113"}, {"1521010", "1521113"}, {"2521008", "2521005"}, {"3521015", "3511010"}},
	"reinforce": {{"1521008", "1521002"}, {"1521008", "1521002"}, {"2521013", "2521110"}, {"3521013", "3521101"}},
	"march":     {{"1521003", "1521107"}, {"1521003", "1521107"}, {"3521008", "3521106"}},
	"pegasus":   {{"1521004", "1511003"}, {"1521006", "1521103"}, {"1521016", "1521102"}, {"3521011", "3521110"}},
	"cleanse":   {{"1521016", "1521106"}, {"2521003", "2521002"}, {"3521014", "3521109"}},
}

func TestAdventureWithRewards(t *testing.T) {
	fixture(t, 17)
	samples, _ := strconv.Atoi(os.Getenv("ARCANE_ADVENTURE_SAMPLES"))
	for _, stage := range []struct {
		node          string
		packs, relics []string
		hard          bool
	}{
		{"shoal", nil, nil, false},
		{"bones", []string{"pursuit"}, nil, false},
		{"echo", []string{"march"}, nil, false},
		{"bridge", []string{"pursuit"}, []string{"clasp"}, false},
		{"frost", []string{"pursuit", "dawn"}, []string{"clasp"}, false},
		{"pillars", []string{"march", "pegasus"}, []string{"flask"}, false},
		{"gate", []string{"pursuit", "dawn"}, []string{"clasp", "mantle"}, false},
		{"gate", []string{"march", "pegasus"}, []string{"flask", "shield"}, false},
		{"altar", []string{"pursuit", "dawn", "reinforce"}, []string{"clasp", "mantle"}, false},
		{"altar", []string{"march", "pegasus", "cleanse"}, []string{"flask", "shield"}, false},
		{"frost", []string{"pursuit", "dawn"}, []string{"clasp"}, true},
		{"pillars", []string{"march", "pegasus"}, []string{"flask"}, true},
		{"gate", []string{"pursuit", "dawn"}, []string{"clasp", "mantle"}, true},
		{"gate", []string{"march", "pegasus"}, []string{"flask", "shield"}, true},
		{"altar", []string{"pursuit", "dawn", "reinforce"}, []string{"clasp", "mantle"}, true},
		{"altar", []string{"march", "pegasus", "cleanse"}, []string{"flask", "shield"}, true},
	} {
		t.Run(fmt.Sprintf("%s/%v/hard=%t", stage.node, stage.packs, stage.hard), func(t *testing.T) {
			cfg := game.AdventureConfig{Node: stage.node, Hard: stage.hard, Relics: stage.relics, Aid: stage.node == "altar"}
			wins, draws, rounds := 0, 0, 0
			played := map[string]int{}
			for seed := 1; seed <= max(1, samples); seed++ {
				e := playAdventure(t, cfg, int64(seed+1), played, stage.packs)
				if e.State.Winner == 0 {
					wins++
				} else if e.State.Winner < 0 {
					draws++
				}
				rounds += e.State.TurnNumber
			}
			t.Logf("%s hard=%t packs=%v wins %d/%d, draws %d, mean rounds %.1f, actions %v", stage.node, stage.hard, stage.packs, wins, max(samples, 1), draws, float64(rounds)/float64(max(samples, 1)), played)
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
		bag := slices.Clone(content.Book.Packs[id].Cards)
		for _, trade := range riverTestTrades[id] {
			out, in := trade[0], trade[1]
			index := slices.Index(bag, in)
			if index < 0 {
				t.Fatalf("pack %s: %s unavailable", id, in)
			}
			bag = slices.Delete(bag, index, index+1)
			list := light.MainDeck
			if cards.PlayableCardDB[out].IsSkill() {
				list = light.SkillPool
			}
			at := slices.Index(list, out)
			if at < 0 {
				t.Fatalf("pack %s: %s absent", id, out)
			}
			list[at] = in
		}
	}
	slices.Sort(light.MainDeck)
	slices.Sort(light.SkillPool)
	if err = light.Validate(cards.PlayableCardDB); err != nil {
		t.Fatal(err)
	}
	e := game.NewEngineWithSeed(fmt.Sprintf("river-%s-%d", cfg.Node, seed), func(ev game.GameEvent, _ int) {
		if ev.Type == "damage" {
			target := asMap(ev.Data["target"])
			if target["owner"] == 0 && target["type"] == "人物" {
				played["人物受伤"] += number(ev.Data["amount"])
			}
		}
	}, seed)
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
			if player == 1 {
				switch d.Action.Action {
				case "cast_spell", "attack":
					played[d.Reason]++
					if e.State.TurnNumber <= 2 {
						played["前两轮攻势"]++
					}
				case "defend":
					played["防御"]++
				}
			}
		}
	}
	t.Fatalf("unfinished encounter, seed=%d phase=%s turn=%d", seed, e.State.Phase, e.State.TurnNumber)
	return nil
}
