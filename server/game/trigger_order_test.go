package game

import (
	"encoding/json"
	"strings"
	"testing"
)

func submitOrder(e *Engine, player int, ids ...any) error {
	return e.HandleAction(player, ActionMessage{Action: "resolve_action", Data: map[string]any{"selected": ids}})
}

func TestTriggerOrderPreferenceIsPrivateAndDoesNotAdvanceBoard(t *testing.T) {
	e := setupEffectTest(t)
	ps := e.State.Players[0]
	if e.manualTriggerOrder() || e.GetStateForPlayer(0)["you"].(map[string]any)["manual_trigger_order"] != false {
		t.Fatal("new duels should use automatic order")
	}
	original := e.revision
	change := func(seat int, value any) error {
		rev, played, err := e.HandleActionWithRevision(seat, ActionMessage{Action: "set_trigger_order", Data: map[string]any{"manual": value}})
		if played || rev != original {
			t.Fatal("preference invalidated a board draft")
		}
		return err
	}
	if change(0, "yes") == nil || change(1, true) != nil || e.manualTriggerOrder() {
		t.Fatal("invalid or opposing preference affected the turn")
	}
	if change(0, true) != nil || !e.manualTriggerOrder() {
		t.Fatal("could not enable manual ordering")
	}
	if _, ok := e.GetStateForPlayer(1)["opponent"].(map[string]any)["manual_trigger_order"]; ok {
		t.Fatal("opponent preference exposed")
	}
	ps.Hero.CurrentLife -= 4
	before := ps.Hero.CurrentLife
	ps.Equipment[0] = e.newCardInstance(baseCard(t, "2421011"), 0, 1)
	e.triggerPrayerAbilities(0)
	if e.State.PendingAction != nil || ps.Hero.CurrentLife != before+1 {
		t.Fatal("one effect must resolve immediately")
	}
	ps.Equipment[1] = e.newCardInstance(baseCard(t, "2421011"), 0, 1)
	e.triggerPrayerAbilities(0)
	pending := e.State.PendingAction
	ids := deathOrderTokens(t, e, "2421011", "2421011")
	for _, view := range []map[string]any{e.GetStateForPlayer(1), e.GetStateForSpectator()} {
		payload, _ := json.Marshal(view)
		if strings.Contains(string(payload), ids[0]) || strings.Contains(string(payload), "\"trigger_order\"") {
			t.Fatal("private order leaked")
		}
	}
	if change(0, false) != nil || e.State.PendingAction != pending {
		t.Fatal("setting cancelled a choice")
	}
	for _, bad := range [][]any{{ids[0]}, {ids[1], ids[1]}, {ids[0], "trigger:0:0"}, {ids[0], ids[1], false}} {
		if submitOrder(e, 0, bad...) == nil || e.State.PendingAction != pending {
			t.Fatalf("accepted invalid permutation %v", bad)
		}
	}
	if submitOrder(e, 1, ids[1], ids[0]) == nil || ps.Hero.CurrentLife != before+1 {
		t.Fatal("other player resolved their opponent's decision")
	}
	if err := submitOrder(e, 0, ids[1], ids[0]); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction != nil || ps.Hero.CurrentLife != before+3 || e.manualTriggerOrder() {
		t.Fatal("did not finish both prayers exactly once")
	}
	e.triggerPrayerAbilities(0)
	if e.State.PendingAction != nil || ps.Hero.CurrentLife != before+4 {
		t.Fatal("next group did not use automatic order")
	}
}

