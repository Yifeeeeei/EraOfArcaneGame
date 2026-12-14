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

func TestAdventureFormation(t *testing.T) {
	var s state
	s.You.Units[1][1] = &card{Type: "人物"}
	s.You.Units[1][0] = &card{Number: "1221004"}
	for _, tc := range []struct {
		node string
		unit card
		row  int
	}{
		{"frost", card{Number: "1221004", Attack: -1}, 0}, // second puppet
		{"shoal", card{Number: "1021004", Attack: -1}, 0},
		{"bones", card{Number: "1621011", Gain: map[string]int{"暗": 1}}, 0},
		{"bridge", card{Number: "1621006", Attack: 1}, 0},
		{"gate", card{Number: "1621001", Gain: map[string]int{"暗": 1}}, 0},
		{"frost", card{Number: "1221103", Attack: 1}, 2},  // ranged
		{"frost", card{Number: "1221109", Attack: -1}, 2}, // stealth grants load
		{"pillars", card{Number: "1621106", Gain: map[string]int{"暗": 3}}, 2},
	} {
		p, _ := NewAdventurePolicy(tc.node)
		pos, ok := p.riverPlacement(s, &tc.unit)
		if !ok || pos.Row != tc.row || s.You.Units[pos.Col][pos.Row] != nil {
			t.Errorf("%s %s placement %v, want free row %d", tc.node, tc.unit.Number, pos, tc.row)
		}
	}
	s.You.Units[0][0], s.You.Units[2][0] = &card{}, &card{}
	p, _ := NewAdventurePolicy("bones")
	if _, ok := p.riverPlacement(s, &card{Number: "1021011", Attack: 1}); ok {
		t.Fatal("deployed melee attacker behind a full front row")
	}
	frost, _ := NewAdventurePolicy("frost")
	if _, ok := frost.riverPlacement(s, &card{Number: "1221004", Attack: -1}); ok {
		t.Fatal("wasted a frost golem behind a full front row")
	}
}

func TestAdventurePressure(t *testing.T) {
	var s state
	s.Adventure.EnemyTurn = 1
	s.You.SkillSlots = 5
	s.You.Pool = []*card{{ID: "arrow", Number: "3621004", LearnCost: map[string]int{"暗": 2}}}
	s.You.Elements = map[string]int{"暗": 2}
	bridge, _ := NewAdventurePolicy("bridge")
	opts := map[string]game.DecisionCard{"arrow": {CanLearn: true}}
	if d := bridge.riverMain(s, opts); d.Action.Action != "learn_skill" {
		t.Fatalf("missed first-turn attack setup: %+v", d)
	}

	var water state
	water.Adventure.EnemyTurn = 2
	water.You.Elements = map[string]int{"水": 2}
	water.You.Skills = []*card{{ID: "ice", Number: "3221002"}, {ID: "cold", Number: "3221003"}}
	water.Opponent.Units[1][1] = &card{ID: "hero", Type: "人物", Life: 6}
	defense := 4
	water.EnemyDefensePower = &defense
	opts = map[string]game.DecisionCard{
		"ice": {CanCast: true, Targets: []game.DecisionTarget{{
			Type: "unit", Position: game.Position{Col: 1, Row: 1},
			Power: 3, Cost: map[string]int{"水": 1},
			Impacts: []game.DecisionImpact{{InstanceID: "hero", Damage: 1}},
		}}},
		"cold": {CanAttackBoost: true, AttackBoostPower: 3, AttackBoostCost: map[string]int{"水": 1}},
	}
	shoal, _ := NewAdventurePolicy("shoal")
	if d := shoal.riverMain(water, opts); d.Action.Action != "cast_spell" || fmt.Sprint(d.Action.Data["boost_ids"]) != "[cold]" {
		t.Fatalf("failed to break visible defense on turn two: %+v", d)
	}
	defense = 2
	if d := shoal.riverMain(water, opts); d.Action.Action != "cast_spell" || d.Action.Data["boost_ids"] != nil {
		t.Fatalf("wasted second attack on an unnecessary boost: %+v", d)
	}
}

