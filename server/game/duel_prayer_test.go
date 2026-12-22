package game

import (
	"strings"
	"testing"

	"eraofarcane/cards"
	"eraofarcane/model"
)

func TestDuelPrayerCatalogMatchesPrintedAndActiveAbilities(t *testing.T) {
	e := setupEffectTest(t)
	for number, def := range cards.PlayableCardDB {
		printed := strings.Contains(def.Description, "祈咒")
		card := e.newCardInstance(def, 0, 1)
		catalog := CardRuleInfo(def)
		if catalog["has_prayer"] != printed || cardHasActivePrayer(card) != printed {
			t.Errorf("%s prayer mismatch: printed=%t catalog=%v active=%t", number, printed, catalog["has_prayer"], cardHasActivePrayer(card))
		}
		if printed && (catalog["has_per_turn"] != false || cardHasActivePerTurn(card) || globalRegistry.HasEffect(number, TriggerPerTurn)) {
			t.Errorf("%s exposes a manual per-turn action for prayer", number)
		}
	}
}

// Prayer follows the draw step, even when that step delivers no cards.
// Extra cards drawn by an item or another prayer do not start a new step.
func TestDuelPrayerAfterDrawStep(t *testing.T) {
	for _, tc := range []struct {
		name      string
		emptyDeck bool
		useScroll bool
		drawCount int
	}{
		{name: "normal draw", drawCount: 1},
		{name: "empty deck", emptyDeck: true},
		{name: "draw skipped by windcalling scroll", useScroll: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupEffectTest(t)
			p := e.State.Players[0]
			p.Hand = nil
			p.Hero.CurrentLife -= 3
			before := p.Hero.CurrentLife
			p.Equipment[0] = NewCardInstance(baseCard(t, "2421011"), 0, 1) // 精灵铠
			if tc.emptyDeck {
				p.Deck = nil
			}
			if tc.useScroll {
				scroll := NewCardInstance(baseCard(t, "2321005"), 0, 1) // 唤风卷轴
				p.Hand = []*CardInstance{scroll}
				p.Elements[model.ElementAir] = 1
				if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": scroll.InstanceID}}); err != nil {
					t.Fatal(err)
				}
				if len(p.Hand) != 2 || !p.SkipNextDraw || p.Hero.CurrentLife != before || e.State.PendingAction != nil {
					t.Fatal("the scroll must draw two and schedule a skip without starting prayer")
				}
			}

			hand, deck := len(p.Hand), len(p.Deck)
			if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
				t.Fatal(err)
			}
			if e.State.CurrentTurn != 1 || e.State.Phase != PhaseMain || p.Hero.CurrentLife != before || p.SkipNextDraw != tc.useScroll {
				t.Fatal("the opponent's draw step consumed the skip or triggered the wrong player's prayer")
			}
			if err := e.HandleAction(1, ActionMessage{Action: "end_turn"}); err != nil {
				t.Fatal(err)
			}
			if e.State.CurrentTurn != 0 || e.State.Phase != PhaseMain || e.State.PendingAction != nil {
				t.Fatal("mandatory armor healing must lead directly to the owner's main phase")
			}
			if p.SkipNextDraw || len(p.Hand) != hand+tc.drawCount || len(p.Deck) != deck-tc.drawCount {
				t.Fatalf("unexpected draw: hand=%d deck=%d skip=%v", len(p.Hand), len(p.Deck), p.SkipNextDraw)
			}
			if p.Hero.CurrentLife != before+1 {
				t.Fatalf("elf armor healed %d, want exactly 1", p.Hero.CurrentLife-before)
			}
		})
	}
}