func TestTriggerOrderQueuesChildrenAndLeavesOptionalEffectsWithOwner(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(0, true)
	a, b := e.State.Players[0].Hero, e.State.Players[1].Hero
	var order string
	e.runTriggerGroup("测试", []orderedTrigger{
		{source: a, label: "末尾", run: func() { order += "A" }},
		{source: b, label: "对手可选", run: func() {
			order += "B"
			e.runTriggerGroup("后续", []orderedTrigger{{source: a, label: "后续", run: func() { order += "C" }}})
			e.SetPendingAction(1, "optional", "是否发动", []map[string]any{{"instance_id": "yes"}}, 0, 1, func(selected []string) {
				if len(selected) == 0 {
					order += "-"
				}
			})
		}},
		{private: true, label: "隐藏", run: func() { order += "P" }},
	})
	p := e.State.PendingAction
	if p == nil || p.PlayerID != 0 || len(p.Candidates) != 2 {
		t.Fatalf("invalid visibility %+v", p)
	}
	if err := submitOrder(e, 0, p.Candidates[1]["instance_id"], p.Candidates[0]["instance_id"]); err != nil {
		t.Fatal(err)
	}
	if order != "B" || e.State.PendingAction == nil || e.State.PendingAction.PlayerID != 1 {
		t.Fatalf("optional decision skipped: %s", order)
	}
	if err := submitOrder(e, 1); err != nil {
		t.Fatal(err)
	}
	if order != "B-APC" || e.triggerBatch != nil || e.State.PendingAction != nil || e.State.Phase != PhaseMain {
		t.Fatalf("unexpected sequence %q / phase %v", order, e.State.Phase)
	}
}

func TestTriggerOrderStartTurnEvenWhenDrawSkipped(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(1, true)
	p := e.State.Players[1]
	p.SkipNextDraw = true
	p.Equipment[0] = e.newCardInstance(baseCard(t, "2421011"), 1, 1)
	p.Equipment[1] = e.newCardInstance(baseCard(t, "2421011"), 1, 1)
	p.Hero.CurrentLife -= 3
	hp, hand := p.Hero.CurrentLife, len(p.Hand)
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	ids := deathOrderTokens(t, e, "2421011", "2421011")
	if p.SkipNextDraw || len(p.Hand) != hand || p.Hero.CurrentLife != hp {
		t.Fatal("draw step or prayer resolved at the wrong time")
	}
	if err := submitOrder(e, 1, ids[1], ids[0]); err != nil {
		t.Fatal(err)
	}
	if p.Hero.CurrentLife != hp+2 || e.State.CurrentTurn != 1 || e.State.Phase != PhaseMain {
		t.Fatal("turn did not resume after both prayers")
	}
}

