package game

import (
	"fmt"
	"slices"
	"testing"

	"eraofarcane/model"
)

func growthSetup(t *testing.T, first int, cfg AdventureConfig) *Engine {
	t.Helper()
	setupBaseCardSmokeSuite(t)
	e := NewEngineWithSeed("growth", nil, 37)
	deck := &model.Deck{
		HeroID: "4511003", MainDeck: slices.Repeat([]string{"1521012"}, 30),
		SkillPool: []string{"3521106", "3521103", "3521108", "3511010", "3521109"},
	}
	cfg.Node = "shoal"
	enemy := &model.Deck{HeroID: deck.HeroID, MainDeck: deck.MainDeck, SkillPool: []string{"3221002"}}
	if err := e.SetupAdventureGame([2]MatchSeat{{Deck: deck}, {Deck: enemy}}, first, cfg); err != nil {
		t.Fatal(err)
	}
	e.State.HandLimit = 30
	return e
}

func growthAlly(t *testing.T, p *PlayerState, number string) *CardInstance {
	t.Helper()
	var found []*CardInstance
	for _, card := range p.Hand {
		if card.Card.Number == number {
			found = append(found, card)
		}
	}
	if len(found) != 1 {
		t.Fatalf("expected one %s ally in hand, got %d", number, len(found))
	}
	return found[0]
}

func TestAdventureGrowthLessonQueueAndPrivacy(t *testing.T) {
	cfg := AdventureConfig{Oath: "mercy", Rank: 0, Lessons: []string{"3521108", "missing", "3521103"}, Relics: []string{"book"}}
	e := growthSetup(t, 1, cfg)
	p := e.State.Players[0]
	cfg.Lessons[0] = "3511010"
	growth := func(seat int) map[string]any { return adventureView(t, e, seat)["growth"].(map[string]any) }
	want := []string{"3521108", "3521103"}
	if g := growth(0); g["rank"] != 1 || g["oath"] != "mercy" || !slices.Equal(g["upcoming"].([]string), want) {
		t.Fatalf("wrong opening study queue %v", g)
	}
	if _, leaked := growth(1)["upcoming"]; leaked {
		t.Fatal("opponent could see the unlearned skill queue")
	}
	growth(0)["upcoming"].([]string)[0] = "tampered"
	encounterKeep(t, e)
	if p.Skills[0] != nil || len(p.Hand) != 4 {
		t.Fatal("first-turn benefits arrived during mulligan or the opponent's turn")
	}
	original := slices.Clone(p.SkillPool)
	adventureAction(t, e, 1, "end_turn", nil)
	e.adventureMainPhase() // a resumed choice cannot grant two lessons or two allies
	growthAlly(t, p, "1521001")
	if p.Skills[0] != original[2] || !p.Skills[0].IsHorizontal || p.Skills[1] != nil ||
		len(p.SkillPool) != len(original)-1 || !e.relicAvailable("book") || !slices.Equal(growth(0)["upcoming"].([]string), want[1:]) {
		t.Fatal("the first free lesson changed the pool order, cost, or exhaustion rules")
	}
	encounterPassRound(t, e)
	if p.Skills[1] != original[1] || !p.Skills[1].IsHorizontal || p.Skills[0].IsHorizontal ||
		e.relicAvailable("book") || p.Elements[model.ElementLight] != 1 {
		t.Fatal("the second lesson did not interact with the skill book normally")
	}
	growth(1)["learned"].([]string)[0] = "tampered"
	uses, learned := e.AdventureGrowthResult()
	if uses != 0 || !slices.Equal(learned, want) {
		t.Fatalf("incorrect encounter summary %d %v", uses, learned)
	}
	learned[0] = "tampered"
	if !slices.Equal(growth(0)["learned"].([]string), want) {
		t.Fatal("result shared its backing array with the live encounter")
	}
	if uses, learned := setupCoreRulesEngine(t).AdventureGrowthResult(); uses != 0 || learned != nil {
		t.Fatal("ordinary duel reported adventure growth")
	}
}

