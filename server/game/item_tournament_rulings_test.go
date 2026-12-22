package game

import "testing"

func TestItemBloodRoseSelectsOnlySlottedSpells(t *testing.T) {
	for _, tc := range []struct {
		number, prompt string
		owner          int
	}{
		{"2421104", "blood_rose_contract_spell", 0},
		{"2621102", "blood_rose_curse_spell", 1},
	} {
		t.Run(tc.number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p, owner := e.State.Players[0], e.State.Players[tc.owner]
			host := placeUnit(baseCard(t, "1421101"), tc.owner, 0, 0, e)
			other := placeUnit(baseCard(t, "1021013"), tc.owner, 0, 1, e)
			bound := readySkill(baseCard(t, "3121001"), tc.owner)
			other.BoundSkills = []*CardInstance{bound}
			learned := readySkill(baseCard(t, "3421001"), tc.owner)
			sorcery := readySkill(baseCard(t, "3021005"), tc.owner)
			owner.Skills[0], owner.Skills[1] = learned, sorcery
			item := NewCardInstance(baseCard(t, tc.number), 0, 1)
			p.Hand = []*CardInstance{item}
			p.Elements = cloneElements(item.Card.ElementsCost)
			if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": item.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			requireSingleItemTarget(t, e, tc.prompt, learned)
			resolvePendingSelection(t, e, 0, learned.InstanceID)
			resolvePendingSelection(t, e, tc.owner, host.InstanceID)
			if owner.Skills[0] != nil || owner.Skills[1] != sorcery || len(host.BoundSkills) != 1 || host.BoundSkills[0] != learned ||
				len(other.BoundSkills) != 1 || other.BoundSkills[0] != bound {
				t.Fatal("blood rose must transfer only the selected spell from its skill slot")
			}
		})
	}
}

func TestItemDragIntoAbyssAfterSacrificeAndDevour(t *testing.T) {
	for _, cause := range []string{DeathCauseSacrifice, DeathCauseDevour} {
		for _, damaged := range []bool{true, false} {
			label := cause + "/undamaged"
			if damaged {
				label = cause + "/damaged"
			}
			t.Run(label, func(t *testing.T) {
				e := setupReportedBugEngine(t)
				p := e.State.Players[0]
				setAllElements(p, 10)
				counter := NewCardInstance(baseCard(t, "2621010"), 0, 1)
				p.Hand = []*CardInstance{counter}
				if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": counter.InstanceID}}); err != nil {
					t.Fatal(err)
				}
				victim := placeUnit(baseCard(t, "1621008"), 0, 0, 0, e)
				visible := placeUnit(baseCard(t, "1021013"), 1, 0, 0, e)
				hidden := placeUnit(baseCard(t, "1021013"), 1, 1, 0, e)
				hidden.Statuses[StatusStealth] = 1
				back := placeUnit(baseCard(t, "1021013"), 1, 0, 1, e)
				if damaged {
					for range 2 {
						e.dealDamageWithExtra(victim, 1, 0, map[string]any{"damage_source": "spell", "attacker": 1})
					}
				}
				if cause == DeathCauseDevour {
					child := NewCardInstance(baseCard(t, "1621108"), 0, 1)
					p.Hand = []*CardInstance{child}
					if err := e.HandleAction(0, ActionMessage{Action: "summon", Data: map[string]any{
						"instance_id": child.InstanceID, "col": 2, "row": 1, "devour_ids": []any{victim.InstanceID},
					}}); err != nil {
						t.Fatal(err)
					}
				} else {
					contract := NewCardInstance(baseCard(t, "2611002"), 0, 1)
					p.Hand = []*CardInstance{contract}
					target := placeUnit(baseCard(t, "1621008"), 1, 2, 0, e)
					target.CurrentLife = victim.CurrentLife
					if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": contract.InstanceID}}); err != nil {
						t.Fatal(err)
					}
					resolvePendingSelection(t, e, 0, victim.InstanceID)
					resolvePendingSelection(t, e, 0, target.InstanceID)
				}
				if len(p.Graveyard) == 0 || !sameCardInstance(p.Graveyard[0], victim) {
					t.Fatal("the companion should have died")
				}
				if !damaged {
					if e.State.PendingAction != nil || p.Equipment[0] != counter || !counter.IsSetCounter {
						t.Fatal("death without damage this turn must not trigger drag into abyss")
					}
					return
				}
				requireSingleItemTarget(t, e, "counter_trigger", counter)
				resolvePendingSelection(t, e, 0, counter.InstanceID)
				requireSingleItemTarget(t, e, "drag_into_abyss_target", visible)
				resolvePendingSelection(t, e, 0, visible.InstanceID)
				if visible.CurrentLife != visible.Card.Life-2 || hidden.CurrentLife != hidden.Card.Life || back.CurrentLife != back.Card.Life {
					t.Fatal("only the visible target in range takes both points of earlier damage")
				}
			})
		}
	}
}
