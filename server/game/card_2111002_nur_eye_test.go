package game

import (
	"eraofarcane/model"
	"strconv"
	"testing"
)

func TestFireDamageCarriesItsSourceToFireObservers(t *testing.T) {
	e := setupEffectTest(t)
	p0 := e.State.Players[0]
	eye := e.newCardInstance(baseCard(t, "2111002"), 0, 1)
	p0.Equipment[0] = eye
	insight := placeUnit(baseCard(t, "1121012"), 0, 2, 0, e)
	seed := placeUnit(baseCard(t, "1121111"), 0, 1, 0, e)
	chariot := placeUnit(baseCard(t, "1121104"), 0, 0, 0, e)
	chariot.IsHorizontal = false
	target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	target.CurrentLife = 12
	target.Statuses[StatusBurn] = 1
	hand := len(p0.Hand)
	e.ApplyDamage(DamageRequest{Target: target, Source: e.State.Players[1].Hero, Amount: 1, Kind: "effect"})
	if eye.Statuses[nurEyeFireMark] != 0 || len(p0.Hand) != hand || seed.UltimateUsed {
		t.Fatal("damage from a non-fire card does not become fire damage on a burning target")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "attack", Data: map[string]any{
		"attacker_id": chariot.InstanceID, "target_col": 0, "target_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	if eye.Statuses[nurEyeFireMark] != 1 || len(p0.Hand) != hand+1 || !seed.UltimateUsed {
		t.Fatal("normal fire attacks must feed the Eye, Insight and Fire Seed")
	}
	e.resolveForcedUnitAttack(0, chariot, target, "test")
	(&EffectContext{Engine: e, PlayerID: 0, Source: chariot}).DealDamage(target, 2)
	e.ApplyDamage(DamageRequest{Target: target, Amount: 1, Status: StatusBurn})
	if eye.Statuses[nurEyeFireMark] != 5 || eye.Statuses["火焰标记"] != 5 ||
		len(p0.Hand) != hand+1 || insight.UsedThisTurn != 1 {
		t.Fatalf("forced attacks, each point of fire effect damage and burn should all qualify: %v", eye.Statuses)
	}
}

func TestNurEyePrayerTiersAndLiveSpellStats(t *testing.T) {
	for markers := 0; markers <= 4; markers++ {
		t.Run(strconv.Itoa(markers), func(t *testing.T) {
			e := setupEffectTest(t)
			p0 := e.State.Players[0]
			eye := e.newCardInstance(baseCard(t, "2111002"), 0, 1)
			p0.Equipment[0] = eye
			first := readySkill(baseCard(t, "3121001"), 0)
			second := readySkill(baseCard(t, "3121003"), 0)
			water := readySkill(baseCard(t, "3221002"), 0)
			scroll := e.newCardInstance(baseCard(t, "2121003"), 0, 1)
			p0.Skills[0], p0.Skills[1], p0.Skills[2] = first, second, water
			p0.Hand = append(p0.Hand, scroll)
			target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
			target.CurrentLife = 14
			source := e.newCardInstance(baseCard(t, "1121113"), 0, 1)
			(&EffectContext{Engine: e, PlayerID: 0, Source: source}).DealDamage(target, markers)
			if eye.Statuses[nurEyeFireMark] != markers {
				t.Fatalf("expected one marker per point, got %v", eye.Statuses)
			}
			before := p0.Elements[model.ElementFire]
			e.triggerPrayerAbilities(0)
			if eye.Statuses[nurEyeFireMark] != 0 || eye.Statuses["火焰标记"] != 0 {
				t.Fatalf("prayer should clear marks: %v", eye.Statuses)
			}
			switch markers {
			case 0:
				if p0.Equipment[0] != nil || countCardsByNumber(p0.Graveyard, eye.Card.Number) != 1 {
					t.Fatal("zero markers should destroy the Eye")
				}
			case 1:
				if p0.Elements[model.ElementFire] != before+2 {
					t.Fatal("one marker should award two fire")
				}
			case 2, 3:
				power, attack := 0, 0
				if markers == 2 {
					power = 2
				} else {
					attack = 1
				}
				check := func(card *CardInstance, addPower, addAttack int) {
					t.Helper()
					info := e.cardToInfoForPlayer(p0, card)
					if info["power"] != card.Card.Power+addPower || info["current_attack"] != card.Card.Attack+addAttack {
						t.Fatalf("wrong visible stats for %s: power=%v attack=%v", card.Card.Name, info["power"], info["current_attack"])
					}
				}
				for _, fireSpell := range []*CardInstance{first, second, scroll} {
					check(fireSpell, power, attack)
				}
				check(water, 0, 0)
				setAllElements(p0, 20)
				for _, fireSpell := range []*CardInstance{first, second} {
					if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
						"instance_id": fireSpell.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0,
					}}); err != nil {
						t.Fatal(err)
					}
					if e.State.PendingSpell.TotalPower != fireSpell.Card.Power+power {
						t.Fatal("the prayer power bonus should apply to both casts")
					}
					life := target.CurrentLife
					if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
						t.Fatal(err)
					}
					if life-target.CurrentLife != fireSpell.Card.Attack+attack {
						t.Fatal("the prayer attack bonus should apply to both hits")
					}
				}
				e.clearTemporaryModifiersAtTurnEnd(0)
				check(first, 0, 0)
				check(scroll, 0, 0)
			case 4:
				if choice := e.State.PendingAction; choice == nil || choice.Type != "nur_eye_fire_damage" {
					t.Fatal("four markers should open the damage choice")
				}
				life := target.CurrentLife
				resolvePendingSelection(t, e, 0, target.InstanceID)
				if life-target.CurrentLife != 2 {
					t.Fatal("the chosen unit should receive two fire damage")
				}
				if eye.Statuses[nurEyeFireMark] != 0 || eye.Statuses["火焰标记"] != 0 {
					t.Fatalf("the Eye's own prayer must not charge it: %v", eye.Statuses)
				}
			}
		})
	}
}

