package game

import (
	"eraofarcane/model"
	"testing"
)

func TestBloodSandAtonementAndDevotionContract(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		shield, loss, defense int
		emerald               bool
	}{
		{"one power cannot block after contract damage", 0, 1, 1, false},
		{"two power blocks after contract damage", 0, 1, 2, false},
		{"shield does not absorb contract damage", 1, 1, 1, false},
		{"emerald prevents life loss and power gain", 1, 0, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, array := displaySpellDuel(t, "3411102")
			if !hasCardTag(array.Card, "代赎") || hasCardTag(array.Card, "创造") ||
				!hasCardTag(array.Card, "传奇") || !isCombatSpellCard(array.Card) || e.effectiveSpellArea(array) != SpellAreaAll {
				t.Fatalf("wrong spell type or area: %s", array.Card.Tag)
			}
			p := e.State.Players[0]
			p.Shield = tc.shield
			contract := NewCardInstance(baseCard(t, "2621104"), 0, 1)
			p.Equipment[0] = contract
			if tc.emerald {
				p.Equipment[1] = NewCardInstance(baseCard(t, "2411101"), 0, 1)
			}
			archive := placeUnit(baseCard(t, "1121110"), 0, 0, 0, e)
			// A second scroll makes a mistaken Creation trigger observable
			// regardless of which effect would have drawn the first one.
			for range 2 {
				p.Deck = append(p.Deck, NewCardInstance(baseCard(t, "2121112"), 0, 1))
			}
			life, power := p.Hero.CurrentLife, e.currentSpellPower(array)
			if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
				"instance_id": array.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 1,
			}}); err != nil {
				t.Fatal(err)
			}
			if e.State.PendingSpell == nil || e.State.PendingAction != nil || contract.UsedThisTurn != 1 || len(p.Hand) != 1 || archive.UltimateUsed {
				t.Fatalf("expected a single draw from the contract only, uses=%d hand=%d archive=%v", contract.UsedThisTurn, len(p.Hand), archive.UltimateUsed)
			}
			if p.Shield != tc.shield || p.Hero.CurrentLife != life-tc.loss || e.currentSpellPower(array) != power+tc.loss {
				t.Fatalf("shield=%d life lost=%d power gained=%d", p.Shield, life-p.Hero.CurrentLife, e.currentSpellPower(array)-power)
			}
			spell := e.State.PendingSpell
			want := power + tc.loss
			if spell.TotalPower != want || len(spell.PowerSources) != 1 || spell.PowerSources[0].Power != want {
				t.Fatalf("pending power=%d, sources=%+v, want %d", spell.TotalPower, spell.PowerSources, want)
			}
			declaration := displaySpellEvent(t, e, "spell_cast")
			if declaration["power"] != power || declaration["power_sources"].([]SpellPowerSource)[0].Power != power {
				t.Fatal("cast observers rewrote the earlier declaration event")
			}

			defender := e.State.Players[1]
			snowDef := *baseCard(t, "3221108")
			snowDef.Power = tc.defense
			snow := readySkill(&snowDef, 1)
			defender.Skills[0] = snow
			before := defender.Hero.CurrentLife
			if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{
				"skill_ids": []any{snow.InstanceID},
			}}); err != nil {
				t.Fatal(err)
			}
			if blocked := defender.Hero.CurrentLife == before; blocked != (tc.defense >= want) {
				t.Fatalf("defense %d against %d power: blocked=%v", tc.defense, want, blocked)
			}
		})
	}
}

func TestDecemberCostsAtPayment(t *testing.T) {
	t.Run("tycoon", func(t *testing.T) {
		e := setupReportedBugEngine(t)
		p := e.State.Players[0]
		tycoon := NewCardInstance(baseCard(t, "1021106"), 0, 1)
		p.Hand = []*CardInstance{tycoon}
		p.Elements = map[string]int{model.ElementAir: 1, model.ElementFire: 1}
		summon := ActionMessage{Action: "summon", Data: map[string]any{
			"instance_id": tycoon.InstanceID, "col": 0, "row": 0,
		}}
		if e.HandleAction(0, summon) == nil || len(p.Hand) != 1 || p.Elements[model.ElementAir] != 1 {
			t.Fatal("the old two-element payment should fail without spending")
		}
		p.Elements[model.ElementFire]++
		if err := e.HandleAction(0, summon); err != nil || p.Units[0][0] != tycoon || p.Elements[model.ElementAir]+p.Elements[model.ElementFire] != 0 {
			t.Fatalf("expected one air and two generic: %v, %v", err, p.Elements)
		}
	})
	t.Run("shelter", func(t *testing.T) {
		e := setupReportedBugEngine(t)
		p := e.State.Players[0]
		spell := readySkill(baseCard(t, "3521011"), 0)
		p.Skills[0] = spell
		target := placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
		p.Elements[model.ElementLight] = 1
		cast := ActionMessage{Action: "cast_spell", Data: map[string]any{
			"instance_id": spell.InstanceID, "target_type": "unit", "target_owner": 0, "target_col": 0, "target_row": 0,
		}}
		if e.HandleAction(0, cast) == nil || spell.IsHorizontal || p.Elements[model.ElementLight] != 1 || e.lightShelterActive(target) {
			t.Fatal("one light cannot cast shelter")
		}
		p.Elements[model.ElementLight] = 2
		if err := e.HandleAction(0, cast); err != nil || p.Elements[model.ElementLight] != 0 || !e.lightShelterActive(target) {
			t.Fatalf("two light should protect the companion: %v, %v", err, p.Elements)
		}
	})
}

