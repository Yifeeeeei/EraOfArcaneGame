package game

import (
	"testing"

	"eraofarcane/model"
)

func TestControlAndSacrificePaymentsCancelWhenTargetForfeits(t *testing.T) {
	for _, prompt := range []string{"white_robe_sage_position", "white_robe_sage_payment", "demon_contract_payment"} {
		t.Run(prompt, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			p := e.State.Players[0]
			p.Elements[model.ElementArcane], p.Elements[model.ElementShadow] = 5, 5
			target := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
			if prompt == "demon_contract_payment" {
				sacrifice := placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
				sacrifice.CurrentLife = 2
				contract := e.newCardInstance(baseCard(t, "2611002"), 0, 1)
				p.Hand = []*CardInstance{contract}
				if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": contract.InstanceID}}); err != nil {
					t.Fatal(err)
				}
				resolvePendingSelection(t, e, 0, sacrifice.InstanceID)
				resolvePendingSelection(t, e, 0, target.InstanceID)
			} else {
				sage := placeUnit(baseCard(t, "1511001"), 0, 0, 0, e)
				if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
					"instance_id": sage.InstanceID, "ability_type": "ultimate",
				}}); err != nil {
					t.Fatal(err)
				}
				resolvePendingSelection(t, e, 0, target.InstanceID)
				if prompt == "white_robe_sage_payment" {
					resolvePendingSelection(t, e, 0, positionSelectionID(Position{Col: 2, Row: 2}))
				}
			}
			if pa := e.State.PendingAction; pa == nil || pa.Type != prompt {
				t.Fatalf("expected %s", prompt)
			}
			before := totalElementCost(p.Elements)
			if err := e.HandleAction(3, ActionMessage{Action: "surrender"}); err != nil {
				t.Fatal(err)
			}
			if e.State.PendingAction != nil || e.State.Phase != PhaseMain || totalElementCost(p.Elements) != before || p.Units[0][0] == nil {
				t.Fatal("a departed target should close the choice without charging or sacrificing")
			}
		})
	}
}

func TestActivatedAbilityFindsTargetsOnSecondTeam(t *testing.T) {
	e := setupTeamMatchTest(t)
	e.State.CurrentTurn = 2
	p := e.State.Players[3]
	p.Hero = placeUnit(baseCard(t, "4611002"), 3, 1, 1, e)
	target := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	target.IsHorizontal = false
	if err := e.HandleAction(3, ActionMessage{Action: "use_ability", Data: map[string]any{
		"instance_id": p.Hero.InstanceID, "ability_type": "ultimate", "target_id": target.InstanceID,
	}}); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction != nil || totalLoad(target) != 2 {
		t.Fatal("a direct target in seat 3 should not prompt a second time")
	}
}

func TestSecondEnemyBoardUnitEffects(t *testing.T) {
	for _, number := range []string{"1211002", "3321014", "3621104"} {
		t.Run(number, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			a := placeUnit(baseCard(t, "1021001"), 2, 0, 0, e)
			b := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
			p, first, second := e.State.Players[0], e.State.Players[2], e.State.Players[3]
			switch number {
			case "1211002":
				leviathan := placeUnit(baseCard(t, number), 0, 0, 0, e)
				leviathan.IsHorizontal = false
				if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
					"instance_id": leviathan.InstanceID, "ability_type": "per_turn",
				}}); err != nil {
					t.Fatal(err)
				}
				resolvePendingSelection(t, e, 0, b.InstanceID)
				if second.Units[0][0] != nil || second.graveyardCard(b.InstanceID) == nil {
					t.Error("Leviathan must destroy on the selected board")
				}
			case "3321014":
				discard := e.newCardInstance(baseCard(t, "1021001"), 0, 1)
				p.Hand = []*CardInstance{discard}
				p.Skills[0] = readySkill(baseCard(t, number), 0)
				e.triggerEffects(TriggerOnSpellCast, p.Skills[0], nil, nil)
				resolvePendingSelection(t, e, 0, discard.InstanceID)
				resolvePendingSelection(t, e, 0, b.InstanceID)
				if b.Statuses[StatusStun] != 1 {
					t.Error("Call Lightning should stun the selected enemy")
				}
			case "3621104":
				seal := readySkill(baseCard(t, number), 0)
				p.Skills[0] = seal
				e.triggerEffects(TriggerOnEnter, seal, nil, nil)
				resolvePendingSelection(t, e, 0, b.InstanceID)
				e.ApplyDamage(DamageRequest{Target: b, Amount: 1})
				if len(p.Hero.BoundSkills) != 1 || p.Hero.BoundSkills[0] != seal {
					t.Error("Blood Rose Seal must bind after the marked enemy dies")
				}
			}
			if first.Units[0][0] != a || len(first.Graveyard) != 0 || len(a.Statuses) != 0 {
				t.Fatal("an unrelated unit at the same position on a different board was affected")
			}
		})
	}
}