func TestAdventureAltarFinisher(t *testing.T) {
	p, _ := NewAdventurePolicy("altar")
	var s state
	s.Adventure.EnemyTurn, s.Adventure.BladeTurn = 6, true
	s.You.SkillSlots = 5
	s.You.Skills = []*card{{ID: "arrow", Number: "3621004"}, {}, {}, {}}
	s.You.Pool = []*card{{ID: "finish", Number: "3621005", LearnCost: map[string]int{"暗": 6}}}
	s.You.Elements = map[string]int{"暗": 6}
	opts := map[string]game.DecisionCard{"finish": {CanLearn: true}}
	if d := p.riverMain(s, opts); d.Action.Action != "learn_skill" || d.Action.Data["instance_id"] != "finish" {
		t.Fatalf("didn't prepare final assault during third blade: %+v", d)
	}
	s.Adventure.EnemyTurn, s.Adventure.BladeTurn = 7, false
	s.You.Skills, s.You.Pool = append(s.You.Skills, s.You.Pool...), nil
	s.Opponent.Units[1][1] = &card{ID: "hero", Type: "人物", Life: 6}
	for id, damage := range map[string]int{"arrow": 1, "finish": 3} {
		opts[id] = game.DecisionCard{CanCast: true, Targets: []game.DecisionTarget{{
			Type: "unit", Position: game.Position{Col: 1, Row: 1},
			Power: 3, Impacts: []game.DecisionImpact{{InstanceID: "hero", Damage: damage}},
		}}}
	}
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" || d.Action.Data["instance_id"] != "finish" {
		t.Fatalf("didn't launch final assault: %+v", d)
	}
}

func TestAdventureCurseReservesTerror(t *testing.T) {
	cost := map[string]int{"暗": 2}
	attack := dawnPosition{available: cost, options: map[string]game.DecisionCard{
		"terror": {CanCast: true, UseCost: cost},
	}}
	attack.You.Skills = []*card{{ID: "terror", Number: "3621105"}}
	weakened := &card{Statuses: map[string]int{game.StatusWeaken: 1}}
	attack.Opponent.Skills = []*card{weakened, {}}
	if riverCurseReady(attack, cost) {
		t.Fatal("spent Terror's last two shadow on a setup curse")
	}
	attack.available = plus(cost, cost)
	if !riverCurseReady(attack, cost) {
		t.Fatal("didn't prepare the second weakening before Terror")
	}
	attack.Opponent.Skills = append(attack.Opponent.Skills, weakened)
	if riverCurseReady(attack, cost) {
		t.Fatal("wasted a third curse after reaching Terror's limit")
	}
}

func TestAdventureDuels(t *testing.T) {
	fixture(t, 17)
	samples, _ := strconv.Atoi(os.Getenv("ARCANE_ADVENTURE_SAMPLES"))
	for _, node := range []string{"shoal", "bones", "echo", "bridge", "frost", "pillars", "gate", "altar"} {
		t.Run(node, func(t *testing.T) {
			wins, rounds := 0, 0
			stats := &adventureStats{played: map[string]int{}}
			for seed := 1; seed <= max(samples, 1); seed++ {
				e := playAdventure(t, game.AdventureConfig{Node: node}, int64(seed), stats, nil)
				if e.State.Winner == 0 {
					wins++
				}
				rounds += e.State.TurnNumber
			}
			t.Logf("%s starter wins %d/%d, mean rounds %.1f, %s", node, wins, max(samples, 1), float64(rounds)/float64(max(samples, 1)), stats)
		})
	}
}