func TestJiuxiaoAssassinChecksModifiedHandLimit(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[1]
	placeUnit(baseCard(t, "1311103"), 0, 0, 0, e)
	assassin := placeUnit(baseCard(t, "1021115"), 0, 1, 0, e)
	limit := e.handLimitForPlayer(p)
	if limit != e.State.HandLimit-1 {
		t.Fatalf("expected a reduced hand limit, got %d", limit)
	}
	for len(p.Hand) < limit-1 {
		p.Hand = append(p.Hand, NewCardInstance(baseCard(t, "1021001"), 1, 1))
	}
	e.triggerEffects(TriggerOnEnter, assassin, nil, nil)
	if len(p.Hand) != limit || countCardsByNumber(p.Hand, jiuxiaoMarkNumber) != 1 {
		t.Fatal("the last open space should receive a mark")
	}
	for i := 0; i < 2; i++ {
		e.triggerEffects(TriggerOnEnter, assassin, nil, nil)
		if len(p.Hand) != limit+i || countCardsByNumber(p.Hand, jiuxiaoMarkNumber) != 1 || e.State.PendingAction != nil {
			t.Fatal("a full or over-limit hand should neither receive a mark nor be forced to discard")
		}
		p.Hand = append(p.Hand, NewCardInstance(baseCard(t, "1021001"), 1, 1))
	}
	e.triggerEffects(TriggerOnDeath, assassin, nil, nil)
	if countCardsByNumber(p.Deck, jiuxiaoMarkNumber) != 3 {
		t.Fatal("hand limit should not prevent the death effect")
	}
}

func TestAirFlowFirstTurnForBothSeats(t *testing.T) {
	for _, seat := range []int{0, 1} {
		e := setupReportedBugEngine(t)
		e.State.CurrentTurn = seat
		e.State.IsFirstTurn = seat == 0
		p := e.State.Players[seat]
		p.Elements[model.ElementAir] = 20
		flow := NewCardInstance(baseCard(t, "3321110"), seat, 1)
		next := NewCardInstance(baseCard(t, "3321106"), seat, 1)
		p.SkillPool = []*CardInstance{flow, next}
		learn := func(id string) {
			if err := e.HandleAction(seat, ActionMessage{Action: "learn_skill", Data: map[string]any{"instance_id": id}}); err != nil {
				t.Fatalf("seat %d: %v", seat, err)
			}
		}
		learn(flow.InstanceID)
		if len(p.TempModifiers) != 0 {
			t.Fatalf("seat %d gained a delayed first-turn bonus", seat)
		}
		e.State.TurnNumber = 2
		e.State.IsFirstTurn = false
		learn(next.InstanceID)
		if !next.IsHorizontal {
			t.Fatalf("first-turn air flow was incorrectly saved for seat %d's next turn", seat)
		}
	}
}

func TestDreamcatcherOnlyAffectsAlreadyLearnedSpiritSpells(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	spell := readySkill(baseCard(t, "3421013"), 0)
	sorcery := readySkill(baseCard(t, "3321012"), 0)
	later := readySkill(baseCard(t, "3621107"), 0)
	p.Skills[0], p.Skills[1] = spell, sorcery
	p.SkillPool = []*CardInstance{later}
	net := NewCardInstance(baseCard(t, "2421103"), 0, 1)
	p.Equipment[0] = net
	e.triggerEffects(TriggerOnEnter, net, nil, nil)
	p.Equipment[0] = nil
	p.Skills[2], p.SkillPool = later, nil
	if spell.PowerBonus != 2 || sorcery.PowerBonus != 0 || later.PowerBonus != 0 {
		t.Fatalf("entry bonus on learned spell, sorcery and unlearned spell: %d %d %d", spell.PowerBonus, sorcery.PowerBonus, later.PowerBonus)
	}
}
