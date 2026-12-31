package game

import "testing"

func TestLopsiusPrayerRequiresOneLearnedFireSkill(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(map[bool]string{false: "automatic", true: "manual"}[manual], func(t *testing.T) {
			e := setupEffectTest(t)
			e.SetManualTriggerOrder(1, manual)
			p := e.State.Players[1]
			source := readySkill(baseCard(t, "3111102"), 1)
			spell := readySkill(baseCard(t, "3121001"), 1)
			sorcery := readySkill(baseCard(t, "3121007"), 1)
			sorcery.IsHorizontal = true
			p.Skills[0], p.Skills[1], p.Skills[2] = source, spell, sorcery
			p.Equipment[0] = e.newCardInstance(baseCard(t, "2421011"), 1, 1)
			p.Hero.CurrentLife--
			before := p.Hero.CurrentLife
			p.SkipNextDraw = true

			if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
				t.Fatal(err)
			}
			if manual {
				ids := deathOrderTokens(t, e, "3111102", "2421011")
				resolvePendingSelection(t, e, 1, ids...)
			}
			pa := e.State.PendingAction
			if pa == nil || pa.Type != "primal_divine_flame_exile" || pa.MinSelect != 1 || pa.MaxSelect != 1 || len(pa.Candidates) != 2 {
				t.Fatalf("expected exactly one mandatory exile choice, got %+v", pa)
			}
			for _, ids := range [][]string{nil, {source.InstanceID}, {spell.InstanceID, sorcery.InstanceID}} {
				if err := resolvePendingSelectionWithData(e, 1, ids, nil); err == nil || e.State.PendingAction != pa {
					t.Fatalf("invalid selection %v must not advance the prayer", ids)
				}
			}
			if p.Hero.CurrentLife != before || len(p.Exile) != 0 || source.UsedThisTurn != 0 {
				t.Fatal("the next prayer must wait until exile succeeds")
			}
			resolvePendingSelection(t, e, 1, sorcery.InstanceID)
			if p.Skills[1] != spell || p.Skills[2] != nil || len(p.Exile) != 1 || !sameCardInstance(p.Exile[0], sorcery) ||
				source.AttackBonus != 1 || source.PowerBonus != 2 || source.UsedThisTurn != 1 {
				t.Fatal("the chosen horizontal sorcery must be exiled and Lopsius must grow exactly once")
			}
			if e.State.PendingAction != nil || e.State.Phase != PhaseMain || p.Hero.CurrentLife != before+1 {
				t.Fatal("the remaining prayer must finish before the main phase")
			}
		})
	}
}

func TestLopsiusPrayerWithoutAnotherLearnedFireSkill(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[1]
	source := readySkill(baseCard(t, "3111102"), 1)
	p.Skills[0], p.Skills[1] = source, readySkill(baseCard(t, "3221001"), 1)
	p.Hero.BoundSkills = append(p.Hero.BoundSkills, readySkill(baseCard(t, "3121001"), 1))
	e.State.Players[0].Skills[0] = readySkill(baseCard(t, "3121002"), 0)
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction != nil || e.State.Phase != PhaseMain || len(p.Exile) != 0 ||
		source.AttackBonus != 0 || source.PowerBonus != 0 || source.UsedThisTurn != 0 {
		t.Fatal("no other learned fire skill must mean no exile, growth, or interruption")
	}
}
