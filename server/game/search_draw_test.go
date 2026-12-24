package game

import "testing"

// Room 7838: a successful companion search between ordinary draws was
// missing from the stone's cycle. The fifth card's owner takes the hit.
func TestZenithStoneCountsSearchOnEitherBoard(t *testing.T) {
	for owner, name := range []string{"friendly", "enemy"} {
		t.Run(name, func(t *testing.T) {
			e := setupEffectTest(t)
			p := e.State.Players[0]
			p.Hand, p.Deck, p.DrawCountThisTurn = nil, nil, 0
			stone := e.newCardInstance(baseCard(t, "2311101"), owner, 1)
			e.State.Players[owner].Equipment[0] = stone
			stone.Statuses[skyCityZenithStoneMarkerStatus] = 3
			knight := e.newCardInstance(baseCard(t, "1521009"), 0, 1)
			pegasus := e.newCardInstance(baseCard(t, "1521012"), 0, 1)
			first := e.newCardInstance(baseCard(t, "1021002"), 0, 1)
			p.Hand, p.Deck = []*CardInstance{knight}, []*CardInstance{first, pegasus}
			setAllElements(p, 10)
			e.drawCards(0, 1)
			if stone.Statuses[skyCityZenithStoneMarkerStatus] != 4 {
				t.Fatal("ordinary draw should be the fourth mark")
			}
			front := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
			life, heroLife := front.CurrentLife, p.Hero.CurrentLife
			if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: map[string]any{
				"instance_id": knight.InstanceID, "col": 0, "row": 2,
			}}); err != nil {
				t.Fatal(err)
			}
			if len(p.Deck) != 1 || p.DrawCountThisTurn != 1 || stone.Statuses[skyCityZenithStoneMarkerStatus] != 4 {
				t.Fatal("displaying search candidates must not draw")
			}
			resolvePendingSelection(t, e, 0, pegasus.InstanceID)
			if p.DrawCountThisTurn != 2 || p.DrawnTurn[pegasus.InstanceID] != 1 || !containsCardInstance(p.Hand, pegasus) ||
				stone.Statuses[skyCityZenithStoneMarkerStatus] != 0 || front.CurrentLife != life-1 ||
				front.Statuses[StatusStun] != 1 || p.Hero.CurrentLife != heroLife || e.State.PendingAction != nil {
				t.Fatalf("search must fire exactly once on the drawing player's front row: draws=%d stone=%v front=%d/%v",
					p.DrawCountThisTurn, stone.Statuses, front.CurrentLife, front.Statuses)
			}
		})
	}
}

func TestSearchWaterDivinationDrawAndSearchTriggers(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.SetManualTriggerOrder(0, true)
	p := e.State.Players[0]
	stone := readySkill(baseCard(t, "2311101"), 1)
	e.State.Players[1].Equipment[0] = stone
	snow := placeUnit(baseCard(t, "1211003"), 0, 0, 0, e)
	enemy := placeUnit(baseCard(t, "1121102"), 1, 1, 0, e)
	newCard := func(number string) *CardInstance { return e.newCardInstance(baseCard(t, number), 0, 1) }
	water, top, bot, sword, rest := newCard("1221003"), newCard("1021001"), newCard("1021002"), newCard("2211101"), newCard("1021003")
	p.Deck = []*CardInstance{bot, water, top, sword, rest}
	promptWaterDivination(e, 0)
	if err := resolvePendingSelectionWithData(e, 0, []string{water.InstanceID}, map[string]any{
		"top_order": []any{top.InstanceID, sword.InstanceID}, "bottom_order": []any{bot.InstanceID},
	}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, deathOrderTokens(t, e, "2311101", "1211003")...)
	resolvePendingSelection(t, e, 0, enemy.InstanceID)
	if len(p.Hand) != 1 || p.Hand[0] != water || p.DrawCountThisTurn != 1 || enemy.Statuses[StatusFreeze] != 1 ||
		snow.UsedThisTurn != 1 || stone.Statuses[skyCityZenithStoneMarkerStatus] != 1 || e.State.PendingAction != nil {
		t.Fatal("one search must trigger both the draw and water-search effects exactly once")
	}
	if len(p.Deck) != 4 || p.Deck[0] != top || p.Deck[1] != sword || p.Deck[2] != rest || p.Deck[3] != bot {
		t.Fatal("water divination lost the chosen order")
	}
	if e.searchDeckToHand(0, sword.InstanceID) || e.searchDeckToHand(0, water.InstanceID) {
		t.Fatal("an unsearchable or absent card cannot be taken")
	}
	promptWaterDivination(e, 0)
	resolvePendingSelection(t, e, 0)
	if p.DrawCountThisTurn != 1 || stone.Statuses[skyCityZenithStoneMarkerStatus] != 1 || e.State.PendingAction != nil {
		t.Fatal("looking, reordering or failing to find a card must not trigger draws")
	}
}

