package game

import (
	"slices"
	"strings"
	"testing"

	"eraofarcane/model"
)

// Keep the real turn-start pipeline and defense windows in these encounters.
func adventurePassTurn(t *testing.T, e *Engine) {
	t.Helper()
	adventureAction(t, e, e.State.CurrentTurn, "end_turn", nil)
}

func TestAdventureEmberOnEvenEnemyTurns(t *testing.T) {
	type effect struct {
		freeze, extraDraw, weaken, shield, discard, burn int
		resetFirst, resetSecond                          bool
	}
	for node, added := range map[string]effect{
		"shoal":   {freeze: 1},
		"bones":   {extraDraw: 1},
		"echo":    {weaken: 1},
		"frost":   {shield: 2},
		"pillars": {discard: 1},
		"gate":    {resetFirst: true},
		"c_gate":  {burn: 1},
	} {
		t.Run(node, func(t *testing.T) {
			for _, hard := range []bool{false, true} {
				e := adventureStart(t, 0, AdventureConfig{Node: node, Hard: hard})
				p, b := e.State.Players[0], e.State.Players[1]
				unit := placeUnit(getCardDB()["unit_basic"], 0, 0, 0, e)
				p.Skills[0] = e.newCardInstance(getCardDB()["spell_attack"], 0, 0)
				for turn := 1; turn <= 2; turn++ {
					// The normal reset is at the end of the previous enemy turn.
					// Only the first exhausted combat spell should reset again here.
					for i := 0; i < 2; i++ {
						b.Skills[i] = e.newCardInstance(getCardDB()["spell_attack"], 1, 0)
					}
					hand, enemyHand := len(p.Hand), len(b.Hand)
					adventurePassTurn(t, e)
					got := effect{
						freeze: unit.Statuses[StatusFreeze], extraDraw: len(b.Hand) - enemyHand - 1,
						weaken: p.Skills[0].Statuses[StatusWeaken], shield: b.Shield,
						discard: hand - len(p.Hand), burn: p.Hero.Statuses[StatusBurn],
						resetFirst: !b.Skills[0].IsHorizontal, resetSecond: !b.Skills[1].IsHorizontal,
					}
					var want effect
					if hard && turn == 2 {
						want = added
					}
					if got != want {
						t.Fatalf("hard=%v, enemy turn=%d: got %+v, want %+v", hard, turn, got, want)
					}
					if turn == 1 {
						adventurePassTurn(t, e)
					}
				}
			}
		})
	}
}

func TestAdventureBladeAttackAndEcho(t *testing.T) {
	for _, tc := range []struct {
		name, node             string
		hard, block, aid, echo bool
		attack                 int
	}{
		{"bridge", "bridge", true, false, false, false, 3},
		{"normal altar", "altar", false, false, false, true, 2},
		{"ember altar", "altar", true, false, false, true, 3},
		{"companion", "altar", true, true, false, false, 2},
		{"intercepted", "altar", true, false, true, false, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := adventureStart(t, 1, AdventureConfig{Node: tc.node, Hard: tc.hard, Aid: tc.aid})
			p, b := e.State.Players[0], e.State.Players[1]
			adventurePassTurn(t, e)
			target := p.Hero
			ward := e.newCardInstance(getCardDB()["spell_defense"], 0, 0)
			p.Skills[0] = ward
			if tc.block {
				target = placeUnit(getCardDB()["unit_basic"], 0, 1, 0, e)
			}
			if v := adventureView(t, e, 0); v["blade_attack"] != tc.attack || v["target_id"] != target.InstanceID {
				t.Fatalf("wrong attack preview: %v", v)
			}
			if tc.aid {
				adventureAction(t, e, 0, "adventure_aid", map[string]any{"enabled": true})
			}
			life := target.CurrentLife
			adventurePassTurn(t, e)
			if (ward.Statuses[StatusWeaken] == 1) != (tc.hard && tc.node == "altar" && !tc.aid) {
				t.Fatal("wrong altar curse", ward.Statuses)
			}
			if tc.aid {
				if e.State.PendingSpell != nil || e.AdventureAidIndex() != 1 || target.CurrentLife != life {
					t.Fatal("aid must intercept before the attack")
				}
			} else {
				if spell := e.State.PendingSpell; spell == nil || spell.Skill.Card.Attack != tc.attack || spell.Target.lockedUnit != target {
					t.Fatalf("wrong blade %+v", spell)
				}
				adventureAction(t, e, 0, "no_defend", nil)
				if target.CurrentLife != life-tc.attack {
					t.Fatalf("lost %d, expected %d", life-target.CurrentLife, tc.attack)
				}
			}
			adventurePassTurn(t, e)
			if (adventureView(t, e, 0)["forecast"] != "") != tc.echo {
				t.Fatal("wrong echo forecast")
			}
			before, want := len(b.Hand), 1
			if tc.echo {
				want += 2
			}
			adventurePassTurn(t, e)
			if got := len(b.Hand) - before; got != want || e.adventure.echo {
				t.Fatalf("echo drew %d including ordinary draw, expected %d", got, want)
			}
		})
	}
}

