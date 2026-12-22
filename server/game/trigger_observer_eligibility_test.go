package game

import "testing"

func checkObserver(t *testing.T, e *Engine, trigger EffectTrigger, source, target *CardInstance, data map[string]any, want bool) {
	t.Helper()
	before := source.UsedThisTurn
	entries := e.cardTriggers(trigger, source, target, data)
	if len(entries) > 1 || (len(entries) == 1) != want {
		t.Fatalf("%s, %s: got %d triggers, want present=%t", source.Card.Name, triggerName(trigger), len(entries), want)
	}
	if source.UsedThisTurn != before {
		t.Fatalf("%s spent a use while collecting triggers", source.Card.Name)
	}
}

func TestManualMoonshadowCanResetOnAttackOrFailedDefense(t *testing.T) {
	for _, tc := range []struct {
		name  string
		seat  int
		bound bool
	}{
		{"attacking", 0, false}, {"failed defense", 1, false}, {"bound observer", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setupEffectTest(t)
			e.SetManualTriggerOrder(0, true)
			a, d := e.State.Players[0], e.State.Players[1]
			a.Hand, d.Hand = nil, nil
			setAllElements(a, 10)
			setAllElements(d, 10)
			unit := placeUnit(baseCard(t, "1021003"), 1, 0, 0, e)
			unit.CurrentLife = 8
			before := unit.CurrentLife
			main, def := readySkill(baseCard(t, "3121001"), 0), readySkill(baseCard(t, "3121001"), 1)
			moon := readySkill(baseCard(t, "3621108"), tc.seat)
			if tc.seat == 0 {
				main = moon
				def.Statuses[StatusWeaken] = 1
			} else {
				main.Statuses[StatusWeaken] = 1
				main.PowerBonus = 6
				if tc.bound {
					moon.IsHorizontal = true
					d.Hero.BoundSkills = []*CardInstance{moon}
				} else {
					def = moon
				}
			}
			a.Skills[0], d.Skills[0] = main, def
			if err := e.HandleAction(0, modifierAttack(main)); err != nil {
				t.Fatal(err)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{"skill_ids": []any{def.InstanceID}}}); err != nil {
				t.Fatal(err)
			}
			p := e.State.PendingAction
			if p == nil || p.Type != "moonshadow_reset" || p.PlayerID != tc.seat || p.Candidates[0]["instance_id"] != moon.InstanceID || !moon.IsHorizontal || moon.UsedThisTurn != 0 || unit.CurrentLife != before {
				t.Fatalf("expected one reset prompt before resolving damage, got %+v", p)
			}
			resolvePendingSelection(t, e, tc.seat, moon.InstanceID)
			if moon.IsHorizontal || moon.UsedThisTurn != 1 || unit.CurrentLife >= before {
				t.Fatalf("reset or resumed damage missing, horizontal=%t uses=%d life=%d", moon.IsHorizontal, moon.UsedThisTurn, unit.CurrentLife)
			}
			checkDeathOrderFinished(t, e)
		})
	}
}

func TestManualBattleFiltersDefenseSuccessButKeepsHiddenRune(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(0, true)
	p := e.State.Players[1]
	setAllElements(p, 5)
	main := readySkill(baseCard(t, "3121001"), 0)
	def := readySkill(baseCard(t, "3221103"), 1)
	boost := readySkill(baseCard(t, "3121001"), 1)
	moon := readySkill(baseCard(t, "3621108"), 0)
	p.Skills[0], p.Skills[1] = def, boost
	def.IsHorizontal, boost.IsHorizontal = true, true
	data := map[string]any{"attack_skill": main, "defense_skills": []*CardInstance{def}, "defense_boosts": []*CardInstance{boost},
		"defender": 1, "attacker": 0, "defense_success": false}
	rune := readySkill(baseCard(t, "2021115"), 1)
	rune.IsSetCounter, rune.IsHorizontal, rune.SlotIndex = true, true, 0
	p.Equipment[0] = rune
	checkObserver(t, e, TriggerOnDefend, def, nil, data, false)
	checkObserver(t, e, TriggerOnDefend, moon, main, data, false)
	boost.Statuses[StatusWeaken] = 1
	checkObserver(t, e, TriggerOnDefend, moon, main, data, true)
	checkObserver(t, e, TriggerOnDefend, rune, main, data, false)
	entries := e.fieldTriggers(TriggerOnDefend, 1, main, data)
	if len(entries) != 1 || !entries[0].private || entries[0].source != nil {
		t.Fatalf("hidden rune must stay private even after a failed defense, got %+v", entries)
	}
	e.runTriggerGroup("防御", entries)
	resolvePendingSelection(t, e, 1, rune.InstanceID)
	if def.IsHorizontal || !boost.IsHorizontal {
		t.Fatal("rune should only reset the main defense")
	}
	checkDeathOrderFinished(t, e)
	data["defense_success"] = true
	checkObserver(t, e, TriggerOnDefend, def, nil, data, true)
	checkObserver(t, e, TriggerOnDefend, readySkill(baseCard(t, "2511002"), 0), main, data, false)
	checkObserver(t, e, TriggerOnDefend, readySkill(baseCard(t, "2511002"), 1), main, data, true)
	checkObserver(t, e, TriggerOnDefend, readySkill(baseCard(t, "2601001"), 0), main, data, true)
	checkObserver(t, e, TriggerOnDefend, readySkill(baseCard(t, "2601001"), 1), main, data, false)
}

