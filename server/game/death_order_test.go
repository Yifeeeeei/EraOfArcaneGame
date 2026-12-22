package game

import (
	"strings"
	"testing"
)

func deathOrderTokens(t *testing.T, e *Engine, numbers ...string) []string {
	t.Helper()
	p := e.State.PendingAction
	if p == nil || p.Type != "trigger_order" || p.PlayerID != e.State.CurrentTurn {
		t.Fatalf("expected a choice for the turn player, got %+v", p)
	}
	if len(p.Candidates) != len(numbers) {
		t.Fatalf("expected sources %v, got %v", numbers, p.Candidates)
	}
	ids := make([]string, 0, len(numbers))
	seen := map[string]bool{}
	for _, number := range numbers {
		for _, choice := range p.Candidates {
			id, _ := choice["instance_id"].(string)
			if choice["number"] == number && id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
				break
			}
		}
	}
	if len(ids) != len(numbers) {
		t.Fatalf("missing distinct tokens for %v in %v", numbers, p.Candidates)
	}
	return ids
}

func checkDeathOrderFinished(t *testing.T, e *Engine) {
	t.Helper()
	if e.State.Phase != PhaseMain || e.State.PendingAction != nil || e.State.PendingSpell != nil || len(e.State.PendingActionQueue) != 0 ||
		len(e.deathTriggers) != 0 || len(e.deathQueue) != 0 || e.resolvingDeaths || e.resolutionDepth != 0 || e.triggerBatch != nil {
		t.Fatalf("unfinished death batch: phase=%s pending=%+v depth=%d deaths=%d triggers=%d", e.State.Phase, e.State.PendingAction, e.resolutionDepth, len(e.deathQueue), len(e.deathTriggers))
	}
}

func TestManualDeathOrderAcrossBothBoardsWaitsForTheChosenOwner(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(map[bool]string{false: "automatic", true: "manual"}[manual], func(t *testing.T) {
			e := setupEffectTest(t)
			e.SetManualTriggerOrder(0, manual)
			e.SetManualTriggerOrder(1, !manual)
			a, d := e.State.Players[0], e.State.Players[1]
			husk := placeUnit(baseCard(t, "1621002"), 0, 0, 0, e)
			hunter := placeUnit(baseCard(t, "1621112"), 1, 0, 0, e)
			before, life := a.Elements["无"], a.Hero.CurrentLife
			source := readySkill(baseCard(t, "3221006"), 0)
			e.beginResolution()
			for _, unit := range []*CardInstance{hunter, husk} {
				e.ApplyDamage(DamageRequest{Kind: "spell", Source: source, Spell: source.Card, Amount: 1, Target: unit})
			}
			e.endResolution()
			if a.graveyardCard(husk.InstanceID) == nil || d.graveyardCard(hunter.InstanceID) == nil || a.Units[0][0] != nil || d.Units[0][0] != nil {
				t.Fatal("all casualties must leave both boards before any trigger is chosen")
			}
			if manual {
				ids := deathOrderTokens(t, e, "1621112", "1621002")
				if a.Elements["无"] != before {
					t.Fatal("a deathrattle ran before sorting")
				}
				resolvePendingSelection(t, e, 0, ids...)
				if a.Elements["无"] != before || len(e.State.PendingActionQueue) != 0 {
					t.Fatal("later deathrattles must wait for the hunter's target")
				}
			} else if a.Elements["无"] != before+1 {
				t.Fatal("the inactive player's manual setting must not override the stable active-player-first order")
			}
			if p := e.State.PendingAction; p == nil || p.PlayerID != 1 || p.Type != "whisper_elf_hunter_damage" {
				t.Fatal("the chosen deathrattle still belongs to the hunter's owner")
			}
			resolvePendingSelection(t, e, 1, a.Hero.InstanceID)
			if a.Elements["无"] != before+1 || a.Hero.CurrentLife != life-1 {
				t.Fatal("each deathrattle must finish exactly once")
			}
			checkDeathOrderFinished(t, e)
		})
	}
}