func TestNurEyeUsesCurrentManaRangeForEachTarget(t *testing.T) {
	e := setupEffectTest(t)
	p := e.State.Players[0]
	eye := e.newCardInstance(baseCard(t, "2111002"), 0, 1)
	p.Equipment[0] = eye
	eye.Statuses[nurEyeFireMark] = 6
	own := placeUnit(baseCard(t, "1021002"), 0, 0, 2, e)
	own.Statuses[StatusStealth] = 1
	front := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	back := placeUnit(baseCard(t, "1021002"), 1, 0, 2, e)
	lure := placeUnit(baseCard(t, "1021002"), 1, 2, 2, e)
	lure.Statuses["引魔"] = 1
	hidden := placeUnit(baseCard(t, "1021002"), 1, 2, 0, e)
	hidden.Statuses[StatusStealth] = 1
	e.triggerPrayerAbilities(0)
	choice := e.State.PendingAction
	if choice == nil || choice.Type != "nur_eye_fire_damage" {
		t.Fatal("expected a mandatory four-or-more-marker prayer")
	}
	allowed := map[string]bool{}
	for _, c := range choice.Candidates {
		allowed[c["instance_id"].(string)] = true
	}
	if !allowed[p.Hero.InstanceID] || !allowed[own.InstanceID] || !allowed[front.InstanceID] || !allowed[lure.InstanceID] ||
		allowed[hidden.InstanceID] || allowed[back.InstanceID] || allowed[e.State.Players[1].Hero.InstanceID] {
		t.Fatalf("wrong mana range: %+v", allowed)
	}
	for _, invalid := range []*CardInstance{back, hidden} {
		if err := resolvePendingSelectionWithData(e, 0, []string{invalid.InstanceID}, nil); err == nil || e.State.PendingAction != choice {
			t.Fatal("a rejected target must leave the damage choice open")
		}
	}
	life := lure.CurrentLife
	resolvePendingSelection(t, e, 0, lure.InstanceID)
	if life-lure.CurrentLife != 2 || eye.Statuses[nurEyeFireMark] != 0 || eye.Statuses["火焰标记"] != 0 {
		t.Fatalf("the chosen unit must take exactly two damage without refilling the Eye: life=%d marks=%v", lure.CurrentLife, eye.Statuses)
	}
}
