package game

import (
	"testing"

	"eraofarcane/model"
)

func TestOracleGloryLegalChoicesRequireSupport(t *testing.T) {
	for _, tc := range []struct {
		name string
		life int
		want bool
	}{
		{"no companion", 0, false},
		{"life plus load equals five", 3, false},
		{"life plus load exceeds five", 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, main := displaySpellDuel(t, "3121001")
			ps := e.State.Players[0]
			scroll := NewCardInstance(baseCard(t, "2521111"), 0, 1)
			ps.Hand = []*CardInstance{scroll}
			// Neither hero nor an opposing companion can supply this bonus.
			placeUnit(baseCard(t, "1521001"), 1, 0, 0, e).CurrentLife = 8
			var support *CardInstance
			if tc.life > 0 {
				support = placeUnit(baseCard(t, "1521001"), 0, 0, 0, e)
				support.CurrentLife, support.IsHorizontal = tc.life, true
				setElementsGain(support, map[string]int{model.ElementLight: 2})
			}
			e.State.CurrentTurn = 1
			enemy := readySkill(baseCard(t, "3121001"), 1)
			e.State.Players[1].Skills[0] = enemy
			attack := modifierAttack(enemy)
			if support == nil {
				attack.Data["target_col"], attack.Data["target_row"] = 1, 1
			}
			if err := e.HandleAction(1, attack); err != nil {
				t.Fatal(err)
			}
			before, err := e.AdventureReplayDigest()
			if err != nil {
				t.Fatal(err)
			}
			obs, err := e.ObserveDecision(0)
			if err != nil {
				t.Fatal(err)
			}
			opt := obs.Cards[scroll.InstanceID]
			if opt.CanDefend != tc.want || opt.CanDefenseBoost != tc.want || opt.CanAttackBoost != tc.want {
				t.Errorf("decision defense main=%t boost=%t attack boost=%t, want %t", opt.CanDefend, opt.CanDefenseBoost, opt.CanAttackBoost, tc.want)
			}
			view := e.GetStateForPlayer(0)["you"].(map[string]any)["hand"].([]map[string]any)[0]
			for _, key := range []string{"can_defend", "can_defense_boost", "can_attack", "can_attack_boost", "can_boost"} {
				if view[key] != tc.want {
					t.Errorf("hand %s=%v, want %t", key, view[key], tc.want)
				}
			}
			if (view["unavailable_reason"] == nil) != tc.want || opt.CanCast != tc.want || opt.CanUseItem != tc.want {
				t.Errorf("scroll availability mismatch: cast=%t item=%t reason=%v", opt.CanCast, opt.CanUseItem, view["unavailable_reason"])
			}
			w := iceBoostWindow{spell: e.State.PendingSpell, player: 0, main: main, defending: true}
			_, choices := w.candidates(e)
			if (choices[scroll.InstanceID] == scroll) != tc.want {
				t.Errorf("ice boost eligibility mismatch")
			}
			if after, err := e.AdventureReplayDigest(); err != nil || before != after || e.State.PendingAction != nil {
				t.Fatal("availability queries changed the game")
			}
			// Submit after the only eligible unit becomes ineligible. Both
			// paths must recheck without paying, tapping, or spending the scroll.
			if support != nil {
				support.CurrentLife = 3
			}
			for _, data := range []map[string]any{
				{"scroll_ids": []any{scroll.InstanceID}},
				{"skill_ids": []any{main.InstanceID}, "boost_ids": []any{scroll.InstanceID}},
			} {
				light := ps.Elements[model.ElementLight]
				if err := e.HandleAction(0, ActionMessage{Action: "defend", Data: data}); err == nil ||
					e.State.PendingAction != nil || main.IsHorizontal || len(ps.Hand) != 1 || ps.Elements[model.ElementLight] != light {
					t.Fatal("missing support must reject the defense before payment")
				}
			}
		})
	}
}

func TestOracleGloryDefenseAndBoostCanShareSupport(t *testing.T) {
	e, attacker := displaySpellDuel(t, "3121001")
	ps := e.State.Players[1]
	main := NewCardInstance(baseCard(t, "2521111"), 1, 1)
	boost := NewCardInstance(main.Card, 1, 1)
	ps.Hand = []*CardInstance{main, boost}
	ps.Elements = map[string]int{model.ElementLight: 8}
	support := placeUnit(baseCard(t, "1521001"), 1, 0, 0, e)
	support.CurrentLife, support.IsHorizontal = 4, true
	setElementsGain(support, map[string]int{model.ElementLight: 2})
	if err := e.HandleAction(0, modifierAttack(attacker)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{
		"scroll_ids": []any{main.InstanceID}, "boost_ids": []any{boost.InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		choice := e.State.PendingAction
		if choice == nil || choice.Type != "spell_support" || !candidateContains(choice.Candidates, support.InstanceID) ||
			ps.Elements[model.ElementLight] != 8 || len(ps.Hand) != 2 {
			t.Fatal("one companion must be eligible for both scrolls before either is paid")
		}
		resolvePendingSelection(t, e, 1, support.InstanceID)
	}
	if power := displaySpellEvent(t, e, "defense_attempt")["defense_power"]; power != 12 ||
		len(ps.Hand) != 0 || ps.Elements[model.ElementLight] != 0 || support.CurrentLife != 4 || !support.IsHorizontal {
		t.Fatalf("expected two paid contributions of six without consuming the companion, got power=%v", power)
	}
}
