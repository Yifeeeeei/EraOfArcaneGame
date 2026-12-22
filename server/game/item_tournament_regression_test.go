package game

import (
	"testing"

	"eraofarcane/model"
)

func requireSingleItemTarget(t *testing.T, e *Engine, kind string, target *CardInstance) {
	t.Helper()
	if p := e.State.PendingAction; p == nil || p.Type != kind || len(p.Candidates) != 1 || !candidateContains(p.Candidates, target.InstanceID) {
		t.Fatalf("expected %s to offer only %s, got %+v", kind, target.Card.Name, p)
	}
}

func TestItemResetPreservesRestrictionsAndUsage(t *testing.T) {
	for _, status := range []string{StatusCooldown, StatusFreeze} {
		t.Run(status, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			target := placeUnit(baseCard(t, "1421003"), 0, 0, 0, e)
			target.IsHorizontal, target.UsedThisTurn, target.Statuses[status] = true, 1, 2
			potion := NewCardInstance(baseCard(t, "2421002"), 0, 1)
			e.triggerEffects(TriggerOnUseItem, potion, nil, nil)
			resolvePendingSelection(t, e, 0, target.InstanceID)
			if !target.IsHorizontal || target.UsedThisTurn != 1 || target.Statuses[status] != 2 {
				t.Fatalf("growth potion bypassed %s or refunded usage", status)
			}
		})
	}
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	var host *CardInstance
	for i := 0; i < 7; i++ {
		host = placeUnit(baseCard(t, "1021001"), 0, i%3, i/3, e)
	}
	spell := readySkill(baseCard(t, "3121001"), 0)
	host.BoundSkills = []*CardInstance{spell}
	p.Skills[0] = readySkill(baseCard(t, "3021005"), 0)
	spell.IsHorizontal, spell.UsedThisTurn, spell.Statuses[StatusCooldown] = true, 1, 1
	e.triggerEffects(TriggerOnUseItem, NewCardInstance(baseCard(t, "2021007"), 0, 1), nil, nil)
	requireSingleItemTarget(t, e, "wizard_volley_line", spell)
	resolvePendingSelection(t, e, 0, spell.InstanceID)
	if !spell.IsHorizontal || spell.UsedThisTurn != 1 || spell.Statuses[StatusCooldown] != 1 || spell.Statuses[StatusNextFrontRowRange] != 1 {
		t.Fatal("wizard volley should grant the next area without clearing cooldown or usage")
	}
}

func TestItemResetBoundSkills(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	host := placeUnit(baseCard(t, "1021001"), 0, 0, 0, e)
	spell := readySkill(baseCard(t, "3121001"), 0)
	sorcery := readySkill(baseCard(t, "3021005"), 0)
	spell.IsHorizontal, sorcery.IsHorizontal = true, true
	host.BoundSkills = []*CardInstance{spell, sorcery}
	wand := NewCardInstance(baseCard(t, "2021003"), 0, 1)
	p.Equipment[0] = wand
	wand.IsHorizontal = false
	if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
		"instance_id": wand.InstanceID, "ability_type": "per_turn",
	}}); err != nil {
		t.Fatal(err)
	}
	requireSingleItemTarget(t, e, "reset_skill", spell)
	resolvePendingSelection(t, e, 0, spell.InstanceID)
	if !wand.IsHorizontal || spell.IsHorizontal || !sorcery.IsHorizontal {
		t.Fatal("whim wand must tap and ready its bound spell")
	}
	spell.IsHorizontal = true
	e.triggerEffects(TriggerOnUseItem, NewCardInstance(baseCard(t, "2221005"), 0, 1), nil, nil)
	e.applyOpponentTurnEndTemporaryModifiers(1)
	if spell.IsHorizontal || !sorcery.IsHorizontal {
		t.Fatal("energy potion must ready only spells")
	}
	e.triggerEffects(TriggerOnUseItem, NewCardInstance(baseCard(t, "2511001"), 0, 1), nil, nil)
	resolvePendingSelection(t, e, 0, "reset")
	resolvePendingSelection(t, e, 0, sorcery.InstanceID)
	if sorcery.IsHorizontal {
		t.Fatal("panacea can ready a bound sorcery because it asks for a skill")
	}
}

