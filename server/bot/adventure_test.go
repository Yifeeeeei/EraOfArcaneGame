package bot

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"testing"

	"eraofarcane/adventure/content"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
)

func TestAdventureProfiles(t *testing.T) {
	fixture(t, 17)
	if len(content.Book.Foes) != len(content.Book.Nodes) {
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
		foe := content.Book.Foes[node]
		if foe.Strategy == "" || foe.Threat == "" || len(foe.Cards) < 2 || len(foe.Cards) > 3 {
			t.Errorf("%s missing encounter strategy or preview cards", node)
		}
		for _, key := range foe.Cards {
			if !slices.Contains(d.MainDeck, key) && !slices.Contains(d.SkillPool, key) {
				t.Errorf("%s preview %s is not in encounter deck", node, key)
			}
		}
		if profile.Name != meta.Enemy || cards.PlayableCardDB[d.HeroID].Category != meta.Element {
			t.Errorf("encounter %s disagrees with map", node)
		}

	}
	for _, node := range []string{"", "adventure-altar", "other", "royal-fire-aggro-v1"} {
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
	ice := &card{ID: "ice", Number: "3221002", CanBeBoosted: true, LearnCost: map[string]int{"水": 2}}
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
	ice.CanBeBoosted = false
	if d := p.riverMain(s, opts); d.Action.Data["boost_ids"] != nil {
		t.Fatalf("boosted a prohibited spell: %+v", d)
	}
	ice.CanBeBoosted = true
	visible = 2
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" || d.Action.Data["boost_ids"] != nil {
		t.Fatalf("unnecessary boost: %+v", d)
	}
}

func TestRiverCurseReservesTerrorCost(t *testing.T) {
	var d combatPosition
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
		"blast": {UseCost: map[string]int{"暗": 2}},
		"slave": {CanSummon: true}, "knight": {CanSummon: true},
	}
	if d := p.riverMain(s, opts); d.Action.Action != "summon" || d.Action.Data["instance_id"] != "slave" || number(d.Action.Data["row"]) != 0 {
		t.Fatalf("did not set up a three-damage blast: %+v", d)
	}
	slave := s.You.Hand[1]
	slave.Position = &game.Position{Col: 1}
	s.You.Units[1][0], s.You.Hand, s.You.Elements["暗"] = slave, s.You.Hand[:1], 2
	slave.Horizontal = true
	if hasOffering(s) {
		t.Fatal("a just-summoned horizontal companion cannot pay for Blood Demon Blast")
	}
	slave.Horizontal = false
	opts["blast"] = game.DecisionCard{CanCast: true, UseCost: map[string]int{"暗": 2}}
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" || d.Reason != "血魔爆" {
		t.Fatalf("spent remaining shadow on another summon: %+v", d)
	}
	s.You.Elements["暗"] = 1
	s.You.Hand = nil
	opts[slave.ID] = game.DecisionCard{CanConsume: true, ConsumeGain: map[string]int{"暗": 1}}
	if d := p.riverMain(s, opts); d.Action.Action != "end_turn" {
		t.Fatalf("must not tap the only offering to fund its own sacrifice: %+v", d)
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

func TestAdventureRiderReservesAttackAndLethal(t *testing.T) {
	p, _ := NewAdventurePolicy("c_stairs")
	var s state
	s.You.Skills = []*card{{ID: "burn", Number: "3121002"}}
	s.You.Hand = []*card{{ID: "rider", Number: "1121109", Cost: map[string]int{"火": 3}}}
	s.Opponent.Units[1][1] = &card{ID: "hero", Type: "人物", Life: 4}
	opts := map[string]game.DecisionCard{
		"rider": {CanSummon: true},
		"burn": {CanCast: true, Targets: []game.DecisionTarget{{
			Type: "unit", Power: 4, Cost: map[string]int{"火": 2},
			Impacts: []game.DecisionImpact{{InstanceID: "hero", Damage: 2}},
		}}},
	}
	s.You.Elements = map[string]int{"火": 5}
	if d := p.riverMain(s, opts); d.Action.Action != "summon" {
		t.Fatalf("missed rider + spell: %+v", d)
	}
	s.You.Elements["火"] = 4
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" {
		t.Fatalf("spent final attack budget on rider: %+v", d)
	}
	s.You.Elements["火"], s.Opponent.Units[1][1].Life = 5, 2
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" {
		t.Fatalf("delayed lethal for rider: %+v", d)
	}
}