func TestManualDeathOrderSpellLethalPriorityAndAttachedDeathrattle(t *testing.T) {
	for _, mode := range []string{"nonlethal", "hero killed in spell batch", "first attached effect wins"} {
		t.Run(mode, func(t *testing.T) {
			e := setupEffectTest(t)
			e.SetManualTriggerOrder(0, true)
			a, d := e.State.Players[0], e.State.Players[1]
			setAllElements(a, 10)
			a.Skills[0] = readySkill(baseCard(t, "3221006"), 0)
			dead := placeUnit(baseCard(t, "1621112"), 1, 1, 0, e)
			dead.AddAttachedBehavior(AttachedDeathrattleDamageEnemyHero{Amount: 1})
			if mode == "hero killed in spell batch" {
				d.Hero.CurrentLife = 1
			}
			if mode == "first attached effect wins" {
				a.Hero.CurrentLife = 1
			}
			life := a.Hero.CurrentLife
			if err := e.HandleAction(0, duelWinterAttack(a.Skills[0])); err != nil {
				t.Fatal(err)
			}
			first := len(e.log)
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			clean := d.graveyardCard(dead.InstanceID)
			if clean == nil || len(clean.AttachedBehaviors) != 0 {
				t.Fatal("the clean graveyard instance must not retain attached abilities")
			}
			if mode == "hero killed in spell batch" {
				if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || e.State.PendingAction != nil || a.Hero.CurrentLife != life || hasEvent(e.log[first:], "pending_action", "trigger_order") {
					t.Fatal("lethal damage must end the game without exposing any deathrattle order")
				}
				return
			}
			ids := deathOrderTokens(t, e, "1621112", "1621112")
			label, _ := e.State.PendingAction.Candidates[0]["effect_label"].(string)
			if !strings.Contains(label, "伤害") {
				ids[0], ids[1] = ids[1], ids[0]
			}
			resolvePendingSelection(t, e, 0, ids...)
			if a.Hero.CurrentLife != life-1 {
				t.Fatal("the attached deathrattle should be independently selectable and resolve first")
			}
			if mode == "first attached effect wins" {
				if e.State.Phase != PhaseGameOver || e.State.Winner != 1 || e.State.PendingAction != nil || hasEvent(e.log[first:], "pending_action", "whisper_elf_hunter_damage") {
					t.Fatal("a lethal first trigger must suppress all later choices")
				}
				return
			}
			if p := e.State.PendingAction; p == nil || p.Type != "whisper_elf_hunter_damage" || p.PlayerID != 1 {
				t.Fatal("missing printed deathrattle")
			}
			resolvePendingSelection(t, e, 1, a.Hero.InstanceID)
			if a.Hero.CurrentLife != life-2 {
				t.Fatal("lost or repeated a deathrattle")
			}
			checkDeathOrderFinished(t, e)
		})
	}
}

func TestManualDeathOrderFinishesSiblingsBeforeNextBatch(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(0, true)
	a, d := e.State.Players[0], e.State.Players[1]
	hunter := placeUnit(baseCard(t, "1621112"), 1, 0, 0, e)
	husk := placeUnit(baseCard(t, "1621002"), 1, 1, 0, e)
	next := placeUnit(baseCard(t, "1121014"), 0, 0, 0, e)
	next.AddAttachedBehavior(AttachedDeathrattleDamageEnemyHero{Amount: 1})
	start, life := d.Elements["无"], d.Hero.CurrentLife
	e.beginResolution()
	e.destroyUnit(hunter, 1)
	e.destroyUnit(husk, 1)
	e.endResolution()
	resolvePendingSelection(t, e, 0, deathOrderTokens(t, e, "1621112", "1621002")...)
	resolvePendingSelection(t, e, 1, next.InstanceID)
	if d.Elements["无"] != start+1 || a.graveyardCard(next.InstanceID) == nil || d.Hero.CurrentLife != life {
		t.Fatal("the prior group's second effect must finish before the new death group")
	}
	resolvePendingSelection(t, e, 0, deathOrderTokens(t, e, "1121014", "1121014")...)
	if p := e.State.PendingAction; p == nil || p.Type != "firethorn_death_burn" || d.Hero.CurrentLife != life {
		t.Fatal("the second batch should pause in its first effect")
	}
	resolvePendingSelection(t, e, 0, d.Hero.InstanceID)
	if d.Hero.Statuses[StatusBurn] != 1 || d.Hero.CurrentLife != life-1 {
		t.Fatal("the second death batch did not resume")
	}
	checkDeathOrderFinished(t, e)
}