func TestManualTriggerSpellBeforeDamageWindow(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.SetManualTriggerOrder(0, true)
	a, b := e.State.Players[0], e.State.Players[1]
	a.Skills[0] = readySkill(baseCard(t, "3121105"), 0)
	a.Skills[1] = readySkill(baseCard(t, "3121105"), 0)
	b.Equipment[0] = e.newCardInstance(baseCard(t, "2321109"), 1, 1)
	b.Hand = []*CardInstance{e.newCardInstance(baseCard(t, "1021001"), 1, 1)}
	target := placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
	life := target.CurrentLife
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	ids := deathOrderTokens(t, e, "3121105", "3121105")
	if err := submitOrder(e, 0, ids[1], ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := submitOrder(e, 0, target.InstanceID); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if p := e.State.PendingAction; p == nil || p.Type != "mist_mask_discard_gain_shield" || p.PlayerID != 1 || target.CurrentLife != life {
		t.Fatalf("before-hit mask was deferred behind damage: hp=%d pending=%+v", target.CurrentLife, p)
	}
	if err := submitOrder(e, 1, b.Hand[0].InstanceID); err != nil {
		t.Fatal(err)
	}
	if p := e.State.PendingAction; p == nil || p.Type != "embers_free_cast_target" || e.State.PendingSpell != nil || target.CurrentLife != life {
		t.Fatalf("remaining sibling didn't resume after shield: hp=%d pending=%+v", target.CurrentLife, p)
	}
	if err := submitOrder(e, 0); err != nil {
		t.Fatal(err)
	}
	if e.State.CurrentTurn != 1 || e.State.Phase != PhaseMain || e.triggerBatch != nil {
		t.Fatal("turn did not complete")
	}
}

func TestManualPrayerResolvesLethalDrawBeforeHealing(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(1, true)
	p, other := e.State.Players[1], e.State.Players[0]
	p.Hand, other.Hand = nil, nil
	other.Equipment[0] = e.newCardInstance(baseCard(t, "2311101"), 0, 1)
	other.Equipment[0].Statuses[skyCityZenithStoneMarkerStatus] = 3
	p.Equipment[0] = e.newCardInstance(baseCard(t, "2421011"), 1, 1)
	p.Hero.CurrentLife = 1
	placeUnit(baseCard(t, "1321101"), 1, 0, 2, e)
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	ids := deathOrderTokens(t, e, "1321101", "2421011")
	if err := submitOrder(e, 1, ids[0], ids[1]); err != nil {
		t.Fatal(err)
	}
	if err := submitOrder(e, 1, "draw"); err != nil {
		t.Fatal(err)
	}
	if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || p.Hero.CurrentLife > 0 || e.State.PendingAction != nil || e.triggerBatch != nil {
		t.Fatal("later healing must not undo lethal damage")
	}
}

func TestTriggerOrderLaterDrawsWaitAndRecheckTurnLimit(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.SetManualTriggerOrder(0, true)
	p := e.State.Players[0]
	compass := e.newCardInstance(baseCard(t, "2321001"), 0, 1)
	p.Equipment[0] = compass
	p.Deck = nil
	for range 5 {
		p.Deck = append(p.Deck, e.newCardInstance(baseCard(t, "1321001"), 0, 1))
	}
	cards := append([]*CardInstance(nil), p.Deck...)
	e.drawCards(0, len(cards))
	for i := 0; i < 4; i++ {
		a := e.State.PendingAction
		if a == nil || a.Type != "windbreath_compass" || a.Candidates[0]["instance_id"] != cards[i].InstanceID {
			t.Fatalf("lost draw %d: %+v", i, a)
		}
		if i == 0 {
			resolvePendingSelection(t, e, 0)
		} else {
			resolvePendingSelection(t, e, 0, cards[i].InstanceID)
		}
	}
	if compass.UsedThisTurn != 3 || e.State.PendingAction != nil || e.triggerBatch != nil || p.RevealedHand[cards[4].InstanceID] {
		t.Fatal("turn limit did not suppress only the fifth opportunity")
	}
}

func TestTriggerOrderIgnoresUnrelatedDamageAndPrivateDraw(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.SetManualTriggerOrder(0, true)
	p := e.State.Players[0]
	p.Equipment[0] = e.newCardInstance(baseCard(t, "2111002"), 0, 1)
	p.Equipment[1] = e.newCardInstance(baseCard(t, "2311002"), 0, 1)
	p.Equipment[2] = e.newCardInstance(baseCard(t, "2321001"), 0, 1)
	placeUnit(baseCard(t, "1121012"), 0, 0, 1, e)
	data := map[string]any{"damage": 1, "damage_source": "effect", "damage_element": "水"}
	if entries := e.allFieldTriggers(TriggerOnDamaged, 0, p.Hero, data); len(entries) != 0 {
		t.Fatalf("water damage offered fire effects: %v", entries)
	}
	data["damage_element"] = "火"
	if entries := e.allFieldTriggers(TriggerOnDamaged, 0, p.Hero, data); len(entries) != 2 {
		t.Fatalf("missing fire effects: %v", entries)
	}
	hidden := e.newCardInstance(baseCard(t, "1321001"), 1, 1)
	draws := map[string]any{"drawn_player": 1, "drawn_card": hidden}
	if entries := e.allFieldTriggers(TriggerOnDraw, 1, hidden, draws); len(entries) != 0 {
		t.Fatal("own-draw effects offered for an enemy draw")
	}
}