func TestAdventureFollowUps(t *testing.T) {
	for _, tc := range []struct {
		node, setup, spell, element string
		sorcery                     bool
	}{
		{"c_throne", "3121008", "3121003", model.ElementFire, true},
		{"c_armory", "1421001", "3421110", model.ElementEarth, false},
		{"c_bell", "1321107", "3321109", model.ElementAir, false},
	} {
		t.Run(tc.node, func(t *testing.T) {
			p, err := NewAdventurePolicy(tc.node)
			if err != nil {
				t.Fatal(err)
			}
			var s state
			spell := &card{ID: "spell", Number: tc.spell}
			cost := map[string]int{tc.element: 2}
			setup := &card{ID: "setup", Number: tc.setup, Cost: cost, Sorcery: tc.sorcery}
			s.You.Skills = []*card{spell}
			if tc.sorcery {
				s.You.Skills = append(s.You.Skills, setup)
			} else {
				s.You.Hand = []*card{setup}
			}
			s.Opponent.Units[1][1] = &card{ID: "hero", Type: "人物", Life: 5}
			opts := map[string]game.DecisionCard{
				"setup": {CanSummon: !tc.sorcery, CanCast: tc.sorcery, UseCost: cost},
				"spell": {CanCast: true, Targets: []game.DecisionTarget{{Type: "unit", Power: 4, Cost: cost, Impacts: []game.DecisionImpact{{InstanceID: "hero", Damage: 1}}}}},
			}
			s.You.Elements = map[string]int{tc.element: 4}
			if d := p.riverMain(s, opts); d.Action.Data["instance_id"] != "setup" {
				t.Fatalf("missed affordable setup: %+v", d)
			}
			s.You.Elements[tc.element] = 3
			if d := p.riverMain(s, opts); d.Action.Data["instance_id"] != "spell" {
				t.Fatalf("setup left no attack budget: %+v", d)
			}
		})
	}
}

func TestAdventureAltarTempersPiercingSpell(t *testing.T) {
	p, _ := NewAdventurePolicy("altar")
	var s state
	s.Adventure.BladeTurn = true
	s.You.Skills = []*card{{ID: "arrow", Number: "3621004"}, {ID: "temper", Number: "3021012", Sorcery: true}}
	opts := map[string]game.DecisionCard{"temper": {CanCast: true}}
	if d := p.riverMain(s, opts); d.Action.Action != "cast_spell" || d.Action.Data["instance_id"] != "temper" {
		t.Fatalf("missed preparation on blade turn: %+v", d)
	}
	s.Pending = &pending{Type: "permanent_skill_buff_target"}
	if p.riverChoice(s, s.You.Skills[0], 0) <= p.riverChoice(s, &card{Number: "3621005", AttackPower: 7}, 0) {
		t.Fatal("missed piercing target")
	}
	s.Pending.Type = "permanent_skill_buff_mode"
	defense := 7
	s.EnemyDefensePower = &defense
	prefersAttack := func() bool { return p.riverChoice(s, &card{ID: "attack"}, 0) > p.riverChoice(s, &card{ID: "power"}, 0) }
	if !prefersAttack() {
		t.Fatal("did not increase attack against low defense")
	}
	defense = 8
	if prefersAttack() {
		t.Fatal("did not increase power against high defense")
	}
}

func TestAdventureFeastAvoidsSuicideAndPaysDevour(t *testing.T) {
	p, _ := NewAdventurePolicy("m_feast")
	var s state
	s.You.Hero = &card{ID: "self", Life: 1}
	s.You.Skills = []*card{{ID: "slash", Number: "3621103"}}
	s.You.Hand = []*card{{ID: "demon", Number: "1621003", Attack: 1}}
	s.Opponent.Units[1][1] = &card{ID: "hero", Type: "人物", Life: 1}
	for col := 0; col < 3; col++ {
		s.You.Units[col][0] = &card{ID: fmt.Sprint(col), Type: "伙伴", Life: 2, Position: &game.Position{Col: col}}
	}
	opts := map[string]game.DecisionCard{
		"demon": {CanSummon: true, DevourCandidates: []string{"1"}},
		"slash": {CanCast: true, Targets: []game.DecisionTarget{{
			Type: "unit", Power: 6, Impacts: []game.DecisionImpact{{InstanceID: "hero", Damage: 2}},
		}}},
	}
	if d := p.riverMain(s, opts); d.Action.Action != "end_turn" {
		t.Fatalf("offered lethal self-damage or unpaid devour: %+v", d)
	}
	s.You.Units[1][0].Life = 3
	d := p.riverMain(s, opts)
	if d.Action.Action != "summon" || fmt.Sprint(d.Action.Data["devour_ids"]) != "[1]" || number(d.Action.Data["col"]) != 1 || number(d.Action.Data["row"]) != 0 {
		t.Fatalf("did not take the devoured unit's position: %+v", d)
	}
}