func TestDuelPrayerChoiceOnlyForTurnPlayer(t *testing.T) {
	e := setupEffectTest(t)
	for seat, p := range e.State.Players {
		p.Hand = nil
		p.Hero.CurrentLife -= 3
		p.Equipment[0] = NewCardInstance(baseCard(t, "2421011"), seat, 1)
		placeUnit(baseCard(t, "1321101"), seat, 0, 0, e) // 翱翔者E2型运输舰
	}
	for _, seat := range []int{1, 0} {
		p, other := e.State.Players[seat], e.State.Players[1-seat]
		life, otherLife := p.Hero.CurrentLife, other.Hero.CurrentLife
		deck := len(p.Deck)
		if err := e.HandleAction(1-seat, ActionMessage{Action: "end_turn"}); err != nil {
			t.Fatal(err)
		}
		choice := e.State.PendingAction
		if e.State.CurrentTurn != seat || e.State.Phase != PhaseWaitingAction || e.decisionPlayer() != seat ||
			choice == nil || choice.PlayerID != seat || choice.Type != "skycarrier_e2_prayer" || len(p.Hand) != 1 {
			t.Fatalf("seat %d should choose its prayer after its normal draw", seat)
		}
		if e.GetStateForPlayer(seat)["pending_action"] == nil || e.GetStateForPlayer(1 - seat)["pending_action"] != nil {
			t.Fatal("prayer choices must only be visible to the turn player")
		}
		draw := ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": []any{"draw"}}}
		if err := e.HandleAction(1-seat, draw); err == nil || e.State.PendingAction != choice {
			t.Fatal("the opponent could resolve or change the prayer")
		}
		if err := e.HandleAction(seat, draw); err != nil {
			t.Fatal(err)
		}
		if e.State.Phase != PhaseMain || e.State.CurrentTurn != seat || e.State.PendingAction != nil || len(e.State.PendingActionQueue) != 0 {
			t.Fatal("the extra draw must not reopen the prayer window")
		}
		if len(p.Hand) != 3 || len(p.Deck) != deck-3 || p.Hero.CurrentLife != life+1 || other.Hero.CurrentLife != otherLife {
			t.Fatalf("seat %d should draw one plus two, and heal only its own hero once", seat)
		}
	}
}

func TestDuelPrayerWaitsForDrawChoicesAndIgnoresManualDraws(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[1]
	p.Hand = nil
	p.Hero.CurrentLife -= 3
	before := p.Hero.CurrentLife
	p.Equipment[0] = e.newCardInstance(baseCard(t, "2421011"), 1, 1)
	placeUnit(baseCard(t, "1021008"), 1, 0, 0, e) // 预见先知
	placeUnit(baseCard(t, "1311102"), 1, 0, 1, e) // 云顶商行 克罗斯
	ship := placeUnit(baseCard(t, "1321101"), 1, 0, 2, e)
	raven := placeUnit(baseCard(t, "1321001"), 1, 1, 0, e)
	shackle := e.newCardInstance(baseCard(t, "2501001"), 1, 1)
	p.Deck = []*CardInstance{shackle}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	use := func(card *CardInstance) error {
		return e.HandleAction(1, ActionMessage{Action: "use_ability", Data: map[string]any{
			"instance_id": card.InstanceID, "ability_type": "per_turn",
		}})
	}
	// The player accepts Shackle's redraw. It and the E2's two extra draws
	// can each be replaced by Cloud Top, without opening another prayer step.
	for _, step := range []struct {
		choice string
		answer []string
		draws  int
	}{
		{"foresight_prophet_top_card", nil, 0},
		{"shackle_draw", []string{"draw"}, 1},
		{"cloud_top_optional_draw", []string{"draw:1"}, 1},
		{"skycarrier_e2_prayer", []string{"draw"}, 2},
		{"cloud_top_optional_draw", []string{"draw:2"}, 2},
	} {
		pa := e.State.PendingAction
		if e.State.Phase != PhaseWaitingAction || e.State.ResumePhase != PhaseTurnStart || pa == nil || pa.PlayerID != 1 || pa.Type != step.choice ||
			p.DrawCountThisTurn != step.draws || p.Hero.CurrentLife != before || raven.IsHorizontal {
			t.Fatalf("expected %s before subsequent prayers and active abilities, got %+v", step.choice, pa)
		}
		if err := use(raven); err == nil || e.State.PendingAction != pa {
			t.Fatal("an active ability interrupted the draw step or prayer")
		}
		resolvePendingSelection(t, e, 1, step.answer...)
	}
	if e.State.Phase != PhaseMain || p.DrawCountThisTurn != 4 || len(p.Hand) != 3 ||
		p.Hero.CurrentLife != before+1 || !containsCardInstance(p.Graveyard, shackle) || raven.IsHorizontal {
		t.Fatal("the armor should heal once after all nested draw choices, leaving the raven unused")
	}
	if err := use(ship); err == nil || e.State.PendingAction != nil {
		t.Fatal("a prayer cannot be manually activated in the main phase")
	}
	if err := use(raven); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 1, "draw:1")
	if e.State.Phase != PhaseMain || !raven.IsHorizontal || p.DrawCountThisTurn != 5 || p.Hero.CurrentLife != before+1 {
		t.Fatal("a normal per-turn draw must not repeat any prayer")
	}
}