func TestItemSpellChoicesExcludeSorceries(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	staff := NewCardInstance(baseCard(t, "2011001"), 0, 1)
	p.Equipment[0] = staff
	spell := readySkill(baseCard(t, "3121001"), 0)
	sorcery := readySkill(baseCard(t, "3121007"), 0)
	p.SkillPool = []*CardInstance{spell, sorcery}
	e.triggerEffects(TriggerOnEnter, staff, nil, nil)
	requireSingleItemTarget(t, e, "archmage_staff_store_skill", spell)
	resolvePendingSelection(t, e, 0, spell.InstanceID)
	if len(p.SkillPool) != 1 || p.SkillPool[0] != sorcery || len(staff.BoundSkills) != 1 || staff.BoundSkills[0] != spell {
		t.Fatal("staff must store only the chosen spell")
	}
	p.Skills[0] = readySkill(baseCard(t, "3121007"), 0)
	torch := e.skillContext(0, NewCardInstance(baseCard(t, "2121110"), 0, 1))
	if (Card2121110OfferingTorch{}).ValidateItemUse(torch) == nil {
		t.Fatal("a fire sorcery does not count as a second fire spell")
	}
	rune := NewCardInstance(baseCard(t, "2021018"), 0, 1)
	rune.IsSetCounter = true
	canCounter := func(number string) bool {
		return e.counterTrapConditionMet(rune, TriggerOnSpellCast, readySkill(baseCard(t, number), 1), map[string]any{"cast_player": 1})
	}
	if canCounter("3021005") || !canCounter("3121001") {
		t.Fatal("arcane rune should trigger on enemy spells only")
	}
	e.triggerEffects(TriggerOnUseItem, rune, nil, nil)
	requireSingleItemTarget(t, e, "arcane_rune_skill", spell)
	resolvePendingSelection(t, e, 0, spell.InstanceID)
	staff.BoundSkills = nil
	if canCounter("3121001") {
		t.Fatal("arcane rune cannot select a friendly sorcery")
	}
	spring := e.skillContext(0, NewCardInstance(baseCard(t, "2221101"), 0, 1))
	if (Card2221101MirrorseaSpring{}).ValidateItemUse(spring) == nil {
		t.Fatal("mirrorsea spring cannot be spent on a sorcery")
	}
}

func TestSpiritGuardAmuletCountsOnlyEquipment(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	amulet := NewCardInstance(baseCard(t, "2021110"), 0, 1)
	counter := NewCardInstance(baseCard(t, "2021018"), 0, 1)
	counter.IsSetCounter = true
	p.Equipment[0], p.Equipment[1] = amulet, counter
	base := amulet.Card.ElementsGain[model.ElementArcane]
	if e.effectiveElementsGain(amulet)[model.ElementArcane] != base+1 {
		t.Fatal("a face-down counter should not remove the amulet bonus")
	}
	p.Equipment[2] = NewCardInstance(baseCard(t, "2021003"), 0, 1)
	if e.effectiveElementsGain(amulet)[model.ElementArcane] != base {
		t.Fatal("a second equipment should remove the amulet bonus")
	}
}

func TestItemSpellAndSkillWindows(t *testing.T) {
	e := setupReportedBugEngine(t)
	flash := NewCardInstance(baseCard(t, "2521011"), 0, 1)
	barrier := NewCardInstance(baseCard(t, "2021113"), 0, 1)
	flash.IsSetCounter, barrier.IsSetCounter = true, true
	for _, tc := range []struct {
		number       string
		skill, spell bool
	}{
		{"3021005", true, false}, // sorcery
		{"3121001", true, true},  // learned spell
		{"2521008", false, true}, // spell scroll
	} {
		source := NewCardInstance(baseCard(t, tc.number), 1, 1)
		if e.counterTrapConditionMet(flash, TriggerOnSpellCast, source, map[string]any{"cast_player": 1}) != tc.skill {
			t.Errorf("flash rune incorrectly matched %s", source.Card.Name)
		}
		if e.counterTrapConditionMet(barrier, TriggerOnSpellHitBeforeDamage, source, map[string]any{"attacker": 1}) != tc.spell {
			t.Errorf("barrier incorrectly matched %s", source.Card.Name)
		}
	}
	p := e.State.Players[0]
	placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	back := placeUnit(baseCard(t, "1021001"), 1, 1, 1, e)
	p.Equipment[0] = NewCardInstance(baseCard(t, "2121102"), 0, 1)
	target := SpellTarget{Type: "unit", Position: *back.Position}
	if e.spellTargetGrants(0, readySkill(baseCard(t, "3121011"), 0), target).IgnoreRange {
		t.Error("fire cloud fan cannot extend a sorcery's range")
	}
	for i, number := range []string{"2321105", "2321104", "2321101"} {
		p.Equipment[i] = NewCardInstance(baseCard(t, number), 0, 1)
	}
	p.Skills[0], p.Skills[1] = readySkill(baseCard(t, "3321101"), 0), readySkill(baseCard(t, "3421015"), 0)
	for i, want := range []int{2, 0} {
		p.Skills[i].EnterTurn = e.State.TurnNumber
		ctx := e.skillContext(0, p.Equipment[0])
		ctx.Target = p.Skills[i]
		stats := SpellStats{}
		(Card2321105ThunderlightArmor{}).ModifySpellStats(ctx, &stats)
		if stats.PowerBonus != want {
			t.Errorf("thunderlight armor gave %s +%d power, want +%d", ctx.Target.Card.Name, stats.PowerBonus, want)
		}
	}
	e.triggerEffects(TriggerOnUseItem, NewCardInstance(baseCard(t, "2321110"), 0, 1), nil, nil)
	requireSingleItemTarget(t, e, "pigeon_raid_order_skill", p.Skills[0])
}