func TestAdventureEdictDefenseAndFollowUp(t *testing.T) {
	for _, defend := range []bool{false, true} {
		e := adventureStart(t, 1, AdventureConfig{Node: "c_throne", Relics: []string{"c_horn"}})
		p, b := e.State.Players[0], e.State.Players[1]
		adventurePassTurn(t, e)
		if !e.moveFriendlyUnitToPosition(0, p.Hero.InstanceID, Position{Col: 0, Row: 1}) {
			t.Fatal("could not move hero")
		}
		front := placeUnit(getCardDB()["unit_basic"], 0, 0, 0, e)
		placeUnit(getCardDB()["unit_basic"], 0, 1, 0, e)
		adventurePassTurn(t, e)
		if spell := e.State.PendingSpell; e.State.Phase != PhaseDefenseWindow || spell == nil ||
			spell.Skill.Card.Number != "adventure-edict" || spell.TotalPower != 6 || spell.Skill.Card.Attack != 2 ||
			spell.Target.lockedUnit != front {
			t.Fatalf("expected a defendable edict in the hero's new column: %+v", spell)
		}
		rejectPower(t, e, 0)
		life, hand, command := front.CurrentLife, len(p.Hand), e.adventure.command
		if defend {
			card := *getCardDB()["spell_defense"]
			card.Power = 6
			ward := e.newCardInstance(&card, 0, 0)
			ward.IsHorizontal = false
			p.Skills[0] = ward
			p.Elements[model.ElementEarth] = 1
			adventureAction(t, e, 0, "defend", map[string]any{"skill_ids": []any{ward.InstanceID}})
			if !ward.IsHorizontal || p.Elements[model.ElementEarth] != 0 || front.CurrentLife != life || e.adventure.command != command+2 || len(p.Hand) != hand+1 || e.relicAvailable("c_horn") {
				t.Fatal("equal main defense should spend the card and trigger the horn once")
			}
		} else {
			adventureAction(t, e, 0, "no_defend", nil)
			if front.CurrentLife != life-2 || e.adventure.command != command || len(p.Hand) != hand || !e.relicAvailable("c_horn") {
				t.Fatal("unopposed edict should only hit the foremost unit")
			}
		}
		if e.State.Phase != PhaseMain || e.State.CurrentTurn != 1 || e.State.PendingSpell != nil {
			t.Fatal("enemy main phase did not resume")
		}
		attack := e.newCardInstance(getCardDB()["spell_attack"], 1, 0)
		attack.IsHorizontal = false
		b.Skills[0] = attack
		b.Elements[model.ElementAir] = 1
		adventureAction(t, e, 1, "cast_spell", map[string]any{"instance_id": attack.InstanceID, "target_type": "unit", "target_col": float64(0), "target_row": float64(0)})
		if e.State.PendingSpell == nil || e.State.PendingSpell.Skill != attack {
			t.Fatal("edict prevented a normal follow-up attack")
		}
	}
}