func TestAdventureGrowthLessonDeferral(t *testing.T) {
	e := growthSetup(t, 0, AdventureConfig{Lessons: []string{"3521106"}, Oath: "unknown", Rank: 9})
	p := e.State.Players[0]
	skill := p.SkillPool[0]
	for i := 0; i < skillSlotCapacity(p); i++ {
		p.Skills[i] = readySkill(baseCard(t, "3521003"), 0)
	}
	original := p.Skills
	encounterKeep(t, e)
	if p.Skills != original || !slices.Contains(p.SkillPool, skill) || e.adventure.Oath != "" || e.adventure.Rank != 0 {
		t.Fatal("lesson displaced a chosen skill or unknown oath became active")
	}
	p.Skills[2] = nil
	e.addTemporaryModifier(0, TemporaryModifier{Type: TempModCannotLearnElementSkill, Element: model.ElementLight})
	encounterPassRound(t, e)
	if p.Skills[2] != nil || !slices.Contains(p.SkillPool, skill) {
		t.Fatal("a free lesson bypassed a learning restriction")
	}
	p.TempModifiers = nil
	encounterPassRound(t, e)
	if p.Skills[2] != skill || slices.Contains(p.SkillPool, skill) || len(e.adventure.learned) != 1 {
		t.Fatal("a deferred lesson was not retried")
	}
}

func TestAdventureGrowthBannerWaitsForKnightSearch(t *testing.T) {
	for _, manual := range []bool{false, true} {
		for rank := 1; rank <= 3; rank++ {
			t.Run(fmt.Sprintf("manual=%t/rank=%d", manual, rank), func(t *testing.T) {
				e := growthSetup(t, 0, AdventureConfig{Oath: "banner", Rank: rank, Relics: []string{"clasp"}})
				encounterKeep(t, e)
				p := e.State.Players[0]
				knight := growthAlly(t, p, "1521009")
				token := e.summonFreshCardAtPosition(0, "1521012", Position{Col: 2, Row: 0}, true)
				if token == nil || !token.IsHorizontal || e.adventure.triggered || !e.relicAvailable("clasp") {
					t.Fatal("summoning from outside the hand consumed the pledge or the clasp")
				}
				e.SetManualTriggerOrder(0, manual)
				p.Elements[model.ElementLight] = 6
				top, before := p.Deck[0], len(p.Deck)
				adventureAction(t, e, 0, "summon", map[string]any{"instance_id": knight.InstanceID, "col": 1, "row": 0})
				if manual {
					pa := e.State.PendingAction
					if pa == nil || pa.Type != "trigger_order" || len(pa.Candidates) != 3 || e.adventure.triggered {
						t.Fatalf("knight, clasp and pledge should share one choice: %+v", pa)
					}
					resolvePendingSelection(t, e, 0, pa.Candidates[0]["instance_id"].(string),
						pa.Candidates[2]["instance_id"].(string), pa.Candidates[1]["instance_id"].(string))
				}
				if pa := e.State.PendingAction; pa == nil || pa.Type != "search_deck" || p.Deck[0] != top {
					t.Fatal("pledge drew the selected card while the knight was still searching")
				}
				resolvePendingSelection(t, e, 0, top.InstanceID)
				life, remaining := knight.Card.Life, before-1
				if rank >= 2 {
					life++
				}
				if rank == 3 {
					remaining--
				}
				if e.State.PendingAction != nil || knight.IsHorizontal || knight.CurrentLife != life || maxLife(knight) != life ||
					len(p.Deck) != remaining || !slices.Contains(p.Hand, top) || p.Elements[model.ElementLight] != 5 ||
					!e.adventure.triggered || e.adventure.uses != 1 {
					t.Fatal("the ally, search, clasp or banner resolved incorrectly")
				}
				adventureAction(t, e, 0, "summon", map[string]any{"instance_id": top.InstanceID, "col": 0, "row": 0})
				if !top.IsHorizontal || maxLife(top) != top.Card.Life || e.adventure.uses != 1 {
					t.Fatal("a second hand summon spent the same turn's pledge")
				}
				encounterPassRound(t, e)
				if e.adventure.triggered || e.adventure.uses != 1 {
					t.Fatal("the pledge did not refresh on the next player turn")
				}
			})
		}
	}
}