func TestClawOfErebosCountsDistinctEnemySpellsAndTotalWeaken(t *testing.T) {
	e := setupTeamMatchTest(t)
	first, second := e.State.Players[2], e.State.Players[3]
	first.Skills[0] = readySkill(baseCard(t, "3121001"), 2)
	second.Skills[0] = readySkill(baseCard(t, "3221001"), 3)
	bound := readySkill(baseCard(t, "3121002"), 3)
	second.Hero.BoundSkills = []*CardInstance{bound}
	first.Skills[0].Statuses[StatusWeaken], second.Skills[0].Statuses[StatusWeaken] = 1, 2
	claw := readySkill(baseCard(t, "3611102"), 0)
	if e.validateSkillLearnPermissionModifiers(0, claw) == nil {
		t.Error("two spells with three layers do not qualify")
	}
	bound.Statuses[StatusWeaken] = 2
	if err := e.validateSkillLearnPermissionModifiers(0, claw); err != nil {
		t.Fatal(err)
	}
	if power := e.currentSpellPower(claw); power != claw.Card.Power+5 {
		t.Fatalf("three enemy spells carry five layers, got power %d", power)
	}
}

func TestSindarielCountsEnemyTeamAndResolvesOnEitherBoard(t *testing.T) {
	e := setupTeamMatchTest(t)
	first, second := e.State.Players[2], e.State.Players[3]
	first.SpellHitsLastTurn, second.SpellHitsLastTurn = 1, 2
	first.SpellHitTargetsLastTurn, second.SpellHitTargetsLastTurn = 1, 2
	a := placeUnit(baseCard(t, "1021001"), 2, 0, 0, e)
	b := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	hidden := placeUnit(baseCard(t, "1021001"), 3, 1, 0, e)
	hidden.Statuses[StatusStealth] = 1
	sindariel := placeUnit(baseCard(t, "1411102"), 0, 0, 0, e)
	e.triggerEffects(TriggerOnEnter, sindariel, nil, nil)
	if pa := e.State.PendingAction; pa == nil || pa.MaxSelect != 2 {
		t.Fatal("both enemies contributed to the last turn's two milestones")
	} else if candidateContains(pa.Candidates, hidden.InstanceID) {
		t.Fatal("Sindariel cannot individually select a hidden enemy")
	}
	resolvePendingSelection(t, e, 0, a.InstanceID, b.InstanceID)
	if first.graveyardCard(a.InstanceID) == nil || second.graveyardCard(b.InstanceID) == nil {
		t.Fatal("both selected enemies must take lethal damage on their own board")
	}
}

func TestEnemySkillChoicesResolveOnSecondBoardAndBoundSkills(t *testing.T) {
	for _, tc := range []struct {
		number  string
		trigger EffectTrigger
		status  string
		amount  int
	}{
		{"1621005", TriggerOnEnter, StatusWeaken, 2},
		{"2621001", TriggerOnUseItem, StatusWeaken, 2},
		{"3621009", TriggerOnSpellCast, StatusWeaken, 2},
		{"2021010", TriggerOnUseItem, StatusSeal, 1},
		{"3021108", TriggerOnSpellCast, StatusSeal, 1},
		{"2621008", TriggerOnSpellHit, StatusWeaken, 3},
		{"3621006", TriggerOnSpellHit, StatusWeaken, 3},
	} {
		t.Run(tc.number, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			first, second := e.State.Players[2], e.State.Players[3]
			for i, number := range []string{"3121001", "3121002", "3221001"} {
				first.Skills[i] = readySkill(baseCard(t, number), 2)
			}
			bound := readySkill(baseCard(t, "3121001"), 3)
			second.Hero.BoundSkills = []*CardInstance{bound}
			source := e.newCardInstance(baseCard(t, tc.number), 0, 1)
			e.triggerEffects(tc.trigger, source, nil, map[string]any{"spell_source": source, "attacker": 0})
			pa := e.State.PendingAction
			if pa == nil || !candidateContains(pa.Candidates, bound.InstanceID) {
				t.Fatal("missing bound skill choice on the second enemy board")
			}
			resolvePendingSelection(t, e, 0, bound.InstanceID)
			if bound.Statuses[tc.status] != tc.amount || first.Skills[0].Statuses[tc.status] != 0 {
				t.Fatalf("selected bound skill should receive %d %s, got %v", tc.amount, tc.status, bound.Statuses)
			}
		})
	}
}