func TestAdventureSiegeReinforcements(t *testing.T) {
	for _, hard := range []bool{false, true} {
		path := []string{"c_gate", "c_armory", "c_canal", "c_bell", "c_stairs"}
		e := adventureStart(t, 0, AdventureConfig{Variant: "siege", Node: "c_throne", Hard: hard, Route: path})
		p, b := e.State.Players[0], e.State.Players[1]
		path[1] = "c_cellar"
		v := adventureView(t, e, 0)
		v["route"].([]string)[2] = "c_kiln"
		forecast := v["forecast"].(string)
		if !strings.Contains(forecast, "粮仓") || strings.Contains(forecast, "铸印坊") != hard {
			t.Fatalf("wrong turn-one forecast: %s", forecast)
		}
		hand := len(b.Hand)
		adventurePassTurn(t, e)
		if len(b.Hand) != hand+3 || (p.Hero.Statuses[StatusBurn] > 0) != hard {
			t.Fatalf("turn one: hand delta %d, statuses %v", len(b.Hand)-hand, p.Hero.Statuses)
		}
		adventurePassTurn(t, e)
		forecast = adventureView(t, e, 0)["forecast"].(string)
		if !strings.Contains(forecast, "铸印坊") || strings.Contains(forecast, "粮仓") != hard {
			t.Fatalf("wrong turn-two forecast: %s", forecast)
		}
		hand = len(b.Hand)
		adventurePassTurn(t, e)
		draw := 1
		if hard {
			draw = 3
		}
		if len(b.Hand)-hand != draw || p.Hero.Statuses[StatusBurn] == 0 || e.State.Phase != PhaseDefenseWindow {
			t.Fatalf("turn two: hand delta %d, statuses %v, phase %v", len(b.Hand)-hand, p.Hero.Statuses, e.State.Phase)
		}
	}
	e := adventureStart(t, 0, AdventureConfig{Variant: "siege", Node: "c_throne", Hard: true, Route: []string{"c_gate", "c_kiln", "c_cellar", "c_bell", "c_stairs"}})
	unit := placeUnit(getCardDB()["unit_basic"], 0, 2, 0, e)
	adventurePassTurn(t, e)
	if unit.Statuses[StatusFreeze] != 1 || e.State.Players[1].Shield != 2 {
		t.Fatal("unclaimed canal and armory must both reinforce the throne")
	}
}

func TestAdventureDetoursAndMoonDebt(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		detours                 []string
		hard, borrow, companion bool
		loss                    int
	}{
		{"direct", nil, true, false, false, 1},
		{"normal", []string{"m_mirror"}, false, true, false, 1},
		{"no companion", []string{"m_pines"}, true, true, false, 2},
		{"both", []string{"m_pines", "m_mirror"}, true, true, true, 2},
		{"reverse", []string{"m_mirror", "m_pines"}, true, false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := append([]string{"m_rose", "m_pool", "m_feast"}, tc.detours...)
			e := adventureStart(t, 0, AdventureConfig{Node: "m_cup", Variant: "banquet", Hard: tc.hard, Aid: true, Route: append(path, "m_grave")})
			p, b := e.State.Players[0], e.State.Players[1]
			for i := 0; i < 4; i++ {
				adventurePassTurn(t, e)
			}
			if !slices.Equal(e.adventure.supportAt(3), tc.detours) || len(e.adventure.supportAt(4)) != 0 {
				t.Fatal("wrong eclipse support order or timing")
			}
			spell := e.newCardInstance(getCardDB()["spell_attack"], 0, 0)
			p.Skills[0] = spell
			burnTarget := p.Hero
			if tc.companion {
				burnTarget = placeUnit(getCardDB()["unit_basic"], 0, 1, 0, e)
			}
			if tc.borrow {
				adventureAction(t, e, 0, "adventure_power", nil)
			}
			b.Hero.CurrentLife -= 3
			playerLife, enemyLife := p.Hero.CurrentLife, b.Hero.CurrentLife
			p.Shield = 3
			adventurePassTurn(t, e)
			if p.Hero.CurrentLife != playerLife-tc.loss || b.Hero.CurrentLife != enemyLife+1 || p.Shield != 2 {
				t.Fatalf("eclipse life change %d/%d, shield %d", p.Hero.CurrentLife-playerLife, b.Hero.CurrentLife-enemyLife, p.Shield)
			}
			if (burnTarget.Statuses[StatusBurn] > 0) != slices.Contains(tc.detours, "m_pines") ||
				(spell.Statuses[StatusWeaken] > 0) != slices.Contains(tc.detours, "m_mirror") ||
				tc.companion && p.Hero.Statuses[StatusBurn] > 0 {
				t.Fatalf("detours triggered incorrect marks: %v/%v", burnTarget.Statuses, spell.Statuses)
			}
		})
	}
}
