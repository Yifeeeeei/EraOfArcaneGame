package bot

import (
	"encoding/json"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"os"
	"testing"
)

func dawnScenario(t *testing.T) (*game.Engine, *Policy) {
	t.Helper()
	e, policies := profileFixture(t, DawnProfileID, ProfileID, 23)
	e.State.Phase, e.State.CurrentTurn, e.State.TurnNumber = game.PhaseMain, 0, 2
	for _, p := range e.State.Players {
		p.Hand, p.SkillPool, p.Deck = nil, nil, nil
		clear(p.Elements)
	}
	return e, policies[0]
}

func dawnTestCard(number string, player int) *game.CardInstance {
	return game.NewCardInstance(cards.PlayableCardDB[number], player, 1)
}

func playDawnDecision(t *testing.T, e *game.Engine, p *Policy, player int, wantAction string) Decision {
	t.Helper()
	d := next(t, e, p, player)
	if d.Action.Action != wantAction {
		t.Fatalf("want %s, got %+v", wantAction, d)
	}
	if err := e.HandleAction(player, d.Action); err != nil {
		t.Fatalf("%s: %v", d.Reason, err)
	}
	p.Accept()
	return d
}

func TestDawnShelterUsesCurrentLearnAndCastCosts(t *testing.T) {
	e, _ := dawnScenario(t)
	e.State.Players[0].SkillPool = []*game.CardInstance{dawnTestCard(dawnShelter, 0)}
	raw, err := json.Marshal(e.GetStateForPlayer(0))
	if err != nil {
		t.Fatal(err)
	}
	var d dawnPosition
	if err := json.Unmarshal(raw, &d.state); err != nil {
		t.Fatal(err)
	}
	d.You.Units[0][0] = &card{Number: dawnPegasus, Type: "伙伴", Life: 1, Statuses: map[string]int{game.StatusBurn: 1}}
	c := dawnFind(d.You.Pool, dawnShelter)
	if c == nil || c.LearnCost["光"] != 1 || c.AttackCost["光"] != 2 {
		t.Fatalf("missing projected shelter costs: %+v", c)
	}
	d.available = dawnLight(2)
	if d.skillValue(c) != 0 {
		t.Fatal("two light cannot pay for learning and casting shelter")
	}
	d.available = dawnLight(3)
	if d.skillValue(c) == 0 {
		t.Fatal("three light should allow learning and casting to protect the pegasus")
	}
}