func TestDuelPrayerRespectsDeathsDuringDraw(t *testing.T) {
	for _, tc := range []string{"hero during draw step", "companion during draw step", "hero during earlier prayer"} {
		t.Run(tc, func(t *testing.T) {
			e := setupEffectTest(t)
			p, other := e.State.Players[1], e.State.Players[0]
			p.Hand, other.Hand = nil, nil
			stone := e.newCardInstance(baseCard(t, "2311101"), 0, 1)
			other.Equipment[0] = stone // 云霄城的天顶石
			stone.Statuses[skyCityZenithStoneMarkerStatus] = 4
			p.Equipment[0] = e.newCardInstance(baseCard(t, "2421011"), 1, 1)
			p.Hero.CurrentLife = 1
			var contact *CardInstance
			switch tc {
			case "companion during draw step":
				contact = placeUnit(baseCard(t, "1321112"), 1, 0, 0, e)
				contact.CurrentLife = 1
			case "hero during earlier prayer":
				stone.Statuses[skyCityZenithStoneMarkerStatus] = 3
				placeUnit(baseCard(t, "1321101"), 1, 0, 2, e)
			}
			if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
				t.Fatal(err)
			}
			if tc == "hero during earlier prayer" {
				resolvePendingSelection(t, e, 1, "draw")
			}
			if contact != nil {
				if !containsCardInstance(p.Graveyard, contact) || len(other.Hand) != 0 || p.Hero.CurrentLife != 2 || e.State.Phase != PhaseMain {
					t.Fatalf("a companion killed by the draw must not give the opponent a mark, hand=%d", len(other.Hand))
				}
				return
			}
			if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || p.Hero.CurrentLife > 0 || e.State.PendingAction != nil {
				t.Fatalf("a later prayer healed lethal damage, life=%d phase=%v", p.Hero.CurrentLife, e.State.Phase)
			}
		})
	}
}

func TestDuelPrayerWaitsForBothDeathrattleChoices(t *testing.T) {
	e := setupEffectTest(t)
	p, other := e.State.Players[1], e.State.Players[0]
	p.Hand, other.Hand = nil, nil
	stone := e.newCardInstance(baseCard(t, "2311101"), 0, 1)
	other.Equipment[0] = stone
	stone.Statuses[skyCityZenithStoneMarkerStatus] = 3
	p.Equipment[0] = e.newCardInstance(baseCard(t, "2421011"), 1, 1)
	p.Hero.CurrentLife = 1
	collector := placeUnit(baseCard(t, "1011101"), 1, 0, 0, e)
	collector.CurrentLife = 1
	placeUnit(baseCard(t, "1321101"), 1, 0, 2, e)
	for seat, ps := range e.State.Players {
		ps.Deck = append(ps.Deck, e.newCardInstance(baseCard(t, "2321005"), seat, 1))
	}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 1, "draw")
	for _, seat := range []int{1, 0} {
		pa := e.State.PendingAction
		if pa == nil || pa.Type != "collector_item_to_top" || pa.PlayerID != seat || p.Hero.CurrentLife != 1 ||
			!containsCardInstance(p.Graveyard, collector) || e.State.ResumePhase != PhaseTurnStart {
			t.Fatalf("the armor must wait for the collector's choice by seat %d", seat)
		}
		deck := e.State.Players[seat].Deck
		resolvePendingSelection(t, e, seat, deck[len(deck)-1].InstanceID)
	}
	if e.State.PendingAction != nil || e.State.Phase != PhaseMain || e.State.CurrentTurn != 1 ||
		p.Hero.CurrentLife != 2 || len(p.Hand) != 3 {
		t.Fatal("the armor and the active player's main phase must each resume once")
	}
}