func TestSoulDevourAndDeadSoulBiteAdvertiseAndSplitThreeWeaken(t *testing.T) {
	for _, number := range []string{"2621008", "3621006"} {
		t.Run(number, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			a, b := readySkill(baseCard(t, "3121001"), 2), readySkill(baseCard(t, "3221001"), 3)
			e.State.Players[2].Skills[0], e.State.Players[3].Skills[0] = a, b
			source := e.newCardInstance(baseCard(t, number), 0, 1)
			e.triggerEffects(TriggerOnSpellHit, source, nil, map[string]any{"spell_source": source, "attacker": 0})
			event := e.log[len(e.log)-1]
			ui, _ := event.Data["ui"].(map[string]any)
			if event.Type != "pending_action" || ui["kind"] != "allocation" || ui["total"] != 3 {
				t.Errorf("the initial choice event must already advertise three layers, got %v", ui)
			}
			if err := e.HandleAction(0, ActionMessage{Action: "resolve_action", Data: map[string]any{
				"selected":    []any{a.InstanceID, b.InstanceID},
				"allocations": map[string]any{a.InstanceID: 1, b.InstanceID: 2},
			}}); err != nil {
				t.Fatal(err)
			}
			if a.Statuses[StatusWeaken] != 1 || b.Statuses[StatusWeaken] != 2 {
				t.Fatalf("unexpected split: %v / %v", a.Statuses, b.Statuses)
			}
		})
	}
}

func TestBloodRoseCurseAsksSelectedSpellControllerForHost(t *testing.T) {
	e := setupTeamMatchTest(t)
	other, victim := e.State.Players[2], e.State.Players[3]
	unrelated := placeUnit(baseCard(t, "1021001"), 2, 0, 0, e)
	host := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	bound := readySkill(baseCard(t, "3121002"), 2)
	other.Hero.BoundSkills = []*CardInstance{bound}
	skill := readySkill(baseCard(t, "3121001"), 3)
	victim.Skills[0] = skill
	curse := e.newCardInstance(baseCard(t, "2621102"), 0, 1)
	e.triggerEffects(TriggerOnUseItem, curse, nil, nil)
	if pa := e.State.PendingAction; pa == nil || candidateContains(pa.Candidates, bound.InstanceID) {
		t.Error("already bound spells cannot be taken out of a learned skill slot")
	}
	resolvePendingSelection(t, e, 0, skill.InstanceID)
	if pa := e.State.PendingAction; pa == nil || pa.PlayerID != 3 || candidateContains(pa.Candidates, unrelated.InstanceID) {
		t.Fatal("only the selected spell's controller should choose from their own companions")
	}
	resolvePendingSelection(t, e, 3, host.InstanceID)
	if victim.Skills[0] != nil || len(host.BoundSkills) != 1 || host.BoundSkills[0] != skill {
		t.Fatal("the selected spell did not bind")
	}
}

func TestDemonContractCanSacrificeAgainstSecondEnemyBoard(t *testing.T) {
	e := setupTeamMatchTest(t)
	p := e.State.Players[0]
	sacrifice := placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
	target := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
	contract := e.newCardInstance(baseCard(t, "2611002"), 0, 1)
	p.Hand = []*CardInstance{contract}
	p.Elements[model.ElementShadow] = 1
	if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": contract.InstanceID}}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, sacrifice.InstanceID)
	resolvePendingSelection(t, e, 0, target.InstanceID)
	if p.graveyardCard(sacrifice.InstanceID) == nil || e.State.Players[3].graveyardCard(target.InstanceID) == nil ||
		e.State.Players[3].Units[0][0] != nil || len(e.State.Players[2].Graveyard) != 0 || !containsCardInstance(p.Deck, contract) {
		t.Fatal("the contract must affect only the chosen sacrifice and enemy board")
	}
}