func TestSearchAndFlipHaveDistinctDrawEffects(t *testing.T) {
	e := setupReportedBugEngine(t)
	p, opp := e.State.Players[0], e.State.Players[1]
	placeUnit(baseCard(t, "1211003"), 0, 0, 0, e)
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	opp.TempModifiers = append(opp.TempModifiers, TemporaryModifier{Type: TempModRoyalTax, Amount: 1})
	water := e.newCardInstance(baseCard(t, "1221003"), 0, 1)
	air := e.newCardInstance(baseCard(t, "1321003"), 0, 1)
	p.Deck = []*CardInstance{air, water}
	e.flipDeckMatchesToHand(0, 1, 0, isWaterCard)
	if p.DrawCountThisTurn != 1 || e.State.PendingAction != nil {
		t.Fatal("flipping a water card is one draw and must not trigger Snow Woman")
	}
	compass := readySkill(baseCard(t, "2321001"), 0)
	p.Equipment[0] = compass
	e.searchDeckToHand(0, air.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.Type != "windbreath_compass" || !p.RevealedHand[air.InstanceID] {
		t.Fatal("search should reveal Dandelion and offer Windbreath Compass")
	}
	resolvePendingSelection(t, e, 0, air.InstanceID)
	if p.DrawCountThisTurn != 2 || opp.Elements["无"] != 2 || compass.UsedThisTurn != 1 {
		t.Fatalf("wrong draw accounting: count=%d tax=%v compass=%d", p.DrawCountThisTurn, opp.Elements, compass.UsedThisTurn)
	}
}

func TestSearchLightSpellsOnlyShuffleOnce(t *testing.T) {
	for _, number := range []string{"3501001", "3521007"} {
		t.Run(number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			placeUnit(baseCard(t, "1511103"), 1, 0, 0, e)
			stone := e.newCardInstance(baseCard(t, "2311101"), 1, 1)
			e.State.Players[1].Equipment[0] = stone
			skill := readySkill(baseCard(t, number), 0)
			p.Skills[0], p.Elements["光"] = skill, 5
			target := e.newCardInstance(baseCard(t, "1521005"), 0, 1)
			p.Deck = []*CardInstance{e.newCardInstance(baseCard(t, "1021002"), 0, 1), target}
			if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{"instance_id": skill.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			if number == "3501001" {
				resolvePendingSelection(t, e, 0, target.InstanceID)
			}
			if pa := e.State.PendingAction; pa == nil || pa.Type != "rose_prophet_reorder" {
				t.Fatal("the opponent should be able to reorder after the shuffle")
			}
			resolvePendingSelection(t, e, 1)
			if len(p.Hand) != 1 || p.Hand[0] != target || p.DrawCountThisTurn != 1 || stone.Statuses[skyCityZenithStoneMarkerStatus] != 1 ||
				e.State.PendingAction != nil || e.State.PendingSpell != nil {
				t.Fatal("expected one draw and one shuffle")
			}
			var searches, draws int
			for _, event := range e.log {
				switch event.Type {
				case "search_card":
					searches++
				case "draw_card":
					draws++
				}
			}
			if searches+draws != 1 || (searches == 1) != (number == "3501001") {
				t.Fatalf("unexpected private log entries: searches=%d draws=%d", searches, draws)
			}
		})
	}
}

func TestHeldBreathDistinguishesReplacementAndExtraSearch(t *testing.T) {
	for _, mode := range []string{"normal", "whitebeard", "skipped", "empty"} {
		t.Run(mode, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			first := e.newCardInstance(baseCard(t, "1421003"), 0, 1)
			if mode != "empty" {
				p.Deck = []*CardInstance{first}
			}
			p.SkipNextDraw = mode == "skipped"
			if mode == "whitebeard" {
				p.Hero = placeUnit(baseCard(t, "4411001"), 0, 1, 1, e)
			}
			e.startTurn()
			if mode == "whitebeard" {
				resolvePendingSelection(t, e, 0, first.InstanceID)
			}
			p.Skills[0] = readySkill(baseCard(t, "3321107"), 0)
			p.Skills[0].Statuses[StatusAbilityDuration] = 1
			air := readySkill(baseCard(t, "3321101"), 0)
			if e.effectiveSpellPower(0, air, nil) != air.Card.Power+1 || (p.DrawCountThisTurn == 1) != (mode == "normal" || mode == "whitebeard") {
				t.Fatal("only a successful regular or replacement draw should have been counted")
			}
			extra := e.newCardInstance(baseCard(t, "1021001"), 0, 1)
			p.Deck = append(p.Deck, extra)
			if !e.searchDeckToHand(0, extra.InstanceID) || e.effectiveSpellPower(0, air, nil) != air.Card.Power {
				t.Fatal("a main-phase search is an extra draw even when no card was drawn at turn start")
			}
		})
	}
}

func TestSearchChoicesResolveBeforeHandLimitAndContinuation(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	placeUnit(baseCard(t, "1311103"), 1, 0, 0, e)
	for len(p.Hand) < e.handLimitForPlayer(p) {
		p.Hand = append(p.Hand, e.newCardInstance(baseCard(t, "1021001"), 0, 1))
	}
	shackle := e.newCardInstance(baseCard(t, "2501001"), 0, 1)
	p.Deck = []*CardInstance{shackle}
	p.Equipment[0] = e.newCardInstance(baseCard(t, "2311002"), 0, 1)
	var resumed int
	e.searchDeckCardToHandThen(0, shackle.InstanceID, func(*CardInstance) { resumed++ })
	for _, typ := range []string{"thunder_drum_mark", "shackle_draw"} {
		if pa := e.State.PendingAction; pa == nil || pa.Type != typ || resumed != 0 {
			t.Fatalf("expected %s before continuing the search", typ)
		}
		resolvePendingSelection(t, e, 0)
	}
	if resumed != 1 || p.DrawCountThisTurn != 1 || !containsCardInstance(p.Graveyard, shackle) || e.State.PendingAction != nil {
		t.Fatal("Shackle should leave the hand before any overflow discard")
	}
}
