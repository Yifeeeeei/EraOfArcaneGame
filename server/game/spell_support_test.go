package game

import (
	"testing"

	"eraofarcane/model"
)

func TestZeroPrintedPowerUsesActualSpellContribution(t *testing.T) {
	for _, number := range []string{"2521111", "2221110", "3011101"} {
		for _, role := range []skillPurpose{skillPurposeAttackBoost, skillPurposeDefend, skillPurposeDefenseBoost} {
			t.Run(number+"/"+string(role), func(t *testing.T) {
				e, fire := displaySpellDuel(t, "3121001")
				p := e.State.Players[0]
				card := readySkill(baseCard(t, number), 0)
				if card.Card.IsSkill() {
					p.Skills[1] = card
				} else {
					p.Hand = []*CardInstance{card}
				}
				p.Elements = map[string]int{model.ElementLight: 4, model.ElementFire: 2, model.ElementWater: 5, model.ElementArcane: 7}
				p.SpellsCastThisTurn = map[string]int{model.ElementWater: 2}
				for _, num := range []string{"1021001", "1021002", "1121001"} {
					p.Deck = append(p.Deck, e.newCardInstance(baseCard(t, num), 0, 1))
				}
				support := placeUnit(baseCard(t, "1521001"), 0, 0, 0, e)
				support.CurrentLife = 4
				support.IsHorizontal = true
				setElementsGain(support, map[string]int{model.ElementLight: 2})
				placeUnit(baseCard(t, "1021001"), 1, 0, 0, e)
				defending := role != skillPurposeAttackBoost
				action := modifierAttack(fire)
				want := 6
				if number == "3011101" {
					want = 2
				}
				if defending {
					e.State.CurrentTurn = 1
					enemy := readySkill(baseCard(t, "3121001"), 1)
					e.State.Players[1].Skills[0] = enemy
					if err := e.HandleAction(1, modifierAttack(enemy)); err != nil {
						t.Fatal(err)
					}
					action = ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{fire.InstanceID}}}
				}
				if role == skillPurposeDefend {
					key := "scroll_ids"
					if card.Card.IsSkill() {
						key = "skill_ids"
					}
					action.Data = map[string]any{key: []any{card.InstanceID}}
				} else {
					want += fire.Card.Power
					action.Data["boost_ids"] = []any{card.InstanceID}
				}
				if err := e.HandleAction(0, action); err != nil {
					t.Fatal(err)
				}
				if number == "2521111" {
					q := e.State.PendingAction
					if q == nil || q.Type != "spell_support" || !candidateContains(q.Candidates, support.InstanceID) || len(p.Hand) != 1 || p.Elements[model.ElementLight] != 4 || fire.IsHorizontal {
						t.Fatal("support must precede paying, tapping and moving cards")
					}
					resolvePendingSelection(t, e, 0, support.InstanceID)
					if len(p.Hand) != 0 || p.Elements[model.ElementLight] != 0 || !containsCardInstance(p.Graveyard, card) || !support.IsHorizontal || support.CurrentLife != 4 {
						t.Fatal("support should remain untouched, scroll must be paid once")
					}
				}
				var power any
				if defending {
					power = displaySpellEvent(t, e, "defense_attempt")["defense_power"]
				} else {
					power = displaySpellEvent(t, e, "spell_cast")["power"]
				}
				if power != want {
					t.Fatalf("power=%v want=%d", power, want)
				}
				if !defending {
					if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
						t.Fatal(err)
					}
				}
				if card.spellChoicePowerBonus != 0 {
					t.Fatal("stale support bonus after resolution")
				}
			})
		}
	}
}

func TestGloryRejectsInvalidSupportBeforePayment(t *testing.T) {
	e, fire := displaySpellDuel(t, "3121001")
	p := e.State.Players[0]
	card := NewCardInstance(baseCard(t, "2521111"), 0, 1)
	p.Hand = []*CardInstance{card}
	ally := placeUnit(baseCard(t, "1521001"), 0, 0, 0, e)
	ally.CurrentLife = 3
	setElementsGain(ally, map[string]int{model.ElementLight: 2})
	enemy := placeUnit(baseCard(t, "1521001"), 1, 0, 0, e)
	enemy.CurrentLife = 7
	before := p.Elements[model.ElementLight]
	for _, id := range []string{"", ally.InstanceID, enemy.InstanceID} {
		action := modifierAttack(fire)
		action.Data["boost_ids"] = []any{card.InstanceID}
		action.Data["support_ids"] = map[string]any{card.InstanceID: id}
		if err := e.HandleAction(0, action); err == nil || e.State.PendingAction != nil || fire.IsHorizontal || len(p.Hand) != 1 || p.Elements[model.ElementLight] != before {
			t.Errorf("accepted support %q or charged before valid choice", id)
		}
	}
}