func TestManualDevourCombinesEntryDeathAndFieldObservers(t *testing.T) {
	for _, mode := range []string{"paid", "revive", "automatic"} {
		t.Run(mode, func(t *testing.T) {
			e := setupEffectTest(t)
			e.SetManualTriggerOrder(0, mode != "automatic")
			p := e.State.Players[0]
			general := placeUnit(baseCard(t, "1111002"), 1, 0, 0, e)
			executor := placeUnit(baseCard(t, "1611002"), 0, 2, 0, e)
			firethorn := placeUnit(baseCard(t, "1121014"), 0, 0, 0, e)
			setElementsGain(firethorn, map[string]int{"火": 3})
			dragon := NewCardInstance(baseCard(t, "1111001"), 0, 1)
			if mode == "revive" {
				e.addToGraveyard(0, dragon)
				if !e.reviveCompanionFromGraveyardWithLifeAtPosition(0, dragon.InstanceID, 1, false, Position{Col: 0, Row: 0}) {
					t.Fatal("cannot start revival")
				}
				resolvePendingSelection(t, e, 0, firethorn.InstanceID)
			} else {
				p.Hand = []*CardInstance{dragon}
				p.GainElements(dragon.Card.ElementsCost)
				if err := e.HandleAction(0, devourAction(dragon, firethorn.InstanceID)); err != nil {
					t.Fatal(err)
				}
			}
			if p.Units[0][0] != dragon || p.graveyardCard(firethorn.InstanceID) == nil {
				t.Fatal("devour costs and entry must be committed before their triggers")
			}
			if mode == "automatic" {
				if len(dragon.BoundSkills) != 1 || dragon.Statuses[StatusPetrify] != 2 || executor.Statuses["暗影标记"] != 1 {
					t.Fatal("default order must keep the original entry before the enemy observer and devour triggers")
				}
			} else {
				if len(dragon.BoundSkills) != 0 || dragon.Statuses[StatusPetrify] != 0 || executor.Statuses["暗影标记"] != 0 {
					t.Fatal("the ordering choice cannot run a trigger in advance")
				}
				resolvePendingSelection(t, e, 0, deathOrderTokens(t, e, "1121014", "1611002", "1111002", "1111001")...)
				if executor.Statuses["暗影标记"] != 0 || dragon.Statuses[StatusPetrify] != 0 {
					t.Fatal("later effects must wait for Firethorn's target")
				}
			}
			if p := e.State.PendingAction; p == nil || p.Type != "firethorn_death_burn" {
				t.Fatal("missing Firethorn target choice")
			}
			resolvePendingSelection(t, e, 0, general.InstanceID)
			if general.Statuses[StatusBurn] != 1 || executor.Statuses["暗影标记"] != 1 || dragon.Statuses[StatusPetrify] != 2 {
				t.Fatal("lost an entry or devour observer")
			}
			if mode != "automatic" && len(dragon.BoundSkills) != 0 {
				t.Fatal("a petrified source cannot resolve its later binding ability")
			}
			checkDeathOrderFinished(t, e)
		})
	}
}

func TestManualCoffinSortsOnlyPrintedAndAttachedDeathrattles(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(0, true)
	p := e.State.Players[0]
	p.Skills[0] = readySkill(baseCard(t, "3621008"), 0)
	coffin := NewCardInstance(baseCard(t, "2621108"), 0, 1)
	hunter, husk := NewCardInstance(baseCard(t, "1621112"), 0, 1), NewCardInstance(baseCard(t, "1621002"), 0, 1)
	p.Hand = []*CardInstance{husk, hunter}
	before := p.Elements["无"]
	e.triggerEffects(TriggerOnEnter, coffin, nil, nil)
	resolvePendingSelection(t, e, 0, husk.InstanceID, hunter.InstanceID)
	resolvePendingSelection(t, e, 0, deathOrderTokens(t, e, "1621112", "1621002")...)
	if p.Elements["无"] != before || len(p.Hand) != 0 {
		t.Fatal("both cards must have been discarded, with the husk effect still waiting")
	}
	resolvePendingSelection(t, e, 0, e.State.Players[1].Hero.InstanceID)
	if p.Elements["无"] != before+1 || p.Skills[0].PowerBonus != 0 {
		t.Fatal("hand discards should invoke deathrattles but not field death observers")
	}
	checkDeathOrderFinished(t, e)
}