func TestManualSpellObserversDistinguishOwnAndFieldEffects(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(0, true)
	a, d := e.State.Players[0], e.State.Players[1]
	a.Hand, d.Hand = nil, nil
	setAllElements(a, 10)
	target := placeUnit(baseCard(t, "1021003"), 1, 0, 0, e)
	main := readySkill(baseCard(t, "3121109"), 0)
	a.Skills[0] = main
	for i, id := range []string{"3021002", "3021004", "3121110", "3121109"} {
		a.Skills[i+1] = readySkill(baseCard(t, id), 0)
	}
	if err := e.HandleAction(0, modifierAttack(main)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	checkDeathOrderFinished(t, e)
	water := readySkill(baseCard(t, "3221001"), 0)
	own := readySkill(baseCard(t, "3021002"), 0)
	cast := map[string]any{"cast_player": 0}
	checkObserver(t, e, TriggerOnSpellCast, own, nil, cast, true)
	checkObserver(t, e, TriggerOnSpellCast, own, water, cast, false)
	bow := readySkill(baseCard(t, "2211002"), 1)
	checkObserver(t, e, TriggerOnSpellCast, bow, own, cast, false)
	checkObserver(t, e, TriggerOnSpellCast, bow, water, cast, true)
	wave := readySkill(baseCard(t, "3221101"), 0)
	checkObserver(t, e, TriggerOnSpellCast, wave, water, cast, false)
	wave.Statuses[StatusAbilityDuration] = 1
	checkObserver(t, e, TriggerOnSpellCast, wave, water, cast, true)
	checkObserver(t, e, TriggerOnSpellCast, wave, main, cast, false)
	arsonist := readySkill(baseCard(t, "1121013"), 0)
	checkObserver(t, e, TriggerOnSpellCast, arsonist, main, cast, true)
	checkObserver(t, e, TriggerOnSpellCast, arsonist, water, cast, false)
	useTriggeredTurn(arsonist)
	checkObserver(t, e, TriggerOnSpellCast, arsonist, main, cast, false)
	hit := map[string]any{"spell_source": main, "attacker": 0}
	checkObserver(t, e, TriggerOnSpellHit, main, target, hit, true)
	checkObserver(t, e, TriggerOnSpellHit, a.Skills[4], main, hit, false)
	passion := readySkill(baseCard(t, "3121007"), 0)
	checkObserver(t, e, TriggerOnSpellHit, passion, main, hit, false)
	passion.Statuses[StatusAbilityDuration] = 2
	checkObserver(t, e, TriggerOnSpellHit, passion, main, hit, true)
	hit["attacker"] = 1
	checkObserver(t, e, TriggerOnSpellHit, passion, main, hit, false)
	hit["spell_source"], hit["attacker"] = water, 0
	checkObserver(t, e, TriggerOnSpellHit, passion, water, hit, false)
	guard := readySkill(baseCard(t, "1021110"), 1)
	checkObserver(t, e, TriggerOnSpellHitBeforeDamage, guard, water, hit, true)
	d.Shield = 1
	checkObserver(t, e, TriggerOnSpellHitBeforeDamage, guard, water, hit, false)
}

func TestManualHitOrdersOnlyTheSpellAndMatchingAura(t *testing.T) {
	e := setupEffectTest(t)
	e.SetManualTriggerOrder(0, true)
	a, d := e.State.Players[0], e.State.Players[1]
	a.Hand, d.Hand = nil, nil
	setAllElements(a, 10)
	placeUnit(baseCard(t, "1021003"), 1, 0, 0, e)
	for i, id := range []string{"3121109", "3121007", "3221015", "3021002", "3121110"} {
		a.Skills[i] = readySkill(baseCard(t, id), 0)
	}
	d.Skills[0] = readySkill(baseCard(t, "3121007"), 1)
	for _, aura := range []*CardInstance{a.Skills[1], a.Skills[2], d.Skills[0]} {
		aura.Statuses[StatusAbilityDuration] = 1
	}
	if err := e.HandleAction(0, modifierAttack(a.Skills[0])); err != nil {
		t.Fatal(err)
	}
	fire := a.Elements["火"]
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	ids := deathOrderTokens(t, e, "3121007", "3121109")
	if len(a.Hand) != 0 || a.Elements["火"] != fire {
		t.Fatal("hit effects started before the order was chosen")
	}
	resolvePendingSelection(t, e, 0, ids...)
	if len(a.Hand) != 1 || len(d.Hand) != 0 || a.Elements["火"] != fire+3 {
		t.Fatalf("the friendly aura and main spell should each resolve once, hands=%d/%d fire=%d", len(a.Hand), len(d.Hand), a.Elements["火"])
	}
	checkDeathOrderFinished(t, e)
}

func TestManualUnitItemAndTurnObserversFilterAtCollection(t *testing.T) {
	e := setupReportedBugEngine(t)
	e.SetManualTriggerOrder(0, true)
	card := func(id string) *CardInstance { return readySkill(baseCard(t, id), 0) }
	bloodSand := e.skillContext(0, card("3411102"))
	if turnStartForEligible(bloodSand, 1) {
		t.Fatal("no payment on the empty board")
	}
	enemy := placeUnit(baseCard(t, "1021003"), 1, 0, 0, e)
	if !turnStartForEligible(bloodSand, 1) {
		t.Fatal("opponent should be allowed to pay life")
	}
	sprite := card("1121001")
	checkObserver(t, e, TriggerOnConsume, sprite, nil, nil, true)
	checkObserver(t, e, TriggerOnConsume, sprite, enemy, nil, false)
	chain := card("2611101")
	checkObserver(t, e, TriggerOnConsume, chain, enemy, nil, false)
	enemy.Statuses[soulChainUnitKey(chain)] = 1
	checkObserver(t, e, TriggerOnConsume, chain, enemy, nil, true)
	gospel := card("3521101")
	consumed := map[string]any{"consumed_player": 0}
	checkObserver(t, e, TriggerOnConsume, gospel, sprite, consumed, false)
	checkObserver(t, e, TriggerOnConsume, gospel, card("1521101"), consumed, true)
	hero := card("4511002")
	checkObserver(t, e, TriggerOnUseItem, hero, card("2501001"), nil, true)
	checkObserver(t, e, TriggerOnUseItem, hero, card("2021015"), nil, false)
	general := card("1111002")
	checkObserver(t, e, TriggerOnUnitEnter, general, sprite, nil, false)
	checkObserver(t, e, TriggerOnUnitEnter, general, enemy, nil, true)
	collector := card("1011101")
	checkObserver(t, e, TriggerOnCardEnter, collector, sprite, map[string]any{"entered_player": 0}, false)
	checkObserver(t, e, TriggerOnCardEnter, collector, card("2211002"), map[string]any{"entered_player": 0, "equipped": true}, true)
	executor := card("1611002")
	checkObserver(t, e, TriggerOnFriendlyDeath, executor, sprite, nil, false)
	checkObserver(t, e, TriggerOnFriendlyDeath, executor, sprite, map[string]any{"death_cause": DeathCauseDevour}, true)
	garden := card("1611102")
	checkObserver(t, e, TriggerOnDeath, garden, nil, nil, false)
	garden.AddAttachedBehavior(AttachedDeathrattleDamageEnemyHero{Amount: 1})
	checkObserver(t, e, TriggerOnDeath, garden, nil, nil, true)
	whale := card("1211002")
	ended := map[string]any{"ended_player": 0}
	checkObserver(t, e, TriggerOnTurnEnd, whale, nil, ended, false)
	whale.Statuses[leviathanCooldownStatus] = 1
	checkObserver(t, e, TriggerOnTurnEnd, whale, nil, ended, true)
	ended["ended_player"] = 1
	checkObserver(t, e, TriggerOnTurnEnd, whale, nil, ended, false)
}