func TestDawnProfileFollowsOfficialCatalog(t *testing.T) {
	raw, err := os.ReadFile("../../web/assets/preconstructed-decks.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Revision string
		Decks    []struct{ ID, DeckCode string }
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	for _, entry := range catalog.Decks {
		if entry.ID == "王权纷争/破晓光" {
			profile, err := LookupProfile(DawnProfileID)
			if err != nil || profile.DeckCode != entry.DeckCode || profile.DeckRevision != catalog.Revision {
				t.Fatalf("pinned precon differs from catalog: %v", err)
			}
			return
		}
	}
	t.Fatal("missing Dawn precon")
}

func TestDawnOpeningSequences(t *testing.T) {
	t.Run("first earns a second companion", func(t *testing.T) {
		e, p := dawnScenario(t)
		e.State.TurnNumber, e.State.IsFirstTurn = 1, true
		owner := e.State.Players[0]
		owner.SkillPool = []*game.CardInstance{dawnTestCard(dawnSpell, 0)}
		owner.Hand = []*game.CardInstance{dawnTestCard(dawnTwins, 0)}
		playDawnDecision(t, e, p, 0, "consume")
		playDawnDecision(t, e, p, 0, "summon")
		playDawnDecision(t, e, p, 0, "end_turn")
		if err := e.HandleAction(1, action("end_turn", nil)); err != nil {
			t.Fatal(err)
		}
		playDawnDecision(t, e, p, 0, "consume")
		playDawnDecision(t, e, p, 0, "learn_skill")
		playDawnDecision(t, e, p, 0, "summon")
		if skill := owner.Skills[0]; skill == nil || skill.PowerBonus != 1 {
			t.Fatalf("only the later twin should contribute to Dawn: %+v", skill)
		}
	})
	t.Run("second learns and summons in the same turn", func(t *testing.T) {
		e, p := dawnScenario(t)
		e.State.TurnNumber, e.State.FirstPlayer = 1, 1
		owner := e.State.Players[0]
		owner.SkillPool = []*game.CardInstance{dawnTestCard(dawnSpell, 0)}
		owner.Hand = []*game.CardInstance{dawnTestCard(dawnTwins, 0)}
		playDawnDecision(t, e, p, 0, "consume")
		playDawnDecision(t, e, p, 0, "learn_skill")
		playDawnDecision(t, e, p, 0, "summon")
		if skill := owner.Skills[0]; skill == nil || skill.PowerBonus != 1 {
			t.Fatalf("the first twin should contribute to Dawn: %+v", skill)
		}
	})
}

func TestDawnArchmageDefaultsToAttackAndOnlySpendsPowerOnAnImmediateSwing(t *testing.T) {
	for _, tc := range []struct {
		name             string
		power, light, hp int
		defense          bool
		want             string
	}{
		{"insufficient remaining light", 5, 9, 1, false, "attack"},
		{"one damage to a healthy hero", 5, 10, 6, false, "attack"},
		{"immediate exact lethal", 5, 10, 1, false, "power"},
		{"already lethal", 8, 10, 1, false, "attack"},
		{"can break equal defense", 8, 10, 1, true, "power"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, p := dawnScenario(t)
			own, enemy := e.State.Players[0], e.State.Players[1]
			own.Hero.IsHorizontal = true
			own.Elements[model.ElementLight] = tc.light
			enemy.Hero.CurrentLife = tc.hp
			if tc.defense {
				defense := put(t, e, dawnMoon, 1, 0, 0)
				defense.PowerBonus = 3
				enemy.Elements[model.ElementLight] = 2
			}
			dawn := put(t, e, dawnSpell, 0, 0, 0)
			dawn.PowerBonus = tc.power - 1
			mage := dawnTestCard(dawnArchmage, 0)
			own.Hand = []*game.CardInstance{mage}
			if err := e.HandleAction(0, action("summon", map[string]any{"instance_id": mage.InstanceID, "col": 0, "row": 0})); err != nil {
				t.Fatal(err)
			}
			playDawnDecision(t, e, p, 0, "resolve_action")
			move := playDawnDecision(t, e, p, 0, "resolve_action")
			if chosen := move.Action.Data["selected"].([]any)[0]; chosen != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, move)
			}
			if tc.want == "power" {
				playDawnDecision(t, e, p, 0, "cast_spell")
			} else if dawn.AttackBonus != 1 {
				t.Fatal("attack choice did not increase Dawn's attack")
			}
		})
	}
}

func TestDawnFullBoardChecksAllThreePaymentsBeforeClearingFriendlySlot(t *testing.T) {
	for _, light := range []int{11, 12} {
		t.Run(map[int]string{11: "cannot continue", 12: "complete sequence"}[light], func(t *testing.T) {
			e, p := dawnScenario(t)
			own, enemy := e.State.Players[0], e.State.Players[1]
			dawn := put(t, e, dawnSpell, 0, 0, 0)
			dawn.PowerBonus = 4
			moon := dawnTestCard(dawnMoon, 0)
			moon.IsHorizontal = false
			own.Skills[1] = moon
			for row := 0; row < 3; row++ {
				for col := 0; col < 3; col++ {
					unit := own.Units[col][row]
					if unit == nil {
						unit = put(t, e, dawnPony, 0, col, row)
					}
					unit.IsHorizontal = true
				}
			}
			put(t, e, dawnTwin, 0, 0, 0).IsHorizontal = true
			companion := put(t, e, "1121005", 1, 0, 0)
			companion.CurrentLife = 3
			enemy.Hero.CurrentLife = 1
			own.Elements[model.ElementLight] = light
			mage := dawnTestCard(dawnArchmage, 0)
			own.Hand = []*game.CardInstance{mage}
			if light == 11 {
				playDawnDecision(t, e, p, 0, "end_turn")
				return
			}
			d := playDawnDecision(t, e, p, 0, "cast_spell")
			if d.Action.Data["target_owner"] != float64(0) || own.Units[0][0] != nil || enemy.Units[0][0] != companion {
				t.Fatalf("self-clear used the wrong side: %+v", d)
			}
			playDawnDecision(t, e, p, 0, "summon")
			playDawnDecision(t, e, p, 0, "resolve_action")
			choice := playDawnDecision(t, e, p, 0, "resolve_action")
			if choice.Action.Data["selected"].([]any)[0] != "power" {
				t.Fatalf("did not finish reserved attack: %+v", choice)
			}
			playDawnDecision(t, e, p, 0, "cast_spell")
		})
	}
}