func TestAdventureGrowthMercyFullHealthAndPrayer(t *testing.T) {
	for rank := 1; rank <= 3; rank++ {
		t.Run(fmt.Sprintf("rank=%d", rank), func(t *testing.T) {
			e := growthSetup(t, 0, AdventureConfig{Oath: "mercy", Rank: rank, Relics: []string{"bell"}, Lessons: []string{"3521106", "3521103"}})
			encounterKeep(t, e)
			p := e.State.Players[0]
			warlock := growthAlly(t, p, "1521001")
			p.Elements[model.ElementLight] = 3
			adventureAction(t, e, 0, "summon", map[string]any{"instance_id": warlock.InstanceID, "col": 1, "row": 0})
			enemy := placeUnit(baseCard(t, "1621008"), 1, 0, 0, e)
			e.healUnit(enemy, 1, warlock)
			e.healUnit(p.Hero, 1, warlock)
			if e.adventure.triggered {
				t.Fatal("healing a hero or an enemy spent mercy")
			}
			draws, light := 0, 0
			if rank >= 2 {
				light = 2
			}
			if rank >= 3 {
				draws = 1
			}
			before := len(p.Deck)
			e.healUnit(warlock, 1, warlock)
			e.healUnit(warlock, 1, warlock)
			if maxLife(warlock) != warlock.Card.Life+1 || warlock.CurrentLife != maxLife(warlock) || warlock.IsHorizontal != (rank < 3) ||
				e.adventure.uses != 1 || len(p.Deck) != before-draws || !e.relicAvailable("bell") || p.Elements[model.ElementLight] != light {
				t.Fatal("full-health heal should spend mercy exactly once without ringing the bell")
			}
			warlock.CurrentLife--
			p.SkipNextDraw = true
			before = len(p.Deck)
			encounterPassRound(t, e)
			if pa := e.State.PendingAction; pa == nil || pa.Type != "healing_warlock_prayer" || p.Skills[1] != nil || e.adventure.triggered {
				t.Fatal("second lesson ran ahead of a prayer or mercy did not refresh")
			}
			resolvePendingSelection(t, e, 0, warlock.InstanceID)
			if e.adventure.uses != 2 || warlock.CurrentLife != warlock.Card.Life+2 || maxLife(warlock) != warlock.CurrentLife ||
				len(p.Deck) != before-1-draws || e.relicAvailable("bell") || p.Skills[1] == nil || p.Skills[1].Card.Number != "3521103" {
				t.Fatal("prayer, bell, oath and the next free lesson did not finish in sequence")
			}
		})
	}
}

func TestAdventureGrowthMercyLifeGainAndGrace(t *testing.T) {
	for _, tc := range []struct {
		name                                  string
		damage, extraLife, extraLoad, missing int
	}{
		{"blessed lone star", 0, 2, 1, 0},
		{"grace heals to full", 2, 2, 1, 0},
		{"grace leaves one wound", 3, 1, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := growthSetup(t, 0, AdventureConfig{Oath: "mercy", Rank: 2})
			encounterKeep(t, e)
			p := e.State.Players[0]
			p.Elements[model.ElementLight] = 2
			target := placeUnit(baseCard(t, "1221113"), 0, 0, 1, e)
			target.CurrentLife -= tc.damage
			if tc.damage == 0 {
				item := e.newCardInstance(baseCard(t, "2521101"), 0, 1)
				e.addCardToHand(0, item)
				adventureAction(t, e, 0, "use_item", map[string]any{"instance_id": item.InstanceID})
			} else {
				grace := readySkill(baseCard(t, "3521108"), 0)
				p.Skills[0] = grace
				adventureAction(t, e, 0, "cast_spell", map[string]any{"instance_id": grace.InstanceID, "target_type": "none"})
			}
			resolvePendingSelection(t, e, 0, target.InstanceID)
			if maxLife(target) != target.Card.Life+tc.extraLife || target.CurrentLife != maxLife(target)-tc.missing ||
				effectiveElementsGain(target)[model.ElementLight] != target.Card.ElementsGain[model.ElementLight]+tc.extraLoad ||
				e.adventure.uses != 1 || p.Elements[model.ElementLight] != 2 {
				t.Fatalf("wrong combined reward: life=%d/%d load=%v uses=%d elements=%v",
					target.CurrentLife, maxLife(target), effectiveElementsGain(target), e.adventure.uses, p.Elements)
			}
		})
	}
}

