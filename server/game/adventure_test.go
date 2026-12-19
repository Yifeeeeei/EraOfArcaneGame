package game

import (
	"encoding/json"
	"slices"
	"testing"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

func adventureSetup(t *testing.T, first int, config AdventureConfig) *Engine {
	t.Helper()
	base := setupCoreRulesEngine(t)
	deck := base.State.Players[0].DeckDef
	seats := [2]MatchSeat{{Name: "旅人", Deck: deck}, {Name: "对手", Deck: deck}}
	e := NewEngineWithSeed("river", nil, 42)
	if err := e.SetupAdventureGame(seats, first, config); err != nil {
		t.Fatal(err)
	}
	return e
}

func adventureAction(t *testing.T, e *Engine, player int, action string, data map[string]any) {
	t.Helper()
	if err := e.HandleAction(player, ActionMessage{Action: action, Data: data}); err != nil {
		t.Fatalf("seat %d %s on turn %d in %s: %v", player, action, e.State.TurnNumber, e.State.Phase, err)
	}
}

func adventureStart(t *testing.T, first int, config AdventureConfig) *Engine {
	t.Helper()
	e := adventureSetup(t, first, config)
	e.State.HandLimit = 30 // scripted passes throughout the six-turn cycle
	for i := 0; i < 2; i++ {
		adventureAction(t, e, i, "mulligan", map[string]any{"keep": true})
	}
	return e
}

func adventureView(t *testing.T, e *Engine, seat int) map[string]any {
	t.Helper()
	view := e.GetStateForPlayer(seat)
	if _, err := json.Marshal(view); err != nil {
		t.Fatal(err)
	}
	return view["adventure"].(map[string]any)
}

func TestAdventureIsolatedEnemyAndRations(t *testing.T) {
	for _, node := range []string{"shoal", "bones", "echo", "bridge", "frost", "pillars", "gate", "altar"} {
		t.Run(node, func(t *testing.T) {
			cfg := AdventureConfig{Node: node, Hard: true, Aid: true, Relics: []string{"rations"}}
			e := adventureSetup(t, 0, cfg)
			cfg.Relics[0] = "clasp"
			p, b := e.State.Players[0], e.State.Players[1]
			card := b.Hero.Card
			enc := content.Book.Nodes[node]
			if !b.IsBot || card.Number != "adventure-"+node || card.Name != enc.Enemy || card.Category != enc.Element ||
				b.Hero.CurrentLife != enc.HP || len(card.ElementsGain) != 1 || card.ElementsGain[enc.Element] != enc.Load ||
				p.Hero.Card.Number != "hero_air" || b.DeckDef.HeroID != "hero_air" || getCardDB()[card.Number] != nil {
				t.Fatalf("unexpected enemy setup: %+v", card)
			}
			v := adventureView(t, e, 0)
			v["relics"].([]string)[0] = "shield"
			if len(p.Hand) != 6 || len(b.Hand) != 4 || e.State.HandLimit != 5 || v["aid"] != (node == "altar") {
				t.Fatalf("opening view %+v", v)
			}
			adventureAction(t, e, 0, "mulligan", map[string]any{"keep": false})
			if len(p.Hand) != 6 || !slices.Equal(e.adventure.used, []string{"rations"}) || len(p.Deck) != 24 {
				t.Fatal("mulligan changed the opening charge")
			}
			for _, action := range []string{"offer_draw", "respond_draw_offer", "adventure_aid", "delegate_defense", "resume_turn", "surrender_team"} {
				if _, executed, err := e.HandleActionWithRevision(0, ActionMessage{Action: action, Data: map[string]any{"enabled": true}}); err == nil || executed {
					t.Fatalf("unexpected action %s", action)
				}
			}
		})
	}
	ordinary := setupCoreRulesEngine(t)
	if ordinary.GetStateForPlayer(0)["adventure"] != nil {
		t.Fatal("adventure leaked into a duel")
	}
	if err := ordinary.HandleAction(0, ActionMessage{Action: "adventure_aid", Data: map[string]any{"enabled": true}}); err == nil {
		t.Fatal("duel accepted adventure action")
	}
}

func TestAdventureBladeTimelineAndAid(t *testing.T) {
	for _, first := range []int{0, 1} {
		e := adventureStart(t, first, AdventureConfig{Node: "altar", Aid: true})
		p := e.State.Players[0]
		if first == 0 {
			if e.adventure.warning != 0 {
				t.Fatal("premature warning")
			}
			adventureAction(t, e, 0, "end_turn", nil)
		}
		for i, power := range []int{5, 7, 9} {
			adventureAction(t, e, 1, "end_turn", nil)
			v := adventureView(t, e, 0)
			if v["warning"] != power || v["target_id"] != p.Hero.InstanceID || v["enemy_turn"] != 2*i+1 ||
				v["can_aid"] != (i <= 1) || adventureView(t, e, 1)["can_aid"] != false {
				t.Fatalf("wrong warning %v", v)
			}
			if i <= 1 {
				adventureAction(t, e, 0, "adventure_aid", map[string]any{"enabled": true})
				if i == 0 {
					adventureAction(t, e, 0, "adventure_aid", map[string]any{"enabled": false})
				}
			}
			adventureAction(t, e, 0, "end_turn", nil)
			v = adventureView(t, e, 0)
			if v["blade_turn"] != true || v["warning"] != 0 || v["blade"] != i+1 || v["can_aid"] != false {
				t.Fatalf("wrong blade turn %v", v)
			}
			if i == 1 {
				if e.State.PendingSpell != nil || e.AdventureAidIndex() != 2 || v["aid"] != false || v["aid_enabled"] != false {
					t.Fatalf("aid did not intercept %v", v)
				}
			} else {
				spell := e.State.PendingSpell
				if e.State.Phase != PhaseDefenseWindow || spell == nil || spell.TotalPower != power || spell.Skill.Card.Number != "adventure-blade" ||
					spell.Skill.Card.Attack != 2 || len(spell.BoostSkills) != 0 || spell.Target.lockedUnit != p.Hero {
					t.Fatalf("blade %d in %v: %+v", i, e.State.Phase, spell)
				}
				adventureAction(t, e, 0, "no_defend", nil)
			}
			if e.State.Phase != PhaseMain || e.State.CurrentTurn != 1 {
				t.Fatal("enemy did not resume its main phase")
			}
			adventureAction(t, e, 1, "end_turn", nil)
			if e.adventure.warning != 0 || e.adventureBladeTurn() {
				t.Fatal("blade still active after the turn")
			}
			adventureAction(t, e, 0, "end_turn", nil)
		}
		if p.Hero.CurrentLife != 2 || e.adventureBladeTurn() || len(e.State.Players[1].SkillPool) != 10 {
			t.Fatal("unexpected results after three blades")
		}
		adventureAction(t, e, 1, "end_turn", nil)
		if e.adventure.warning != 0 {
			t.Fatal("fourth warning")
		}
	}
}

func TestAdventureBladeRetargetAndLoss(t *testing.T) {
	e := adventureStart(t, 1, AdventureConfig{Node: "bridge", Aid: true})
	p, b := e.State.Players[0], e.State.Players[1]
	adventureAction(t, e, 1, "end_turn", nil)
	p.Elements[model.ElementAir] = 1
	unit := p.Hand[0]
	adventureAction(t, e, 0, "summon", map[string]any{"instance_id": unit.InstanceID, "col": float64(1), "row": float64(0)})
	if v := adventureView(t, e, 0); v["target_id"] != unit.InstanceID || v["can_aid"] != false {
		t.Fatalf("unexpected preview %v", v)
	}
	adventureAction(t, e, 0, "end_turn", nil)
	if e.State.PendingSpell == nil || e.State.PendingSpell.Target.lockedUnit != unit {
		t.Fatal("new companion did not intercept")
	}
	replacement := e.newCardInstance(unit.Card, 0, 0)
	replacement.Position = unit.Position
	p.Units[1][0] = replacement
	adventureAction(t, e, 0, "no_defend", nil)
	if p.Hero.CurrentLife != 6 || replacement.CurrentLife != replacement.Card.Life || unit.CurrentLife != unit.Card.Life {
		t.Fatal("blade followed a lost target")
	}
	skill := e.newCardInstance(getCardDB()["spell_attack"], 1, 0)
	skill.IsHorizontal = false
	b.Skills[0] = skill
	b.Elements[model.ElementAir] = 2
	cast := ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": skill.InstanceID, "target_type": "unit", "target_col": float64(1), "target_row": float64(0)}}
	if err := e.HandleAction(1, cast); err == nil || skill.IsHorizontal || b.Elements[model.ElementAir] != 2 {
		t.Fatal("a second attack was allowed")
	}
	adventureAction(t, e, 1, "end_turn", nil)
	adventureAction(t, e, 0, "end_turn", nil)
	b.Elements[model.ElementAir] = 2
	if err := e.HandleAction(1, cast); err != nil {
		t.Fatalf("attack remained locked after blade turn: %v", err)
	}
}

func TestAdventureBladeMissKeepsAid(t *testing.T) {
	e := adventureStart(t, 1, AdventureConfig{Node: "altar", Aid: true})
	adventureAction(t, e, 1, "end_turn", nil)
	adventureAction(t, e, 0, "adventure_aid", map[string]any{"enabled": true})
	p := e.State.Players[0]
	p.Units[1][1] = nil
	p.Hero.Position = &Position{Col: 2, Row: 1}
	p.Units[2][1] = p.Hero
	adventureAction(t, e, 0, "end_turn", nil)
	if !e.adventure.Aid || e.adventure.aidEnabled || e.AdventureAidIndex() != 0 || e.State.PendingSpell != nil || !e.adventureBladeTurn() {
		t.Fatal("a missed blade used up aid or failed to lock the attack")
	}
}

func TestAdventureBladeIgnoresOtherColumnsAndResolvesShelterRune(t *testing.T) {
	setupBaseCardSmokeSuite(t)
	e := NewEngineWithSeed("river-rune", nil, 42)
	// The player's hero replaces a skill on entry. The placeholder enemy
	// would have the same ability if its real identity had leaked through.
	deck := &model.Deck{HeroID: "4511003", MainDeck: slices.Repeat([]string{"1521001"}, 8), SkillPool: []string{"3521007"}}
	seats := [2]MatchSeat{{Name: "旅人", Deck: deck}, {Deck: deck}}
	if err := e.SetupAdventureGame(seats, 1, AdventureConfig{Node: "bridge", Relics: []string{"shield"}}); err != nil {
		t.Fatal(err)
	}
	p, b := e.State.Players[0], e.State.Players[1]
	if p.SkillPool[0].Card.Number != "3501001" || b.SkillPool[0].Card.Number != "3521007" || deck.SkillPool[0] != "3521007" {
		t.Fatal("hero replacement changed a printed deck or crossed seats")
	}
	for i := 0; i < 2; i++ {
		adventureAction(t, e, i, "mulligan", map[string]any{"keep": true})
	}
	adventureAction(t, e, 1, "consume", map[string]any{"instance_id": b.Hero.InstanceID})
	if enc := content.Book.Nodes["bridge"]; b.Elements[enc.Element] != (enc.Load+1)/2 {
		t.Fatal("boss did not receive half its printed load on the opening turn")
	}
	adventureAction(t, e, 1, "end_turn", nil)
	placeUnit(baseCard(t, "1521001"), 0, 0, 0, e)
	hidden := placeUnit(baseCard(t, "1521001"), 0, 1, 0, e)
	hidden.Statuses[StatusStealth] = 1
	if v := adventureView(t, e, 0); v["target_id"] != hidden.InstanceID {
		t.Fatal("preview ignored the expiring stealth layer")
	}
	hidden.Statuses[StatusStealth] = 2
	if v := adventureView(t, e, 0); v["target_id"] != p.Hero.InstanceID {
		t.Fatalf("wrong target behind stealth: %v", v)
	}
	rune := e.newCardInstance(baseCard(t, "2521002"), 0, 1)
	rune.IsSetCounter = true
	p.Equipment[0] = rune
	adventureAction(t, e, 0, "end_turn", nil)
	if e.State.PendingSpell == nil || e.State.PendingSpell.Target.lockedUnit != p.Hero {
		t.Fatalf("front row or targeting issue: phase=%v, pending=%+v, spell=%+v", e.State.Phase, e.State.PendingAction, e.State.PendingSpell)
	}
	setAllElements(p, 10)
	before := p.Hero.CurrentLife
	adventureAction(t, e, 0, "no_defend", nil)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "counter_trigger" || pa.PlayerID != 0 || p.Hero.CurrentLife != before {
		t.Fatalf("missing counter window %+v", pa)
	}
	adventureAction(t, e, 0, "resolve_action", map[string]any{"selected": []any{rune.InstanceID}})
	if e.State.PendingSpell != nil || e.State.PendingAction != nil || e.State.Phase != PhaseMain || p.Hero.CurrentLife != before ||
		p.Equipment[0] != nil || p.Shield != 0 || !e.relicAvailable("shield") || !e.adventureBladeTurn() {
		t.Fatal("counter failed to cancel the blade or counted as a defense")
	}
}

func TestAdventureBladeDefenseAndShield(t *testing.T) {
	for _, power := range []int{4, 5} {
		e := adventureStart(t, 1, AdventureConfig{Node: "altar", Relics: []string{"shield"}})
		p := e.State.Players[0]
		adventureAction(t, e, 1, "end_turn", nil)
		adventureAction(t, e, 0, "end_turn", nil)
		ward := e.newCardInstance(getCardDB()["spell_defense"], 0, 0)
		ward.IsHorizontal = false
		ward.Card.Power = power
		p.Skills[0] = ward
		p.Elements[model.ElementEarth] = 1
		before := len(p.Hand)
		adventureAction(t, e, 0, "defend", map[string]any{"skill_ids": []any{ward.InstanceID}})
		if power == 5 {
			if p.Shield != 1 || len(p.Hand) != before+1 || p.Hero.CurrentLife != 6 || e.relicAvailable("shield") {
				t.Fatalf("equal defense: shield=%d, cards drawn=%d, life=%d", p.Shield, len(p.Hand)-before, p.Hero.CurrentLife)
			}
		} else if p.Shield != 0 || len(p.Hand) != before || p.Hero.CurrentLife != 4 || !e.relicAvailable("shield") {
			t.Fatal("insufficient defense triggered relic")
		}
		if e.State.PendingSpell != nil || e.State.Phase != PhaseMain {
			t.Fatal("spell never finished")
		}
	}
}

func TestAdventureTideWaitsForBothSeatsAndCanDraw(t *testing.T) {
	for _, first := range []int{0, 1} {
		e := adventureStart(t, first, AdventureConfig{Node: "bones"})
		if adventureTide(12) != 0 || adventureTide(13) != 1 || adventureTide(15) != 1 ||
			adventureTide(16) != 2 || adventureTide(19) != 2 || adventureTide(20) != 3 || adventureTide(24) != 4 {
			t.Fatal("incorrect tide progression")
		}
		e.State.TurnNumber = 12
		p, b := e.State.Players[0], e.State.Players[1]
		p.Hero.CurrentLife, b.Hero.CurrentLife = 1, 1
		p.Shield, b.Shield = 20, 20
		for _, seat := range []int{first, 1 - first, first} {
			adventureAction(t, e, seat, "end_turn", nil)
			if p.Hero.CurrentLife != 1 || b.Hero.CurrentLife != 1 {
				t.Fatal("tide applied too early")
			}
		}
		if v := adventureView(t, e, 0); v["tide_round"] != 13 || v["tide"] != 1 {
			t.Fatalf("wrong tide view %v", v)
		}
		e.State.HandLimit = len(e.State.Players[1-first].Hand) - 1
		adventureAction(t, e, 1-first, "end_turn", nil)
		if e.State.PendingAction == nil || p.Hero.CurrentLife != 1 || b.Hero.CurrentLife != 1 {
			t.Fatal("tide ran before the discard choice")
		}
		adventureAction(t, e, 1-first, "resolve_action", map[string]any{"selected": []any{e.State.Players[1-first].Hand[0].InstanceID}})
		if e.State.Phase != PhaseGameOver || e.State.TurnNumber != 13 || e.State.Winner != -2 || p.Shield != 18 || b.Shield != 18 {
			t.Fatalf("tide did not settle simultaneously: phase=%s, turn=%d, winner=%d, shields=%d/%d", e.State.Phase, e.State.TurnNumber, e.State.Winner, p.Shield, b.Shield)
		}
	}
}

type adventureTestCompanion struct{ AlwaysActive }

func (adventureTestCompanion) ID() string   { return "unit_basic" }
func (adventureTestCompanion) Name() string { return "旗手" }
func (adventureTestCompanion) OnEnter(ctx *EffectContext) error {
	ctx.Source.Statuses["entry_light"] = ctx.Engine.State.Players[ctx.PlayerID].Elements[model.ElementLight]
	return nil
}

func TestAdventureClaspHandEntryAndManualOrdering(t *testing.T) {
	for _, manual := range []bool{false, true} {
		e := adventureStart(t, 0, AdventureConfig{Node: "echo", Relics: []string{"clasp"}})
		p := e.State.Players[0]
		p.Hand[0].Card.ElementsGain = map[string]int{model.ElementLight: 1}
		copy := e.newCardInstance(p.Hand[0].Card, 0, 0)
		e.commitCompanionEntry(0, copy, Position{0, 0}, true, nil)
		if !e.relicAvailable("clasp") || p.Elements[model.ElementLight] != 0 {
			t.Fatal("a revival or token triggered the clasp")
		}
		globalRegistry.RegisterBehaviorFactory("unit_basic", func() CardBehavior { return adventureTestCompanion{} })
		e.SetManualTriggerOrder(0, manual)
		p.Elements[model.ElementAir] = 2
		unit := p.Hand[0]
		adventureAction(t, e, 0, "summon", map[string]any{"instance_id": unit.InstanceID, "col": float64(1), "row": float64(0)})
		if manual {
			choice := e.State.PendingAction
			if choice == nil || choice.Type != "trigger_order" || len(choice.Candidates) != 2 ||
				choice.Candidates[1]["number"] != "adventure-clasp" || p.Elements[model.ElementLight] != 0 {
				t.Fatalf("clasp was not included in manual ordering: %+v", choice)
			}
			adventureAction(t, e, 0, "resolve_action", map[string]any{"selected": []any{choice.Candidates[1]["instance_id"], choice.Candidates[0]["instance_id"]}})
			if unit.Statuses["entry_light"] != 2 {
				t.Fatal("on-enter did not observe the reordered clasp")
			}
		}
		if e.State.PendingAction != nil || p.Elements[model.ElementLight] != 2 || e.relicAvailable("clasp") {
			t.Fatal("clasp did not resolve once")
		}
		adventureAction(t, e, 0, "summon", map[string]any{"instance_id": p.Hand[0].InstanceID, "col": float64(2), "row": float64(0)})
		if p.Elements[model.ElementLight] != 2 || e.State.PendingAction != nil {
			t.Fatal("clasp repeated")
		}
	}
}

func TestAdventureBookOnlyAfterLearning(t *testing.T) {
	e := adventureStart(t, 0, AdventureConfig{Node: "bones", Relics: []string{"book"}})
	p := e.State.Players[0]
	skill := p.SkillPool[0]
	skill.Card.ElementsCost = map[string]int{model.ElementLight: 4}
	p.Elements[model.ElementLight] = 3
	learn := ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": skill.InstanceID}}
	if err := e.HandleAction(0, learn); err == nil || p.Elements[model.ElementLight] != 3 || !e.relicAvailable("book") {
		t.Fatal("book funded its own purchase")
	}
	p.Elements[model.ElementLight]++
	adventureAction(t, e, 0, learn.Action, learn.Data)
	if p.Elements[model.ElementLight] != 0 || skill.IsHorizontal || e.relicAvailable("book") {
		t.Fatalf("unexpected result after learning: elements=%v, used=%v", p.Elements, e.adventure.used)
	}
}

func TestAdventureSupplyRelics(t *testing.T) {
	for _, first := range []int{0, 1} {
		e := adventureStart(t, first, AdventureConfig{Node: "frost", Relics: []string{"flask", "mantle"}})
		p, b := e.State.Players[0], e.State.Players[1]
		if first == 1 {
			adventureAction(t, e, 1, "end_turn", nil)
		}
		if p.Elements[model.ElementLight] != 1 {
			t.Fatal("flask did not supply light on turn one")
		}
		for i := 0; i < 2; i++ {
			p.Skills[i] = e.newCardInstance(getCardDB()["spell_attack"], 0, 0)
		}
		b.Skills[0] = e.newCardInstance(getCardDB()["spell_attack"], 1, 0)
		unit := e.newCardInstance(getCardDB()["unit_basic"], 0, 0)
		e.commitCompanionEntry(0, unit, Position{0, 0}, true, nil)
		for round := 0; round < 2; round++ {
			before := len(p.Hand)
			adventureAction(t, e, 0, "end_turn", nil)
			e.addStatus(b.Skills[0], StatusWeaken, 3)
			e.addStatus(p.Skills[0], StatusWeaken, 2)
			e.addStatus(p.Skills[1], StatusWeaken, 1)
			e.addStatus(p.Hero, StatusFreeze, 2)
			e.addStatus(unit, StatusFreeze, 2)
			adventureAction(t, e, 1, "end_turn", nil)
			if p.Skills[0].Statuses[StatusWeaken] != 0 || p.Skills[1].Statuses[StatusWeaken] != 0 || unit.Statuses[StatusFreeze] != 0 ||
				p.Hero.Statuses[StatusFreeze] == 0 || b.Skills[0].Statuses[StatusWeaken] == 0 {
				t.Fatal("purification did not respect the specified targets")
			}
			if len(p.Hand) != before+2 || p.Elements[model.ElementLight] != 1 {
				t.Fatalf("hand %d before %d, light %d", len(p.Hand), before, p.Elements[model.ElementLight])
			}
			e.adventureSupplies()
			if len(p.Hand) != before+2 || p.Elements[model.ElementLight] != 1 {
				t.Fatal("duplicate benefit")
			}
		}
	}
}

func TestAdventureRoundRefresh(t *testing.T) {
	for _, first := range []int{0, 1} {
		for _, relic := range []string{"book", "bell", "clasp", "scabbard", "shield"} {
			e := adventureStart(t, first, AdventureConfig{Node: "gate", Relics: []string{relic, "rations"}})
			if !e.useRelic(relic, "test") {
				t.Fatal(relic)
			}
			adventureAction(t, e, first, "end_turn", nil)
			if e.relicAvailable(relic) {
				t.Fatal("recharged on seat change", relic)
			}
			adventureAction(t, e, 1-first, "end_turn", nil)
			if !e.relicAvailable(relic) || e.relicAvailable("rations") {
				t.Fatal("incorrect refresh", relic)
			}
		}
	}
}

func TestAdventureBellOnlyCompletesOneHeal(t *testing.T) {
	e := adventureStart(t, 0, AdventureConfig{Node: "gate", Relics: []string{"bell"}})
	p := e.State.Players[0]
	before, light := len(p.Hand), p.Elements[model.ElementLight]
	unit := e.newCardInstance(getCardDB()["unit_basic"], 0, 0)
	e.commitCompanionEntry(0, unit, Position{0, 0}, true, nil)
	e.healUnit(unit, 1, p.Hero)
	e.gainLife(unit, 1, p.Hero)
	unit.CurrentLife -= 2
	e.healUnit(unit, 1, p.Hero)
	if !e.relicAvailable("bell") || len(p.Hand) != before || p.Elements[model.ElementLight] != light {
		t.Fatal("premature bell")
	}
	e.healUnit(unit, 2, p.Hero)
	unit.CurrentLife--
	e.healUnit(unit, 1, p.Hero)
	if e.relicAvailable("bell") || len(p.Hand) != before+1 || p.Elements[model.ElementLight] != light+2 {
		t.Fatal("only the first complete heal in a round should give one card and two light")
	}
}

func TestAdventureScabbardCommitsSingleMainOnly(t *testing.T) {
	e := adventureStart(t, 0, AdventureConfig{Node: "gate", Relics: []string{"scabbard"}})
	p := e.State.Players[0]
	main := e.newCardInstance(getCardDB()["spell_attack"], 0, 0)
	boost := e.newCardInstance(getCardDB()["spell_boost"], 0, 0)
	main.IsHorizontal = false
	p.Skills[0] = main
	main.Statuses[StatusWeaken] = 4
	plan, ok := e.projectCardForPlayer(p, main, true)["attack_power_plan"].(*spellPowerPlan)
	if !ok || plan.Main != 3 || e.effectiveSpellPower(0, main, nil) != 1 || e.projectCardForPlayer(p, main, false)["attack_power_plan"] != nil {
		t.Fatalf("wrong pre-weaken or private owner projection: %+v", plan)
	}
	delete(main.Statuses, StatusWeaken)
	if got := e.effectiveSpellPower(0, main, nil); got != 5 || !e.relicAvailable("scabbard") {
		t.Fatalf("wrong preview %d", got)
	}
	if got, _, _ := e.commitAttackSpellPower(0, main, []*CardInstance{boost}); got != 5 || !e.relicAvailable("scabbard") {
		t.Fatalf("wrong boosted cast %d", got)
	}
	cast := ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": main.InstanceID, "target_type": "unit", "target_col": float64(1), "target_row": float64(1)}}
	if err := e.HandleAction(0, cast); err == nil || !e.relicAvailable("scabbard") {
		t.Fatal("unaffordable attack consumed relic")
	}
	p.Elements[model.ElementAir] = 1
	adventureAction(t, e, 0, cast.Action, cast.Data)
	if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != 5 || spell.attackPowerBonuses[main.InstanceID] != 2 || e.relicAvailable("scabbard") {
		t.Fatalf("wrong main cast %+v", spell)
	}
	adventureAction(t, e, 1, "no_defend", nil)
	if e.effectiveSpellPower(0, main, nil) != 3 || e.projectCardForPlayer(p, main, true)["attack_power_plan"] != nil {
		t.Fatal("scabbard altered later spells")
	}
}

type adventureStartObserver struct{ AlwaysActive }

func (adventureStartObserver) ID() string   { return "hero_air" }
func (adventureStartObserver) Name() string { return "审判" }
func (adventureStartObserver) OnTurnStartFor(ctx *EffectContext, seat int) {
	if seat != 1 {
		return
	}
	ctx.Engine.SetPendingAction(0, "river_verdict", "判决", []map[string]any{{"instance_id": "end"}, {"instance_id": "pass"}}, 1, 1, func(ids []string) {
		if ids[0] == "end" {
			ctx.Engine.State.Players[1].Hero.CurrentLife = 0
		}
	})
}

func TestAdventureBladeWaitsForChoiceAndStopsOnLethal(t *testing.T) {
	for _, choice := range []string{"pass", "end"} {
		e := adventureStart(t, 1, AdventureConfig{Node: "altar", Aid: true})
		adventureAction(t, e, 1, "end_turn", nil)
		globalRegistry.RegisterBehaviorFactory("hero_air", func() CardBehavior { return adventureStartObserver{} })
		adventureAction(t, e, 0, "end_turn", nil)
		v := adventureView(t, e, 0)
		if e.State.PendingAction == nil || e.State.PendingSpell != nil || v["warning"] != 5 || v["can_aid"] != false {
			t.Fatalf("choice skipped %v", v)
		}
		if _, ran, err := e.HandleActionWithRevision(0, ActionMessage{Action: "adventure_aid", Data: map[string]any{"enabled": true}}); ran || err == nil {
			t.Fatal("late aid accepted")
		}
		adventureAction(t, e, 0, "resolve_action", map[string]any{"selected": []any{choice}})
		if choice == "end" {
			if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || e.State.PendingSpell != nil || e.adventure.blade != 0 {
				t.Fatal("a fallen boss attacked")
			}
		} else if e.State.PendingSpell == nil || e.adventure.blade != 1 || e.State.Phase != PhaseDefenseWindow {
			t.Fatal("blade failed to resume after choice")
		}
	}
}