func TestDawnReservesManaForSecondStrike(t *testing.T) {
	e, p := dawnScenario(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	own.Hero.IsHorizontal = true
	dawn := put(t, e, dawnSpell, 0, 0, 0)
	dawn.PowerBonus, dawn.AttackBonus, dawn.IsHorizontal = 8, 1, true
	mage := put(t, e, dawnSunwheel, 0, 0, 0)
	mage.IsHorizontal = true
	enemy.Hero.CurrentLife = 2
	own.Elements[model.ElementLight] = 2
	if d := next(t, e, p, 0); d.Action.Action == "use_ability" {
		t.Fatalf("spent reset without the second cast: %+v", d)
	}
	own.Elements[model.ElementLight] = 3
	playDawnDecision(t, e, p, 0, "use_ability")
	playDawnDecision(t, e, p, 0, "resolve_action")
	playDawnDecision(t, e, p, 0, "cast_spell")
}

func TestDawnThresholdAndMatchingAttributeAttack(t *testing.T) {
	e, p := dawnScenario(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	dawn := put(t, e, dawnSpell, 0, 0, 0)
	dawn.PowerBonus, dawn.AttackBonus = 7, 1
	own.Elements[model.ElementLight] = 3
	front := put(t, e, "1121005", 1, 0, 0)
	rear := put(t, e, "1121005", 1, 2, 2)
	front.CurrentLife, rear.CurrentLife, enemy.Hero.CurrentLife = 2, 2, 2
	if d := next(t, e, p, 0); d.Action.Action == "cast_spell" {
		t.Fatalf("Dawn attacked with 8 power: %+v", d)
	}
	dawn.PowerBonus++
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if number(d.Action.Data["target_row"]) != 0 || number(d.Action.Data["target_col"]) != 0 {
		t.Fatalf("chose the wrong legal start of the group: %+v", d)
	}
	if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
		t.Fatal(err)
	}
	if e.State.Winner != 0 || rear.CurrentLife > 0 {
		t.Fatal("matching rear companion and hero were not hit together")
	}
}

func TestDawnRevisedPrecon(t *testing.T) {
	t.Run("second mage still has a reset", func(t *testing.T) {
		e, p := dawnScenario(t)
		own := e.State.Players[0]
		dawn := put(t, e, dawnSpell, 0, 0, 0)
		dawn.PowerBonus, dawn.IsHorizontal = 8, true
		put(t, e, dawnSunwheel, 0, 0, 0).UltimateUsed = true
		second := put(t, e, dawnSunwheel, 0, 2, 2)
		own.Elements["光"] = 3
		playDawnDecision(t, e, p, 0, "use_ability")
		playDawnDecision(t, e, p, 0, "resolve_action")
		if !second.UltimateUsed || dawn.IsHorizontal {
			t.Fatal("missed the unused Sunwheel")
		}
		playDawnDecision(t, e, p, 0, "cast_spell")
	})
	t.Run("equip before hitting several targets", func(t *testing.T) {
		e, p := dawnScenario(t)
		own := e.State.Players[0]
		own.Hand = []*game.CardInstance{dawnTestCard(dawnCrystal, 0)}
		own.Elements["光"] = 8
		put(t, e, dawnSpell, 0, 0, 0).PowerBonus = 8
		put(t, e, "1121005", 1, 0, 0)
		playDawnDecision(t, e, p, 0, "equip")
		playDawnDecision(t, e, p, 0, "cast_spell")
	})
	for _, number := range []string{dawnUnity, dawnReturn} {
		t.Run(number, func(t *testing.T) {
			e, p := dawnScenario(t)
			own, enemy := e.State.Players[0], e.State.Players[1]
			for col := 0; col < 3; col++ {
				for row := 0; row < 3; row++ {
					if own.Units[col][row] == nil {
						put(t, e, dawnPony, 0, col, row).IsHorizontal = true
					}
				}
			}
			own.Hero.IsHorizontal = true
			a := put(t, e, "1121005", 1, 0, 0)
			b := put(t, e, "1121005", 1, 0, 1)
			a.CurrentLife, b.CurrentLife = 1, 1
			if number == dawnUnity {
				own.Hand = []*game.CardInstance{dawnTestCard(number, 0)}
				playDawnDecision(t, e, p, 0, "use_item")
			} else {
				own.SkillPool = []*game.CardInstance{dawnTestCard(number, 0)}
				own.Elements["光"] = 5
				playDawnDecision(t, e, p, 0, "learn_skill")
				if !own.Skills[0].IsHorizontal {
					t.Fatal("expected Returning Heart to be tapped on learning")
				}
				for _, player := range []int{0, 1} {
					if err := e.HandleAction(player, action("end_turn", nil)); err != nil {
						t.Fatal(err)
					}
				}
				own.Elements["光"] = 4
				playDawnDecision(t, e, p, 0, "cast_spell")
			}
			before := enemy.Hero.CurrentLife
			if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
				t.Fatal(err)
			}
			if a.CurrentLife > 0 || b.CurrentLife > 0 || enemy.Hero.CurrentLife >= before {
				t.Fatal("formation missed part of the target group")
			}
		})
	}
}