func TestAdventureBurnAvoidsAllies(t *testing.T) {
	p, _ := NewAdventurePolicy("c_kiln")
	var s state
	s.Pending = &pending{ID: 17, Type: "arsonist_burn", Max: 1, Candidates: []map[string]any{{"instance_id": "ally"}}}
	s.You.Units[0][0] = &card{ID: "ally", Type: "伙伴", Life: 1}
	if d := p.choose(s, nil); fmt.Sprint(d.Action.Data["selected"]) != "[]" {
		t.Fatalf("burned an ally: %+v", d)
	}
	s.Opponent.Units[1][1] = &card{ID: "foe", Type: "人物", Life: 3}
	s.Pending.Candidates = append(s.Pending.Candidates, map[string]any{"instance_id": "foe"})
	if d := p.choose(s, nil); fmt.Sprint(d.Action.Data["selected"]) != "[foe]" {
		t.Fatalf("skipped free burn: %+v", d)
	}
}

func TestAdventureStarterLearnsSkills(t *testing.T) {
	fixture(t, 17)
	for _, node := range []string{"shoal", "c_gate"} {
		played := map[string]int{}
		playAdventure(t, game.AdventureConfig{Node: node}, 1, played, nil)
		if played["玩家学技"] == 0 {
			t.Errorf("%s starter never learned a skill", node)
		}
	}
}