func TestItemOracleGloryPiercesFrontRow(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	scroll := NewCardInstance(baseCard(t, "2521111"), 0, 1)
	p.Hand = []*CardInstance{scroll}
	p.Elements[model.ElementLight] = 4
	support := placeUnit(baseCard(t, "1521001"), 0, 0, 0, e)
	support.CurrentLife = 4
	setElementsGain(support, map[string]int{model.ElementLight: 2})
	front := placeUnit(baseCard(t, "1021013"), 1, 0, 0, e)
	back := placeUnit(baseCard(t, "1021013"), 1, 0, 2, e)
	frontHP, backHP := front.CurrentLife, back.CurrentLife
	if info := cardToInfo(scroll); info["has_pierce"] != true || info["needs_target"] != true {
		t.Fatal("the client must see a piercing targeted spell")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{
		"instance_id": scroll.InstanceID, "target_type": "unit", "target_col": float64(0), "target_row": float64(2),
		"support_id": support.InstanceID,
	}}); err != nil {
		t.Fatal(err)
	}
	if power, ok := lastSpellCastPower(e, scroll.InstanceID); !ok || power != 6 {
		t.Fatalf("expected six power from support, got %d", power)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if front.CurrentLife != frontHP || back.CurrentLife != backHP-3 {
		t.Fatalf("piercing attack should hit only the back row, got HP %d, %d", front.CurrentLife, back.CurrentLife)
	}
}

func TestItemScrollKeywordsAndShield(t *testing.T) {
	e := setupReportedBugEngine(t)
	for area, numbers := range map[SpellArea][]string{
		SpellAreaSquare:      {"2121008", "2321003", "2421008", "2521112"},
		SpellAreaColumn:      {"2121112", "2321112"},
		SpellAreaSplashCross: {"2121105", "2221009", "2621009"},
		SpellAreaFrontRow:    {"2521009"},
		SpellAreaAll:         {"2221110"},
		SpellAreaSingle:      {"2121003", "2121009", "2121011", "2121109", "2121111", "2221008", "2221104", "2321009", "2321106", "2421009", "2521008", "2521013", "2521111", "2621008"},
	} {
		for _, number := range numbers {
			card := NewCardInstance(baseCard(t, number), 0, 1)
			pierce := number == "2121011" || number == "2521008" || number == "2521111"
			defenseOnly := number == "2121009" || number == "2521013"
			if !isSpellScrollCard(card.Card) || spellArea(card) != area || cardHasPierce(card) != pierce || isDefenseOnlySkill(card.Card) != defenseOnly {
				t.Errorf("wrong scroll traits for %s: area=%s, pierce=%v, defense=%v", number, spellArea(card), cardHasPierce(card), isDefenseOnlySkill(card.Card))
			}
		}
	}
	e.triggerEffects(TriggerOnEnter, NewCardInstance(baseCard(t, "2521105"), 0, 1), nil, nil)
	if e.State.Players[0].Shield != 2 {
		t.Fatal("lone star guardian must grant two shield on entry")
	}
}

