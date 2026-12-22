package game

import (
	"math/rand"
	"slices"
	"testing"

	"eraofarcane/model"
)

func TestSleepStunsOnlyCompanionsOnHit(t *testing.T) {
	for _, tc := range []struct {
		number string
		stun   int
	}{
		{"4311003", 0},
		{"1021001", 1},
	} {
		t.Run(tc.number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			skill := readySkill(baseCard(t, "3021009"), 0)
			p.Skills[0], p.Elements[model.ElementArcane] = skill, 1
			target := placeUnit(baseCard(t, tc.number), 1, 1, 0, e)
			if target.Card.IsHero() {
				e.State.Players[1].Hero = target
			}
			if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
				"instance_id": skill.InstanceID, "target_type": "unit", "target_col": float64(1), "target_row": float64(0),
			}}); err != nil {
				t.Fatal(err)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			if got := target.Statuses[StatusStun]; got != tc.stun {
				t.Fatalf("昏睡 gave %d stun to %s, want %d", got, target.Card.Name, tc.stun)
			}
		})
	}
}

func TestSoulRecallRetainsPrintedCooldownAfterChoice(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	skill := readySkill(baseCard(t, "3621012"), 0)
	p.Skills[0], p.Elements[model.ElementShadow] = skill, 2
	unit := NewCardInstance(baseCard(t, "1021001"), 0, 1)
	p.Graveyard = []*CardInstance{unit}
	if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
		"instance_id": skill.InstanceID, "target_type": "none",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
		"selected": []any{unit.InstanceID},
	}}); err != nil {
		t.Fatal(err)
	}
	if len(p.Hand) != 1 || p.Hand[0] != unit || skill.Statuses[StatusCooldown] != 1 || e.canResetCard(skill) {
		t.Fatalf("回魂术 should resolve and stay on cooldown 1, hand=%d statuses=%v", len(p.Hand), skill.Statuses)
	}
}

func TestUndeadWallUsesFriendlyDeathInCurrentOrPreviousTurn(t *testing.T) {
	for _, learn := range []string{"before", "after"} {
		t.Run(learn, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			e.State.FirstPlayer = 0
			p := e.State.Players[0]
			wall := readySkill(baseCard(t, "3621013"), 0)
			checkPower := func(want int) {
				t.Helper()
				if got := e.effectiveSkillPowerForPurpose(0, wall, skillPurposeDefend); got != want {
					t.Errorf("亡灵护壁 on turn %d has %d power, want %d", e.turnOrdinal(), got, want)
				}
			}
			nextTurn := func() {
				t.Helper()
				if err := e.HandleAction(e.State.CurrentTurn, ActionMessage{Action: "end_turn"}); err != nil {
					t.Fatal(err)
				}
			}
			if learn == "before" {
				p.Skills[0] = wall
			}
			e.destroyUnit(placeUnit(baseCard(t, "1021001"), 1, 0, 0, e), 1)
			checkPower(4)
			e.destroyUnit(placeUnit(baseCard(t, "1021001"), 0, 0, 0, e), 0)
			p.Skills[0] = wall
			checkPower(6)
			nextTurn()
			checkPower(6)
			nextTurn()
			checkPower(4)
		})
	}
}