func TestDemonContractSacrificingAHeroResolvesBeforeDefeat(t *testing.T) {
	for _, mode := range []MatchMode{ModeDuel, ModeTeams} {
		t.Run(string(mode), func(t *testing.T) {
			var e *Engine
			if mode == ModeTeams {
				e = setupTeamMatchTest(t)
			} else {
				e = setupReportedBugEngine(t)
				for id, ps := range e.State.Players {
					ps.Hero = placeUnit(baseCard(t, "4411002"), id, 1, 1, e)
				}
			}
			p := e.State.Players[0]
			enemy := e.opponentID(0)
			target := placeUnit(baseCard(t, "1021001"), enemy, 0, 0, e)
			p.Hero.CurrentLife = target.CurrentLife
			contract := e.newCardInstance(baseCard(t, "2611002"), 0, 1)
			p.Hand = []*CardInstance{contract}
			p.Elements[model.ElementShadow] = 1
			if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": contract.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			resolvePendingSelection(t, e, 0, p.Hero.InstanceID)
			resolvePendingSelection(t, e, 0, target.InstanceID)
			if p.Hero.CurrentLife > 0 || p.graveyardCard(p.Hero.InstanceID) == nil ||
				e.State.Players[enemy].graveyardCard(target.InstanceID) == nil || !containsCardInstance(p.Deck, contract) {
				t.Fatal("both deaths and the shuffle must resolve when a living hero is sacrificed")
			}
			if mode == ModeTeams {
				if !p.Defeated || e.State.Phase == PhaseGameOver || e.State.Players[1].Defeated {
					t.Fatal("only the player sacrificing their hero should be eliminated")
				}
			} else if e.State.Phase != PhaseGameOver || e.State.Winner != 1 {
				t.Fatal("a duel ends when a player sacrifices their hero")
			}
		})
	}
}

func TestFriendlyDamageAndDeathUseTeamAttribution(t *testing.T) {
	e := setupTeamMatchTest(t)
	robert := placeUnit(baseCard(t, "1611103"), 0, 0, 0, e)
	thorn := placeUnit(baseCard(t, "1611102"), 1, 0, 0, e)
	e.State.Players[1].Elements[model.ElementShadow] = 1
	e.ApplyDamage(DamageRequest{Target: thorn, Source: robert, Amount: thorn.CurrentLife, Kind: "effect"})
	if robert.Statuses[robertBlackPineMarkerStatus] != 3 {
		t.Errorf("Robert should count friendly damage and the resulting friendly death once, got %v", robert.Statuses)
	}
	if pa := e.State.PendingAction; pa == nil || pa.PlayerID != 1 || pa.Type != "blood_thorn_resummon" {
		t.Fatal("the thorn's owner should receive the resummon choice for a teammate's damage")
	}
}

func TestFreeSummonNotifiesBothEnemyBoardsAndSkipsFriendlyInfernoGeneral(t *testing.T) {
	e := setupTeamMatchTest(t)
	p := e.State.Players[0]
	placeUnit(baseCard(t, "1111002"), 1, 0, 0, e)
	for i := 0; i < 2; i++ {
		if i == 1 {
			placeUnit(baseCard(t, "1111002"), 3, 0, 0, e)
		}
		card := e.newCardInstance(baseCard(t, "1021011"), 0, 1)
		p.Hand = []*CardInstance{card}
		p.RevealedHand[card.InstanceID] = true
		summonCardFreeFromHandOrDeckAtPosition(e.skillContext(0, p.Hero), card.InstanceID, Position{Col: i})
		if card.Statuses[StatusBurn] != 2*i || card.Statuses[StatusPetrify] != 2*i || p.RevealedHand[card.InstanceID] || card.IsHorizontal {
			t.Fatalf("free summon should trigger only enemy generals and apply rush, got %+v", card)
		}
	}
}