func TestItemPlainEquipmentEntersWithPrintedStats(t *testing.T) {
	for _, number := range []string{
		"2021001", "2021008", "2021016", "2021109", "2121006", "2121010", "2121013", "2121103",
		"2221006", "2221007", "2321004", "2321013", "2421012", "2421101", "2521006", "2621007",
	} {
		t.Run(number, func(t *testing.T) {
			e := setupReportedBugEngine(t)
			p := e.State.Players[0]
			item := NewCardInstance(baseCard(t, number), 0, 1)
			p.Hand = []*CardInstance{item}
			p.Elements = cloneElements(item.Card.ElementsCost)
			if err := e.HandleAction(0, ActionMessage{Action: "equip", Data: map[string]any{"instance_id": item.InstanceID}}); err != nil {
				t.Fatal(err)
			}
			if p.Equipment[0] != item || !item.IsHorizontal || len(p.Hand) != 0 || totalElementCost(p.Elements) != 0 {
				t.Fatal("ordinary equipment must enter tapped for its printed cost")
			}
			if effectiveCurrentAttack(item) != max(0, item.Card.Attack) || e.totalLoad(item) != totalElementCost(item.Card.ElementsGain) {
				t.Fatal("equipped attack and load must match the printed values")
			}
		})
	}
}

func TestItemLifePotionUsesCurrentLifeCapAndAllowsFullHealthTriggers(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	buff := placeUnit(baseCard(t, "1021004"), 0, 0, 0, e)
	e.gainLife(buff, 2, nil)
	buff.CurrentLife--
	defender := placeUnit(baseCard(t, "1521016"), 0, 1, 0, e)
	for _, unit := range []*CardInstance{buff, defender} {
		before := unit.CurrentLife
		potion := NewCardInstance(baseCard(t, "2521001"), 0, 1)
		p.Hand = []*CardInstance{potion}
		p.Elements[model.ElementArcane] = 1
		if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": potion.InstanceID}}); err != nil {
			t.Fatal(err)
		}
		resolvePendingSelection(t, e, 0, unit.InstanceID)
		if unit.CurrentLife != before+1 || unit.CurrentLife != maxLife(unit) {
			t.Fatalf("life potion on %s: %d/%d from %d", unit.Card.Name, unit.CurrentLife, maxLife(unit), before)
		}
	}
}

func TestItemStatusScrollsResolveWithoutSpellCombat(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	own := placeUnit(baseCard(t, "1021004"), 0, 0, 0, e)
	first := placeUnit(baseCard(t, "1021004"), 1, 0, 0, e)
	second := placeUnit(baseCard(t, "1021004"), 1, 1, 0, e)
	back := placeUnit(baseCard(t, "1021004"), 1, 0, 2, e)
	hidden := placeUnit(baseCard(t, "1021004"), 1, 2, 0, e)
	hidden.Statuses[StatusStealth] = 1
	use := func(number string) {
		t.Helper()
		item := NewCardInstance(baseCard(t, number), 0, 1)
		p.Hand = []*CardInstance{item}
		p.Elements = cloneElements(item.Card.ElementsCost)
		if err := e.HandleAction(0, ActionMessage{Action: "use_item", Data: map[string]any{"instance_id": item.InstanceID}}); err != nil {
			t.Fatal(err)
		}
	}
	use("2221003")
	if first.Statuses[StatusFreeze] != 1 || second.Statuses[StatusFreeze] != 1 || hidden.Statuses[StatusFreeze] != 1 ||
		back.Statuses[StatusFreeze] != 0 || own.Statuses[StatusFreeze] != 0 {
		t.Error("frost scroll must freeze the enemy front row, and only that row")
	}
	use("2421005")
	if a := e.State.PendingAction; a == nil || !candidateContains(a.Candidates, own.InstanceID) ||
		!candidateContains(a.Candidates, back.InstanceID) || candidateContains(a.Candidates, hidden.InstanceID) {
		t.Fatal("petrification scroll must allow friendly and distant enemy units")
	}
	resolvePendingSelection(t, e, 0, back.InstanceID)
	if back.Statuses[StatusPetrify] != 2 || first.Statuses[StatusPetrify] != 0 {
		t.Fatal("only the selected unit should receive petrify 2")
	}
}