func TestAdventureGrowthMercyRespectsFreezeAndDrawReplacement(t *testing.T) {
	e := growthSetup(t, 0, AdventureConfig{Oath: "mercy", Rank: 5})
	encounterKeep(t, e)
	p := e.State.Players[0]
	p.Deck = nil
	placeUnit(baseCard(t, "1311102"), 0, 0, 1, e)
	target := placeUnit(baseCard(t, "1521012"), 0, 0, 0, e)
	target.IsHorizontal = true
	e.addStatus(target, StatusFreeze, 1)
	before := len(p.Hand)
	e.healUnit(target, 1, p.Hero)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "cloud_top_optional_draw" || !target.IsHorizontal || e.adventure.Rank != 3 {
		t.Fatalf("frozen ally reset or draw replacement skipped: %+v", pa)
	}
	resolvePendingSelection(t, e, 0, "draw:1")
	if len(p.Hand) != before+1 || e.adventure.uses != 1 {
		t.Fatal("replacement draw did not finish exactly once")
	}
}

func TestAdventureGrowthBeaconAfterDefense(t *testing.T) {
	for rank := 1; rank <= 3; rank++ {
		t.Run(fmt.Sprintf("rank=%d", rank), func(t *testing.T) {
			e := growthSetup(t, 0, AdventureConfig{Oath: "beacon", Rank: rank})
			encounterKeep(t, e)
			p, b := e.State.Players[0], e.State.Players[1]
			growthAlly(t, p, "1521011")
			main, boost := readySkill(baseCard(t, "3521004"), 0), readySkill(baseCard(t, "3221002"), 0)
			p.Skills[0], p.Skills[1] = main, boost
			b.Skills[0] = readySkill(baseCard(t, "3521003"), 1)
			p.Elements[model.ElementLight], p.Elements[model.ElementWater] = 10, 10
			b.Elements[model.ElementLight] = 10
			target := map[string]any{"instance_id": main.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 1, "boost_ids": []any{boost.InstanceID}}
			adventureAction(t, e, 0, "cast_spell", target)
			if e.adventure.triggered || e.State.Phase != PhaseDefenseWindow || !main.IsHorizontal || !boost.IsHorizontal {
				t.Fatalf("invalid beacon timing: phase=%s, choice=%+v, exhausted=%t/%t, triggered=%t",
					e.State.Phase, e.State.PendingAction, main.IsHorizontal, boost.IsHorizontal, e.adventure.triggered)
			}
			light, deck, life := p.Elements[model.ElementLight]+1, len(p.Deck), b.Hero.CurrentLife
			if rank == 3 {
				light += 2
				deck--
			}
			adventureAction(t, e, 1, "defend", map[string]any{"skill_ids": []any{b.Skills[0].InstanceID}})
			if b.Hero.CurrentLife != life || e.adventure.uses != 1 || !boost.IsHorizontal || main.IsHorizontal != (rank == 1) ||
				p.Elements[model.ElementLight] != light || len(p.Deck) != deck {
				t.Fatal("defended spell failed to spend beacon exactly once on the main spell")
			}
			if rank >= 2 {
				delete(target, "boost_ids")
				adventureAction(t, e, 0, "cast_spell", target)
				adventureAction(t, e, 1, "no_defend", nil)
				if !main.IsHorizontal || e.adventure.uses != 1 || len(p.Deck) != deck || b.Hero.CurrentLife >= life {
					t.Fatal("the reset spell could not be cast again or retriggered beacon")
				}
			}
		})
	}
}
