package game

import "testing"

func TestDuelHeroDeathEndsBeforeCompanionDeathrattles(t *testing.T) {
	for _, spell := range []string{"3321011", "3221006"} {
		for _, companion := range []string{"1621016", "1621112"} {
			t.Run(spell+"/"+companion, func(t *testing.T) {
				e := setupEffectTest(t)
				p0, p1 := e.State.Players[0], e.State.Players[1]
				p0.Hero.CurrentLife, p1.Hero.CurrentLife = 1, 1
				unit := placeUnit(baseCard(t, companion), 1, 1, 0, e)
				unit.CurrentLife = 1
				skill := readySkill(baseCard(t, spell), 0)
				p0.Skills[0] = skill
				setAllElements(p0, 10)
				if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
					"instance_id": skill.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 0,
				}}); err != nil {
					t.Fatal(err)
				}
				start := len(e.log)
				if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
					t.Fatal(err)
				}
				if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || p0.Hero.CurrentLife != 1 {
					t.Fatalf("lethal batch must precede deathrattles: phase=%s winner=%d attacker=%d", e.State.Phase, e.State.Winner, p0.Hero.CurrentLife)
				}
				if p1.Units[1][0] != nil || len(e.deathTriggers) != 0 || e.State.PendingAction != nil || e.State.PendingSpell != nil {
					t.Fatal("lethal batch left a unit, trigger or decision behind")
				}
				ends := 0
				for _, event := range e.log[start:] {
					switch event.Type {
					case "pending_action":
						t.Fatalf("must not send a choice before ending the game: %v", event.Data["type"])
					case "game_over":
						ends++
					}
				}
				if ends != 1 {
					t.Fatalf("expected one game-over event, got %d", ends)
				}
			})
		}
	}
}

func TestDuelNonlethalBatchStillResolvesDeathrattle(t *testing.T) {
	e := setupEffectTest(t)
	p0, p1 := e.State.Players[0], e.State.Players[1]
	p0.Hero.CurrentLife, p1.Hero.CurrentLife = 1, 3
	hunter := placeUnit(baseCard(t, "1621112"), 1, 1, 0, e)
	e.beginResolution()
	e.dealDamage(hunter, hunter.CurrentLife, 1)
	e.dealDamage(p1.Hero, 1, 1)
	e.endResolution()
	if p := e.State.PendingAction; p == nil || p.Type != "whisper_elf_hunter_damage" {
		t.Fatal("expected a mandatory hunter target")
	}
	resolvePendingSelection(t, e, 1, p0.Hero.InstanceID)
	if e.State.Phase != PhaseGameOver || e.State.Winner != 1 {
		t.Fatal("the hunter's damage should win the duel")
	}
}

func TestDuelBlackRobeCountsLifeAtDeparture(t *testing.T) {
	for _, cause := range []string{DeathCauseDevour, DeathCauseSacrifice} {
		for _, remaining := range []int{1, 5} {
			e := setupEffectTest(t)
			executor := placeUnit(baseCard(t, "1611002"), 0, 0, 0, e)
			target := placeUnit(baseCard(t, "1021002"), 0, 1, 0, e)
			target.Statuses["max_life_bonus"] = 5 - target.Card.Life
			target.CurrentLife = remaining
			e.destroyUnitWithCause(target, 0, cause)
			if got := executor.Statuses["暗影标记"]; got != remaining {
				t.Fatalf("%s: got %d marks, want %d (last known life)", cause, got, remaining)
			}
		}
	}
}