func TestItemBlackPineWandDiscountsFriendlyHolyFire(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	p.Equipment[0] = NewCardInstance(baseCard(t, "2621101"), 0, 1)
	spell := readySkill(baseCard(t, "3521002"), 0)
	p.Skills[0] = spell
	for seat, want := range []int{0, 1} {
		unit := placeUnit(baseCard(t, "1021004"), seat, 0, 0, e)
		cost := e.effectiveSkillUseCostForPurposeWithData(p, spell, skillPurposeAttack, map[string]any{
			"spell_target":      SpellTarget{Type: "unit", Position: *unit.Position, OwnerID: &seat},
			"spell_target_unit": unit,
		})
		if totalElementCost(cost) != want {
			t.Errorf("holy fire on seat %d costs %v, want %d", seat, cost, want)
		}
	}
}

func TestItemShackleOpeningAndOptionalDraw(t *testing.T) {
	e := setupReportedBugEngine(t)
	p := e.State.Players[0]
	for _, phase := range []GamePhase{PhaseWaitingPlayers, PhaseMulligan} {
		e.State.Phase = phase
		card := NewCardInstance(baseCard(t, "2501001"), 0, 1)
		p.Deck = []*CardInstance{card}
		e.drawCards(0, 1)
		if e.State.PendingAction != nil || len(p.Hand) != 1 || p.Hand[0] != card || p.RevealedHand[card.InstanceID] {
			t.Fatalf("shackle must stay hidden and in hand during %v", phase)
		}
		p.Hand = nil
	}
	e.State.Phase = PhaseMain
	card := NewCardInstance(baseCard(t, "2501001"), 0, 1)
	p.Deck = []*CardInstance{card, NewCardInstance(baseCard(t, "1021001"), 0, 1)}
	e.drawCards(0, 1)
	if a := e.State.PendingAction; a == nil || a.Type != "shackle_draw" || len(p.Graveyard) != 1 || p.Graveyard[0] != card {
		t.Fatal("shackle must discard before asking to draw")
	}
	resolvePendingSelection(t, e, 0)
	if len(p.Hand) != 0 || len(p.Deck) != 1 {
		t.Fatal("declining the replacement should not draw")
	}
}

func TestItemDrawAndDiscardOrder(t *testing.T) {
	t.Run("silverleaf waits for draw choice", func(t *testing.T) {
		e := setupReportedBugEngine(t)
		p, q := e.State.Players[0], e.State.Players[1]
		placeUnit(baseCard(t, "1311102"), 0, 0, 0, e)
		q.Deck = []*CardInstance{NewCardInstance(baseCard(t, "1021001"), 1, 1), NewCardInstance(baseCard(t, "1021002"), 1, 1)}
		e.triggerEffects(TriggerOnUseItem, NewCardInstance(baseCard(t, "2021101"), 0, 1), nil, nil)
		resolvePendingSelection(t, e, 0, "draw:2")
		if a := e.State.PendingAction; a == nil || a.Type != "lost_silverleaf_discard" || len(a.Candidates) != 2 {
			t.Fatalf("discard must include both newly drawn cards, got %+v", a)
		}
		resolvePendingSelection(t, e, 0, p.Hand[0].InstanceID)
		if len(p.Hand) != 1 || len(p.Graveyard) != 1 {
			t.Fatal("silverleaf should finish with one discard")
		}
	})
	t.Run("radiance waits for discard effects", func(t *testing.T) {
		e := setupReportedBugEngine(t)
		p, q := e.State.Players[0], e.State.Players[1]
		p.Elements[model.ElementAir] = 1
		p.Hand = []*CardInstance{NewCardInstance(baseCard(t, "1321102"), 0, 1)}
		q.Hand = []*CardInstance{NewCardInstance(baseCard(t, "1021002"), 1, 1)}
		p.Deck = []*CardInstance{NewCardInstance(baseCard(t, "1021001"), 0, 1)}
		q.Deck = []*CardInstance{NewCardInstance(baseCard(t, "1021001"), 1, 1)}
		p.Equipment[0] = NewCardInstance(baseCard(t, "2511101"), 0, 1)
		if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
			"instance_id": p.Equipment[0].InstanceID, "ability_type": "ultimate",
		}}); err != nil {
			t.Fatal(err)
		}
		if a := e.State.PendingAction; a == nil || a.Type != "speckled_sparrow_discard_summon" || len(p.Hand)+len(q.Hand) != 0 {
			t.Fatal("both hands must be discarded before either player redraws")
		}
		resolvePendingSelection(t, e, 0)
		if len(p.Hand) != 1 || len(q.Hand) != 1 || len(p.Deck)+len(q.Deck) != 0 {
			t.Fatal("radiance should redraw both hands after discard choices")
		}
	})
}