func TestAdventureReplayTracksOnlyActiveUndeadWallBonus(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	e.State.TurnNumber = 2
	digest := func() [32]byte {
		t.Helper()
		d, err := e.AdventureReplayDigest()
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	withoutWall := digest()
	p.lastFriendlyDeathTurn = e.turnOrdinal()
	if digest() != withoutWall {
		t.Fatal("death history changed a replay without 亡灵护壁")
	}
	p.Skills[0] = readySkill(baseCard(t, "3621013"), 0)
	current := digest()
	p.lastFriendlyDeathTurn--
	previous := digest()
	p.lastFriendlyDeathTurn--
	expired := digest()
	p.lastFriendlyDeathTurn = 0
	if current == previous || previous == expired || expired != digest() {
		t.Fatal("replay must distinguish both active turns and omit expired 亡灵护壁 bonuses")
	}
}

func TestHealingSpellRestoresEitherSideAndReportsActualLife(t *testing.T) {
	for _, owner := range []int{0, 1} {
		for _, missing := range []int{1, 2} {
			e, skill := displaySpellDuel(t, "3521001")
			target := placeUnit(baseCard(t, "1021004"), owner, 0, 0, e)
			target.CurrentLife -= missing
			action := modifierAttack(skill)
			action.Data["target_owner"] = owner
			if err := e.HandleAction(0, action); err != nil {
				t.Fatal(err)
			}
			amount := 0
			for _, event := range e.log {
				if event.Type == "effect_trigger" && event.Data["effect"] == "heal" {
					amount += event.Data["amount"].(int)
				}
			}
			if amount != missing || target.CurrentLife != maxLife(target) {
				t.Errorf("治疗术 owner=%d missing=%d restored=%d life=%d", owner, missing, amount, target.CurrentLife)
			}
		}
	}
}

func TestSpellPowerChecksRetainedStatusLayersUnderEmerald(t *testing.T) {
	for _, tc := range []struct{ number, status string }{
		{"3121002", StatusBurn}, {"3421110", StatusPetrify},
	} {
		e, skill := displaySpellDuel(t, tc.number)
		target := placeUnit(baseCard(t, "1021004"), 1, 0, 0, e)
		target.Statuses[tc.status] = 2
		equipEmeraldForTest(t, e, 1)
		if e.hasEffectiveStatus(target, tc.status) || target.Statuses[tc.status] != 2 {
			t.Fatalf("expected suppressed %s layers", tc.status)
		}
		if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
			t.Fatal(err)
		}
		if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != skill.Card.Power+2 {
			t.Errorf("%s must gain 2 power when %s layers are present", tc.number, tc.status)
		}
	}
}

func TestArcaneOnenessRevealsAndShufflesOnceOnUse(t *testing.T) {
	for _, role := range []skillPurpose{skillPurposeAttack, skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
		t.Run(string(role), func(t *testing.T) {
			e, skill := displaySpellDuel(t, "3011101")
			p := e.State.Players[0]
			p.Elements = map[string]int{model.ElementArcane: 7}
			for _, id := range []string{"1021001", "1021002", "1121001", "1121002", "1121003"} {
				p.Deck = append(p.Deck, e.newCardInstance(baseCard(t, id), 0, 1))
			}
			before := slices.Clone(p.Deck)
			e.rng = rand.New(rand.NewSource(1979))
			if role == skillPurposeAttack {
				if err := e.HandleAction(0, modifierAttack(skill)); err != nil {
					t.Fatal(err)
				}
				if spell := e.State.PendingSpell; spell == nil || spell.TotalPower != 2 {
					t.Fatal("expected 2 power from the first two cards")
				}
			} else {
				// Exercise the post-payment hook separately from zero-power eligibility.
				e.notifySkillUseCommitted(0, skill)
				if power := e.skillContributionStats(0, skill, nil, role).PowerBonus; power != 2 {
					t.Fatalf("expected 2 power, got %d", power)
				}
			}
			reveals := 0
			for _, ev := range e.log {
				if ev.Data["effect"] == "arcane_oneness_reveal" && ev.Data["arcane_count"] == 2 {
					reveals++
				}
			}
			if reveals != 1 || slices.Equal(before, p.Deck) {
				t.Fatalf("奥能一心 reveals=%d shuffled=%t", reveals, !slices.Equal(before, p.Deck))
			}
		})
	}
}

func TestRegenerationRespectsResetRestrictionsAndUseCount(t *testing.T) {
	for _, freeze := range []int{0, 1} {
		e := setupReportedBugEngine(t)
		p := e.State.Players[0]
		skill := readySkill(baseCard(t, "3421004"), 0)
		p.Skills[0], p.Elements[model.ElementEarth] = skill, 2
		unit := placeUnit(baseCard(t, "1421012"), 0, 1, 0, e)
		unit.IsHorizontal, unit.UsedThisTurn = true, 1
		unit.Statuses[StatusFreeze] = freeze
		if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
			"instance_id": skill.InstanceID, "target_type": "none",
		}}); err != nil {
			t.Fatal(err)
		}
		if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
			"selected": []any{unit.InstanceID},
		}}); err != nil {
			t.Fatal(err)
		}
		if unit.IsHorizontal != (freeze > 0) || unit.UsedThisTurn != 1 || unit.Statuses[StatusFreeze] != freeze {
			t.Errorf("再生之力 with freeze=%d yielded horizontal=%t uses=%d statuses=%v", freeze, unit.IsHorizontal, unit.UsedThisTurn, unit.Statuses)
		}
	}
}
