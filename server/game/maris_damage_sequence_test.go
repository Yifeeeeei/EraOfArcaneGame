package game

import "testing"

func TestPanaceaPWaitsForMarisBeforeHealingAndDrawing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		wounded bool
		lethal  bool
	}{
		{"heal then draw", true, false},
		{"draw only", false, false},
		{"no heal after lethal", true, true},
		{"no draw after lethal", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := displaySpellDuel(t, "3121001")
			p, enemy := e.State.Players[0], e.State.Players[1]
			enemy.Hero = placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
			if tc.lethal {
				enemy.Hero.CurrentLife = 1
			}
			if tc.wounded {
				p.Hero.CurrentLife--
			}
			life, otherLife := p.Hero.CurrentLife, enemy.Hero.CurrentLife
			potion := e.newCardInstance(baseCard(t, "2521107"), 0, 1)
			p.Hand = []*CardInstance{potion}
			p.Deck = []*CardInstance{e.newCardInstance(baseCard(t, "1021001"), 0, 1)}
			if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": potion.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			resolvePendingSelection(t, e, 0, enemy.Hero.InstanceID)
			if choice := e.State.PendingAction; choice == nil || choice.Type != "maris_gain_light" ||
				len(p.Hand) != 0 || len(e.State.PendingActionQueue) != 0 || enemy.Hero.CurrentLife != otherLife {
				t.Fatal("百灵药P型 ran past the incoming damage decision")
			}
			resolvePendingSelection(t, e, 1)
			if enemy.Hero.CurrentLife != otherLife-1 {
				t.Fatal("damage must be applied once before healing or drawing")
			}
			if tc.lethal {
				if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || p.Hero.CurrentLife != life ||
					len(p.Hand) != 0 || e.State.PendingAction != nil {
					t.Fatal("lethal damage must end the duel before healing or drawing")
				}
				return
			}
			if tc.wounded {
				if choice := e.State.PendingAction; choice == nil || choice.Type != "panacea_p_heal" || len(p.Hand) != 0 {
					t.Fatal("expected a healing choice before drawing")
				}
				resolvePendingSelection(t, e, 0, p.Hero.InstanceID)
			}
			if p.Hero.CurrentLife != maxLife(p.Hero) || len(p.Hand) != 1 || e.State.PendingAction != nil {
				t.Fatal("surviving the damage should resume the rest of the item once")
			}
		})
	}
}

func TestCloudFeastWaitsForZenithStoneBeforeSecondDraw(t *testing.T) {
	for _, lethal := range []bool{false, true} {
		e, feast := displaySpellDuel(t, "3321111")
		p, enemy := e.State.Players[0], e.State.Players[1]
		enemy.Hero = placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
		companion := placeUnit(baseCard(t, "1021002"), 1, 2, 1, e)
		if lethal {
			enemy.Hero.CurrentLife = 1
		}
		life := enemy.Hero.CurrentLife
		stone := e.newCardInstance(baseCard(t, "2311101"), 0, 1)
		stone.Statuses[skyCityZenithStoneMarkerStatus] = 4
		p.Equipment[0] = stone
		for i, player := range e.State.Players {
			player.Deck = []*CardInstance{e.newCardInstance(baseCard(t, "1021001"), i, 1)}
		}
		if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
			"instance_id": feast.InstanceID, "target_type": "none",
		}}); err != nil {
			t.Fatal(err)
		}
		resolvePendingSelection(t, e, 0, "player:1")
		if choice := e.State.PendingAction; choice == nil || choice.Type != "maris_gain_light" ||
			enemy.Hero.CurrentLife != life || companion.CurrentLife != 2 || enemy.Hero.Statuses[StatusStun] != 0 ||
			companion.Statuses[StatusStun] != 0 || len(p.Hand) != 0 || len(enemy.Hand) != 1 {
			t.Fatal("the entire front row and the second draw must wait for 玛丽斯")
		}
		resolvePendingSelection(t, e, 1)
		if e.State.PendingAction != nil || enemy.Hero.CurrentLife != life-1 || companion.CurrentLife != 1 {
			t.Fatal("one decision must cover both hits")
		}
		if lethal {
			if e.State.Phase != PhaseGameOver || e.State.Winner != 0 || len(p.Hand) != 0 {
				t.Fatal("the second player must not draw after lethal damage")
			}
		} else if enemy.Hero.Statuses[StatusStun] != 1 || companion.Statuses[StatusStun] != 1 || len(p.Hand) != 1 {
			t.Fatal("stun and second draw must resume on nonlethal damage")
		}
	}
}