func TestAdventureDuels(t *testing.T) {
	fixture(t, 17)
	samples, _ := strconv.Atoi(os.Getenv("ARCANE_ADVENTURE_SAMPLES"))
	for _, node := range slices.Sorted(maps.Keys(content.Book.Nodes)) {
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

// Sample players build different decks over each journey. These edits
// are only test fixtures, not a server-side prescription for a pack.
var adventureTestTrades = map[string][][2]string{
	"pursuit":   {{"1521001", "1521011"}, {"1521016", "2021012"}, {"3521004", "3521103"}},
	"dawn":      {{"1521010", "1521113"}, {"1521010", "1521104"}, {"2521008", "2521005"}, {"3521015", "3511010"}},
	"reinforce": {{"1521008", "1521002"}, {"1521008", "1521101"}, {"2521013", "2521110"}, {"3521013", "3521101"}},
	"march":     {{"1521003", "1521107"}, {"1521003", "1521114"}, {"3521008", "3521106"}},
	"pegasus":   {{"1521004", "1511003"}, {"1521006", "1521103"}, {"1521016", "1521102"}, {"3521011", "3521110"}},
	"cleanse":   {{"1521016", "1521106"}, {"2521003", "2521002"}, {"3521014", "3521109"}},
	"c_forge":   {{"1121010", "1121104"}, {"1121010", "2121010"}, {"3121014", "3121107"}},
	"c_sun":     {{"1121003", "1111003"}, {"2121009", "2121111"}, {"3121013", "3111102"}},
	"c_march":   {{"1121003", "1121115"}, {"2121009", "2121107"}, {"3121009", "3121111"}},
	"m_tomb":    {{"1621004", "1621016"}, {"1621004", "1621112"}, {"3621008", "3621007"}},
	"m_wing":    {{"1621004", "1621102"}, {"3621008", "3621103"}},
	"m_vine":    {{"1621002", "1611103"}, {"1621002", "1611102"}, {"3621013", "3621102"}},
	"m_curse":   {{"1621014", "1621013"}, {"3621003", "3621009"}, {"3621001", "3621105"}},
	"m_spirit":  {{"1621014", "1621112"}, {"1621014", "1621113"}, {"3621003", "3621109"}},
}

func TestAdventureWithRewards(t *testing.T) {
	fixture(t, 17)
	samples, _ := strconv.Atoi(os.Getenv("ARCANE_ADVENTURE_SAMPLES"))
	firstSeed, err := strconv.ParseInt(os.Getenv("ARCANE_ADVENTURE_FIRST_SEED"), 10, 64)
	if err != nil {
		firstSeed = 2 // retain the deterministic smoke-test seed
	}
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
		{"c_armory", []string{"c_forge"}, nil, false},
		{"c_canal", []string{"c_forge"}, nil, false},
		{"c_bell", []string{"c_forge"}, []string{"c_key"}, false},
		{"c_cellar", []string{"c_forge", "c_sun"}, []string{"c_key"}, false},
		{"c_kiln", []string{"c_forge", "c_sun"}, []string{"c_coal"}, false},
		{"c_stairs", []string{"c_forge", "c_sun"}, []string{"c_key", "c_plate"}, false},
		{"c_throne", []string{"c_forge", "c_sun", "c_march"}, []string{"c_key", "c_plate"}, false},
		{"c_throne", []string{"c_forge", "c_sun", "c_march"}, []string{"c_coal", "c_stamp"}, false},
		{"c_throne", []string{"c_forge", "c_sun", "c_march"}, []string{"c_key", "c_plate"}, true},
		{"c_throne", []string{"c_forge", "c_sun", "c_march"}, []string{"c_coal", "c_stamp"}, true},
		{"m_pool", []string{"m_tomb"}, nil, false},
		{"m_crypt", []string{"m_wing"}, nil, false},
		{"m_feast", []string{"m_tomb"}, []string{"m_bone"}, false},
		{"m_mirror", []string{"m_tomb", "m_vine"}, []string{"m_bone"}, false},
		{"m_pines", []string{"m_wing", "m_vine"}, []string{"m_lace"}, false},
		{"m_pines", []string{"m_tomb", "m_vine"}, []string{"m_bone"}, false},
		{"m_grave", []string{"m_tomb", "m_vine"}, []string{"m_bone", "m_wax"}, false},
		{"m_cup", []string{"m_tomb", "m_vine", "m_curse"}, []string{"m_bone", "m_wax"}, false},
		{"m_cup", []string{"m_wing", "m_vine", "m_spirit"}, []string{"m_lace", "m_glass"}, false},
		{"m_cup", []string{"m_tomb", "m_vine", "m_curse"}, []string{"m_bone", "m_wax"}, true},
		{"m_cup", []string{"m_wing", "m_vine", "m_spirit"}, []string{"m_lace", "m_glass"}, true},
	} {
		for _, cfg := range adventurePaths(stage.node, stage.hard, stage.relics) {
			t.Run(fmt.Sprintf("%s/%v/%v/hard=%t/%v", stage.node, stage.packs, cfg.Relics, stage.hard, cfg.Route), func(t *testing.T) {
				wins, draws, rounds := 0, 0, 0
				played := map[string]int{}
				for i := 0; i < max(1, samples); i++ {
					e := playAdventure(t, cfg, firstSeed+int64(i), played, stage.packs)
					if e.State.Winner == 0 {
						wins++
					} else if e.State.Winner < 0 {
						draws++
					}
					rounds += e.State.TurnNumber
				}
				if cfg.Aid && stage.node != "altar" && played["旅程行动"] == 0 {
					t.Fatal("boss encounter never offered its journey power")
				}
				t.Logf("%s hard=%t route=%v packs=%v relics=%v boss wins %d/%d, draws %d, mean rounds %.2f, actions %v", stage.node, stage.hard, cfg.Route, stage.packs, cfg.Relics, max(samples, 1)-wins-draws, max(samples, 1), draws, float64(rounds)/float64(max(samples, 1)), played)
			})
		}
	}

}

// Keep the same draws and deck across a route comparison. Extra stops in
// the banquet grant actual additional relics before applying the boss marks.
func adventurePaths(node string, hard bool, relics []string) []game.AdventureConfig {
	cfg := game.AdventureConfig{Node: node, Hard: hard, Relics: relics, Aid: node == "altar" || node == "c_throne" || node == "m_cup"}
	switch node {
	case "c_throne":
		cfg.Route = []string{"c_gate", "c_canal", "c_cellar", "c_bell", "c_stairs"}
		kiln := cfg
		kiln.Route = []string{"c_gate", "c_kiln", "c_cellar", "c_bell", "c_stairs"}
		return []game.AdventureConfig{cfg, kiln}
	case "m_cup":
		cfg.Route = []string{"m_rose", "m_pool", "m_feast", "m_mirror", "m_grave"}
		direct, long := cfg, cfg
		direct.Route = []string{"m_rose", "m_pool", "m_feast", "m_grave"}
		direct.Relics = relics[:1]
		long.Route = []string{"m_rose", "m_pool", "m_feast", "m_mirror", "m_pines", "m_grave"}
		extra := "m_quill"
		if slices.Contains(relics, "m_glass") {
			extra = "m_petal"
		}
		long.Relics = append(slices.Clone(relics), extra)
		return []game.AdventureConfig{cfg, direct, long}
	}
	return []game.AdventureConfig{cfg}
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
	journey := content.ByNode(cfg.Node).Journey
	cfg.Variant = journey.Variant
	deck, err := model.ParseDeckCode(journey.Starter)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range packs {
		// Use the first legal four main cards and two skills as a fixed draw.
		bag := slices.Clone(content.Book.Packs[id].Cards[:6])
		for _, trade := range adventureTestTrades[id] {
			out, in := trade[0], trade[1]
			index := slices.Index(bag, in)
			if index < 0 {
				t.Fatalf("pack %s: %s unavailable", id, in)
			}
			bag = slices.Delete(bag, index, index+1)
			list := deck.MainDeck
			if cards.PlayableCardDB[out].IsSkill() {
				list = deck.SkillPool
			}
			at := slices.Index(list, out)
			if at < 0 {
				t.Fatalf("pack %s: %s absent", id, out)
			}
			list[at] = in
		}
	}
	slices.Sort(deck.MainDeck)
	slices.Sort(deck.SkillPool)
	if err = deck.Validate(cards.PlayableCardDB); err != nil {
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
	if err = e.SetupAdventureGame([2]game.MatchSeat{{Deck: deck, Name: journey.HeroName}, {Deck: enemy, Name: profile.Name, IsBot: true}}, int(seed%2), cfg); err != nil {
		t.Fatal(err)
	}
	if e.State.Players[1].Hero.Card.Name != profile.Name {
		t.Fatal("wrong adventure hero")
	}
	ai, err := NewAdventurePolicy(cfg.Node)
	if err != nil {
		t.Fatal(err)
	}
	// Fixed pilots play the actual starter and its upgrades. Mei uses
	// Moonshadow tactics or switches to Blood Soul Slash after taking Wing.
	var starter *Policy
	switch journey.ID {
	case "moon":
		pilot := "c_bell"
		if slices.Contains(packs, "m_wing") {
			pilot = "m_feast"
		}
		starter, err = NewAdventurePolicy(pilot)
		if err == nil && pilot == "c_bell" {
			// Freeze the earlier shadow controller's preferences even
			// after the bell encounter changed to air.
			starter.opening = []string{"1621005", "1621015", "2621013"}
			starter.learnOrder = []string{"3621006", "3621108", "3621105", "3621009", "3621014", "3621001", "3621004", "3621007", "3621109", "3621005"}
		}
	default:
		starter = New()
		starter.learnOrder = slices.Clone(deck.SkillPool)
	}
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
		var adventureInfo map[string]any
		if e.State.Phase == game.PhaseMulligan {
			if e.State.MulliganDone[0] {
				player = 1
			}
		} else {
			view := e.GetStateForPlayer(0)
			player = view["decision_player"].(int)
			adventureInfo = asMap(view["adventure"])
		}
		d := next(t, e, policies[player], player)
		if player == 0 && adventureInfo["can_power"] == true &&
			(journey.ID == "crown" || journey.ID == "moon" && e.State.Players[0].Hero.CurrentLife >= 5) {
			d.Action.Action, d.Action.Data = "adventure_power", nil
		} else if player == 0 && cfg.Aid && d.Action.Action == "end_turn" &&
			adventureInfo["can_aid"] == true && adventureInfo["aid_enabled"] != true && number(adventureInfo["warning"]) >= 7 {
			d.Action.Action = "adventure_aid"
			d.Action.Data = map[string]any{"enabled": true}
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
			if player == 1 || d.Action.Action == "adventure_power" || rejected > 5 {
				t.Fatal("too many rejections")
			}
		} else {
			policies[player].Accept()
			if player == 0 && d.Action.Action == "learn_skill" {
				played["玩家学技"]++
			}
			if d.Action.Action == "adventure_power" {
				played["旅程行动"]++
				if cfg.Node == "m_cup" && number(adventureInfo["next"]) == number(adventureInfo["enemy_turn"])+1 {
					played["月蚀前借月"]++
				}
			}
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