func TestDawnUsesMoonOnHitWithOutstandingBurn(t *testing.T) {
	e, p := dawnScenario(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	own.Hero.CurrentLife, own.Hero.Statuses[game.StatusBurn] = 2, 1
	own.Elements[model.ElementLight] = 2
	moon := put(t, e, dawnMoon, 0, 0, 0)
	e.State.CurrentTurn = 1
	enemy.Elements[model.ElementFire] = 6
	spell := put(t, e, "3121001", 1, 0, 0)
	spell.PowerBonus = 6 - spell.Card.Power
	if err := e.HandleAction(1, dawnCast(&card{ID: spell.InstanceID}, game.DecisionTarget{Type: "unit", Position: *own.Hero.Position}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	d := playDawnDecision(t, e, p, 0, "defend")
	if d.Action.Data["skill_ids"].([]any)[0] != moon.InstanceID || own.Hero.CurrentLife != 2 {
		t.Fatalf("Moon did not block the equal-power hit: %+v", d)
	}
}

func TestDawnRebirthPreloadsBothCosts(t *testing.T) {
	e, p := dawnScenario(t)
	own := e.State.Players[0]
	put(t, e, dawnSpell, 0, 0, 0)
	put(t, e, dawnDog, 0, 0, 0).IsHorizontal = true
	mage := dawnTestCard(dawnArchmage, 0)
	own.Graveyard = []*game.CardInstance{mage}
	own.Hand = []*game.CardInstance{dawnTestCard(dawnRebirth, 0)}
	own.Elements[model.ElementLight] = 4
	playDawnDecision(t, e, p, 0, "consume")
	playDawnDecision(t, e, p, 0, "use_item")
	playDawnDecision(t, e, p, 0, "resolve_action")
	playDawnDecision(t, e, p, 0, "resolve_action")
	if mage.Position == nil || own.Units[mage.Position.Col][mage.Position.Row] != mage || own.Elements[model.ElementLight] != 0 {
		t.Fatal("did not pay for and revive the planned companion")
	}
	if mage.Position.Row != 0 {
		t.Fatalf("revived Archmage should occupy the front row, position=%v", mage.Position)
	}
}

func TestDawnSummonsArchmageAtFrontUnlessLoadIsNeeded(t *testing.T) {
	for _, tc := range []struct {
		name       string
		pegasus    bool
		lethal     bool
		extraLight bool
		wantFront  bool
	}{
		{name: "front to threaten and trade", lethal: true, wantFront: true},
		{name: "front when its load is safe", pegasus: true, wantFront: true},
		{name: "front when other sources can fund Pegasus", pegasus: true, lethal: true, extraLight: true, wantFront: true},
		{name: "rear when losing its load prevents summoning Pegasus", pegasus: true, lethal: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, p := dawnScenario(t)
			own := e.State.Players[0]
			put(t, e, dawnSpell, 0, 0, 0)
			put(t, e, dawnDog, 0, 0, 0)
			if tc.extraLight {
				put(t, e, dawnPony, 0, 0, 1)
			}
			enemy := put(t, e, "1121008", 1, 0, 0)
			enemy.IsHorizontal = !tc.lethal
			put(t, e, "3121001", 1, 0, 0)
			e.State.Players[1].Elements[model.ElementFire] = 1
			mage := dawnTestCard(dawnArchmage, 0)
			own.Hand = []*game.CardInstance{mage}
			if tc.pegasus {
				own.Hand = append(own.Hand, dawnTestCard(dawnPegasus, 0))
			}
			own.Elements[model.ElementLight] = 7

			// Isolate placement from the learned choice between the two
			// summons. The Archmage is the already planned follow-up here.
			p.turn, p.dawnFollowUp = e.State.TurnNumber, mage.InstanceID
			playDawnDecision(t, e, p, 0, "summon")
			if mage.Position == nil || (mage.Position.Row == 0) != tc.wantFront {
				t.Fatalf("expected Archmage on front row=%v, position=%v", tc.wantFront, mage.Position)
			}
		})
	}
}

func TestDawnArchmageCanCloseWithDirectAttack(t *testing.T) {
	e, p := dawnScenario(t)
	mage := put(t, e, dawnArchmage, 0, 0, 0)
	e.State.Players[1].Hero.CurrentLife = 2
	d := playDawnDecision(t, e, p, 0, "attack")
	if d.Action.Data["attacker_id"] != mage.InstanceID || e.State.Winner != 0 {
		t.Fatalf("direct lethal did not resolve: %+v", d)
	}
}

func TestDawnRuneUsesTheActualHitWindow(t *testing.T) {
	e, p := dawnScenario(t)
	own, enemy := e.State.Players[0], e.State.Players[1]
	rune := dawnTestCard(dawnRune, 0)
	own.Hand = []*game.CardInstance{rune}
	if err := e.HandleAction(0, action("use_item", map[string]any{"instance_id": rune.InstanceID})); err != nil {
		t.Fatal(err)
	}
	own.Hero.CurrentLife = 1
	own.Elements[model.ElementLight] = 2
	e.State.CurrentTurn = 1
	enemy.Elements[model.ElementFire] = 6
	spell := put(t, e, "3121001", 1, 0, 0)
	spell.PowerBonus = 9 - spell.Card.Power
	pos := own.Hero.Position
	if err := e.HandleAction(1, dawnCast(&card{ID: spell.InstanceID}, game.DecisionTarget{Type: "unit", Position: *pos}, nil, nil)); err != nil {
		t.Fatal(err)
	}
	playDawnDecision(t, e, p, 0, "no_defend")
	if e.State.PendingAction == nil || e.State.PendingAction.Type != "counter_trigger" {
		t.Fatal("the hit did not offer the rune")
	}
	move := playDawnDecision(t, e, p, 0, "resolve_action")
	if len(move.Action.Data["selected"].([]any)) != 1 || own.Hero.CurrentLife != 1 || rune.IsSetCounter {
		t.Fatalf("lethal hit was not cancelled: %+v", move)
	}
}