// Exercise recommended swaps and lessons, with paired seeds on both final
// difficulties. ARCANE_ADVENTURE_SAMPLES=N repeats each matchup on seeds
// 2 through N+1. ARCANE_ADVENTURE_TRACE=<node> logs the action sequence.
func TestAdventureWithRewards(t *testing.T) {
	fixture(t, 17)
	samples, _ := strconv.Atoi(os.Getenv("ARCANE_ADVENTURE_SAMPLES"))
	type matchup struct {
		node, oath    string
		rank          int
		packs, relics []string
		hard          bool
	}
	stages := []matchup{
		{"shoal", "banner", 1, nil, nil, false},
		{"bones", "banner", 1, []string{"pursuit"}, nil, false},
		{"echo", "mercy", 1, []string{"heal"}, nil, false},
		{"bridge", "banner", 2, []string{"pursuit"}, []string{"clasp"}, false},
		{"frost", "banner", 2, []string{"pursuit", "dawn"}, []string{"clasp"}, false},
		{"pillars", "mercy", 2, []string{"heal", "star"}, []string{"flask"}, false},
		{"gate", "banner", 3, []string{"pursuit", "dawn"}, []string{"clasp", "mantle"}, false},
	}
	for _, hard := range []bool{false, true} {
		stages = append(stages,
			matchup{"altar", "banner", 3, content.Book.Oaths["banner"].Packs, []string{"clasp", "mantle"}, hard},
			matchup{"altar", "mercy", 3, content.Book.Oaths["mercy"].Packs, []string{"flask", "bell"}, hard},
			matchup{"altar", "beacon", 3, content.Book.Oaths["beacon"].Packs, []string{"flask", "shield"}, hard})
	}
	for _, stage := range stages {
		t.Run(fmt.Sprintf("%s/%s/hard=%t", stage.node, stage.oath, stage.hard), func(t *testing.T) {
			cfg := game.AdventureConfig{Node: stage.node, Hard: stage.hard, Relics: stage.relics, Aid: stage.node == "altar", Oath: stage.oath, Rank: stage.rank}
			wins, draws, rounds := 0, 0, 0
			stats := &adventureStats{played: map[string]int{}}
			for seed := 1; seed <= max(1, samples); seed++ {
				e := playAdventure(t, cfg, int64(seed+1), stats, stage.packs)
				if e.State.Winner == 0 {
					wins++
				} else if e.State.Winner < 0 {
					draws++
				}
				rounds += e.State.TurnNumber
			}
			t.Logf("%s %s hard=%t packs=%v wins %d/%d, draws %d, mean rounds %.1f, %s", stage.node, stage.oath, stage.hard, stage.packs, wins, max(samples, 1), draws, float64(rounds)/float64(max(samples, 1)), stats)
		})
	}
}

type adventureStats struct {
	played                     map[string]int
	hits, heroHits, heroDamage int
}

func (a *adventureStats) observe(ev game.GameEvent, _ int) {
	// Count actual damage events on the player's side after prevention,
	// one per affected unit. Tide is life loss and never a hit.
	if ev.Type != "damage" {
		return
	}
	target := asMap(ev.Data["target"])
	if target["owner"] != 0 {
		return
	}
	a.hits++
	if target["type"] == model.CardTypeHero {
		a.heroHits++
		a.heroDamage += number(ev.Data["amount"])
	}
}

func (a *adventureStats) String() string {
	return fmt.Sprintf("hits %d (hero %d, damage %d), actions %v", a.hits, a.heroHits, a.heroDamage, a.played)
}

func playAdventure(t *testing.T, cfg game.AdventureConfig, seed int64, stats *adventureStats, packs []string) *game.Engine {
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
	run := adventure.Run{Packs: packs, Skills: light.SkillPool}
	cfg.Lessons = run.Lessons()
	if err = light.Validate(cards.PlayableCardDB); err != nil {
		t.Fatal(err)
	}
	e := game.NewEngineWithSeed(fmt.Sprintf("river-%s-%d", cfg.Node, seed), stats.observe, seed)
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
	trace := os.Getenv("ARCANE_ADVENTURE_TRACE") == cfg.Node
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
			if trace && d.Action.Action != "consume" && d.Action.Action != "resolve_action" {
				label := d.Reason
				if pending := e.State.PendingSpell; pending != nil && pending.Skill != nil {
					label += fmt.Sprintf(" %s/%d", pending.Skill.Card.Name, pending.TotalPower)
				}
				t.Logf("trace t%d [%d/%d] p%d %s", e.State.TurnNumber, e.State.Players[0].Hero.CurrentLife, e.State.Players[1].Hero.CurrentLife, player, label)
			}
			if player == 1 && (d.Action.Action == "cast_spell" || d.Action.Action == "attack") {
				stats.played[d.Reason]++
			}
		}
	}
	t.Fatalf("unfinished encounter, seed=%d phase=%s turn=%d", seed, e.State.Phase, e.State.TurnNumber)
	return nil
}
