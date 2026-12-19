package bot

import (
	"encoding/json"
	"eraofarcane/game"
	"os"
	"testing"
)

func TestDreamWaterPinnedDeckMatchesWebCatalog(t *testing.T) {
	raw, err := os.ReadFile("../../web/assets/preconstructed-decks.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Decks []struct{ ID, DeckCode string }
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	for _, deck := range catalog.Decks {
		if deck.ID == "王权纷争/幻梦水" {
			if deck.DeckCode != DreamWaterDeckCode {
				t.Fatal("AI deck differs from the player recipe")
			}
			profileFixture(t, DreamWaterProfileID, ProfileID, 431)
			return
		}
	}
	t.Fatal("missing 幻梦水 in the catalog")
}

func TestDreamKeepsWaterSourcesBehindHealthyHero(t *testing.T) {
	hero := &card{Type: "人物", Life: 5, Position: &game.Position{Col: 1, Row: 1}}
	d := dreamPosition{state: state{You: player{Hero: hero}}, spellDamage: 2, pressure: 5}
	d.You.Units[1][1] = hero
	for _, id := range []string{dreamWolf, dreamMammoth, dreamAntimage} {
		pos, ok := d.placement(&card{Number: id})
		if !ok || pos.Row != 2 {
			t.Fatalf("%s should develop behind the hero, got %+v", id, pos)
		}
	}
	pos, ok := d.placement(&card{Number: dreamFish})
	if !ok || pos.Row != 0 {
		t.Fatalf("flying fish should take the exposed front: %+v", pos)
	}
	for col := 0; col < 3; col++ {
		for row := 1; row <= 2; row++ {
			if d.You.Units[col][row] == nil {
				d.You.Units[col][row] = &card{Position: &game.Position{Col: col, Row: row}}
			}
		}
	}
	for _, id := range []string{dreamWolf, dreamMammoth} {
		if pos, ok := d.placement(&card{Number: id}); ok {
			t.Fatalf("%s should wait when the only vacancies are in front of the hero: %+v", id, pos)
		}
	}
}

func TestDreamLearnsMindWhenDiscountAndRefreshAreBudgeted(t *testing.T) {
	mind := &card{Number: dreamMind, LearnCost: map[string]int{"水": 6}}
	d := dreamPosition{nextWater: 9, available: map[string]int{"水": 7}}
	if d.learnValue(mind) > 0 {
		t.Fatal("excess water alone should not trigger learning Mind Sea")
	}
	d.You.Hand = append(d.You.Hand, &card{Number: dreamSpring, Cost: map[string]int{"水": 1}})
	if d.learnValue(mind) > 0 {
		t.Fatal("discount without a payable refresh should not trigger learning")
	}
	d.You.Hand = append(d.You.Hand, &card{Number: dreamWendy, Cost: map[string]int{"水": 6}})
	if d.learnValue(mind) > 0 {
		t.Fatal("next turn cannot summon Wendy and afford both casts and the reset")
	}
	d.You.Hand[1] = &card{Number: dreamMage, Cost: map[string]int{"水": 3}}
	if d.learnValue(mind) <= 0 {
		t.Fatal("the spring, mage and two paid casts fit the schedule")
	}
	d.You.Pool = []*card{mind}
	d.nextWater, d.available["水"] = 7, 6
	if d.learnValue(mind) > 0 {
		t.Fatal("at full learning cost the spring would consume next turn's second cast")
	}
	mind.LearnCost["水"] = 5
	if d.learnValue(mind) <= 0 {
		t.Fatal("the enhanced learning discount leaves one water for the spring now")
	}
}

func TestDreamUsesCheapSpellToCompleteAnExposedHeroFinish(t *testing.T) {
	e := scenario(t)
	icicle := put(t, e, dreamIcicle, 0, 0, 0)
	mind := put(t, e, dreamMind, 0, 0, 0)
	e.State.Players[0].Skills[1] = icicle
	mind.Statuses["使用费用水-1"] = 1
	e.State.Players[0].Elements["水"] = 3
	e.State.Players[1].Hero.CurrentLife = 2
	p, _ := NewForProfile(DreamWaterProfileID)
	d := next(t, e, p, 0)
	if d.Action.Action != "cast_spell" || d.Action.Data["instance_id"] != icicle.InstanceID {
		t.Fatalf("ice spike and mind sea together finish the exposed hero: %+v", d)
	}
	if err := e.HandleAction(0, d.Action); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
		t.Fatal(err)
	}
	d = next(t, e, p, 0)
	if d.Action.Action != "cast_spell" || d.Action.Data["instance_id"] != mind.InstanceID {
		t.Fatalf("the remaining water should pay for mind sea: %+v", d)
	}
}

func TestDreamHoldsBlockedMindUntilWendyCanFundASecondCast(t *testing.T) {
	e := scenario(t)
	mind := put(t, e, dreamMind, 0, 0, 0)
	mind.Statuses["使用费用水-1"] = 1
	e.State.Players[0].Hero.IsHorizontal = true
	e.State.Players[0].Elements["水"] = 4
	guard := put(t, e, dreamRivers, 1, 0, 0)
	guard.PowerBonus = 8
	e.State.Players[1].Elements["水"] = 1
	p, _ := NewForProfile(DreamWaterProfileID)
	if d := next(t, e, p, 0); d.Action.Action != "end_turn" {
		t.Fatalf("do not waste the opening cast into a known defense: %+v", d)
	}
	wendy := put(t, e, dreamWendy, 0, 0, 2)
	wendy.IsHorizontal = true
	if d := next(t, e, p, 0); d.Action.Action != "end_turn" {
		t.Fatalf("the reset alone is not enough to afford another cast: %+v", d)
	}
	e.State.Players[0].Elements["水"] = 6
	cast := next(t, e, p, 0)
	if cast.Action.Action != "cast_spell" || cast.Action.Data["instance_id"] != mind.InstanceID {
		t.Fatalf("the second cast is funded, start the chain: %+v", cast)
	}
	if err := e.HandleAction(0, cast.Action); err != nil {
		t.Fatal(err)
	}
	reset := next(t, e, p, 0)
	if err := e.HandleAction(0, reset.Action); err != nil {
		t.Fatal(err)
	}
	if mind.IsHorizontal || wendy.UsedThisTurn != 1 || e.State.Players[0].Elements["水"] != 2 {
		t.Fatalf("the spell must be ready before the defense window: %+v", reset)
	}
}

func TestDreamRecyclesRippleForTheExposedHero(t *testing.T) {
	hero := &card{ID: "enemy-hero", Type: "人物", Life: 3, Position: &game.Position{Col: 1, Row: 1}}
	d := dreamPosition{state: state{Opponent: player{Hero: hero}}}
	d.Opponent.Units[1][1] = hero
	ripple := &card{Number: dreamRipple}
	setup := &card{Number: dreamSpring}
	if d.recoveryValue(ripple) <= d.recoveryValue(setup) {
		t.Fatal("the three points to finish the exposed hero outweigh another discount")
	}
}

func TestDreamSeeksWallKeeperOnlyUnderSpellPressure(t *testing.T) {
	guard := &card{Number: dreamGuard, Type: "伙伴", Cost: map[string]int{"水": 7}, Gain: map[string]int{"水": 3}}
	mage := &card{Number: dreamMage, Type: "伙伴", Cost: map[string]int{"水": 3}}
	d := dreamPosition{state: state{You: player{Hero: &card{Life: 6}}}, nextWater: 9, defense: 5}
	if d.summonValue(guard) > 0 || d.searchValue(guard) >= d.searchValue(mage) {
		t.Fatal("no damaging spell to cover, so Wall Keeper should wait")
	}
	d.spellDamage, d.pressure = 4, 8
	if d.summonValue(guard) < 800 || d.searchValue(guard) <= d.searchValue(mage) {
		t.Fatal("visible lethal pressure should prioritize finding and deploying Wall Keeper")
	}
	d.guardActive = true
	if d.summonValue(guard) > 0 {
		t.Fatal("already protected through the next turn should preserve the next copy")
	}
}

func TestDreamUsesOneDedicatedDefenseToBoostAnotherInDuel(t *testing.T) {
	e := scenario(t)
	e.State.CurrentTurn = 1
	defender := e.State.Players[0]
	wall := put(t, e, dreamMirrorWall, 0, 0, 0)
	put(t, e, dreamRivers, 0, 0, 0)
	defender.Skills[1] = wall
	defender.Elements["水"] = 3
	defender.Hero.CurrentLife = 1
	strike := put(t, e, dreamMind, 1, 0, 0)
	strike.PowerBonus = 2
	e.State.Players[1].Elements["水"] = 3
	cast := action("cast_spell", map[string]any{"instance_id": strike.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 1})
	if err := e.HandleAction(1, cast); err != nil {
		t.Fatal(err)
	}
	p, _ := NewForProfile(DreamWaterProfileID)
	d := next(t, e, p, 0)
	mains, _ := d.Action.Data["skill_ids"].([]any)
	boosts, _ := d.Action.Data["boost_ids"].([]any)
	if d.Action.Action != "defend" || len(mains) != 1 || len(boosts) != 1 || mains[0] == boosts[0] {
		t.Fatalf("the only adequate defense uses one main and one boost: %+v", d)
	}
	if err := e.HandleAction(0, d.Action); err != nil {
		t.Fatal(err)
	}
	if defender.Hero.CurrentLife != 1 || defender.Hero.Statuses[game.StatusStun] > 0 {
		t.Fatal("combined defense did not protect the hero")
	}
}

func TestDreamRetainsPaymentForDefenseAfterIceDissolve(t *testing.T) {
	e := scenario(t)
	e.State.CurrentTurn = 1
	defender := e.State.Players[0]
	wall := put(t, e, dreamMirrorWall, 0, 0, 0)
	ice := put(t, e, dreamDispel, 0, 0, 0)
	put(t, e, dreamRivers, 0, 0, 0)
	defender.Skills[1], defender.Skills[2] = wall, ice
	defender.Elements["水"] = 5
	defender.Hero.CurrentLife = 1
	cold := put(t, e, dreamCold, 1, 0, 0)
	icicle := put(t, e, dreamIcicle, 1, 0, 0)
	icicle.PowerBonus = 1
	strike := put(t, e, dreamMind, 1, 0, 0)
	e.State.Players[1].Skills[1], e.State.Players[1].Skills[2] = cold, icicle
	e.State.Players[1].Elements["水"] = 5
	cast := action("cast_spell", map[string]any{"instance_id": strike.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 1, "boost_ids": []string{cold.InstanceID, icicle.InstanceID}})
	if err := e.HandleAction(1, cast); err != nil {
		t.Fatal(err)
	}
	p, _ := NewForProfile(DreamWaterProfileID)
	for _, expected := range []string{"react_spell", "resolve_action", "defend"} {
		d := next(t, e, p, 0)
		if d.Action.Action != expected {
			t.Fatalf("expected %s in the defense sequence, got %+v", expected, d)
		}
		if err := e.HandleAction(0, d.Action); err != nil {
			t.Fatal(err)
		}
	}
	if defender.Hero.CurrentLife != 1 || defender.Hero.Statuses[game.StatusStun] != 0 {
		t.Fatal("the reaction, one main defense and its boost should prevent the hit")
	}
}

func TestDreamDefenseCountsRemainingPublicLoad(t *testing.T) {
	e := scenario(t)
	put(t, e, dreamRivers, 1, 0, 0)
	payer := put(t, e, dreamFish, 1, 0, 0)
	observe := func() dreamPosition {
		t.Helper()
		obs, err := e.ObserveDecision(0)
		if err != nil {
			t.Fatal(err)
		}
		var s state
		if err := json.Unmarshal(obs.State, &s); err != nil {
			t.Fatal(err)
		}
		s.EnemyDefenseLoad = obs.EnemyDefenseLoad
		s.EnemyDefenseStrict = obs.EnemyDefenseStrict
		if len(s.Opponent.Hand)+len(s.Opponent.Deck)+len(s.Opponent.Pool) != 0 {
			t.Fatal("opponent private zones visible")
		}
		return newDreamPosition(s, obs.Cards)
	}
	if d := observe(); d.enemyDefense != 5 {
		t.Fatalf("vertical one-water source should pay for 百川归海: %d", d.enemyDefense)
	}
	payer.IsHorizontal = true
	if d := observe(); d.enemyDefense != 0 {
		t.Fatalf("spent source should not be counted: %d", d.enemyDefense)
	}
	payer.IsHorizontal = false
	payer.Statuses[game.StatusStun] = 1
	if d := observe(); d.enemyDefense != 0 {
		t.Fatalf("stunned source should not be counted: %d", d.enemyDefense)
	}
}

func TestDreamChangesRangeTowardRemainingLoads(t *testing.T) {
	e := scenario(t)
	mind := put(t, e, dreamMind, 0, 0, 0)
	e.State.Players[0].Elements["水"] = 8
	used := put(t, e, dreamMammoth, 1, 0, 0)
	used.IsHorizontal = true
	ready := put(t, e, dreamMammoth, 1, 2, 0)
	hero := e.State.Players[1].Hero
	hero.ElementsGainBonus["火"] = 1
	cast := action("cast_spell", map[string]any{"instance_id": mind.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0})
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
		t.Fatal(err)
	}
	p, _ := NewForProfile(DreamWaterProfileID)
	obs, _ := e.ObserveDecision(0)
	if len(obs.NextSpellAreas) != 4 {
		t.Fatalf("next range should preview all four options: %+v", obs.NextSpellAreas)
	}
	d, _, err := p.Next(obs)
	if err != nil || d.Action.Action != "resolve_action" {
		t.Fatalf("invalid range decision: %+v %v", d, err)
	}
	selected := d.Action.Data["selected"].([]any)[0].(string)
	if err := e.HandleAction(0, d.Action); err != nil {
		t.Fatal(err)
	}
	coversReady := false
	for _, t := range obs.NextSpellAreas[selected] {
		for _, hit := range t.Impacts {
			coversReady = coversReady || hit.InstanceID == ready.InstanceID && hit.Stun > 0
		}
	}
	if !coversReady {
		t.Fatalf("chosen shape %s cannot stun the ready load", selected)
	}
}

func TestSharedDefenseValuesFreezeAndSpellsWithEffectDamage(t *testing.T) {
	for _, profile := range []string{ProfileID, ThunderlightProfileID, DawnProfileID, DreamWaterProfileID, CorrosionProfileID, RedMoonProfileID} {
		for _, number := range []string{"3221108", "3121111"} {
			t.Run(profile+"/"+number, func(t *testing.T) {
				e := scenario(t)
				e.State.CurrentTurn = 1
				target := put(t, e, dreamMammoth, 0, 0, 0)
				target.CurrentLife = 2
				target.IsHorizontal = true
				target.ElementsGainBonus["水"] = 2
				guard := put(t, e, dreamRivers, 0, 0, 0)
				guard.PowerBonus = 15
				e.State.Players[0].Elements["水"] = 4
				attacker := put(t, e, number, 1, 0, 0)
				if number == "3121111" {
					attacker.PowerBonus = 8
				}
				e.State.Players[1].Elements["水"] = 10
				e.State.Players[1].Elements["火"] = 10
				if err := e.HandleAction(1, action("cast_spell", map[string]any{"instance_id": attacker.InstanceID, "target_type": "unit", "target_col": 0, "target_row": 0})); err != nil {
					t.Fatal(err)
				}
				obs, _ := e.ObserveDecision(0)
				if hit := obs.Cards[target.InstanceID].Incoming; hit == nil ||
					number == "3121111" && hit.EffectDamage < target.CurrentLife ||
					number == "3221108" && hit.Freeze == 0 {
					t.Fatalf("status or effect damage missing from public preview: %+v", hit)
				}
				p, _ := NewForProfile(profile)
				d := next(t, e, p, 0)
				if d.Action.Action != "defend" {
					t.Fatalf("should prevent disabling or lethal side damage to high load: %+v", d)
				}
				if err := e.HandleAction(0, d.Action); err != nil {
					t.Fatal(err)
				}
				if target.CurrentLife != 2 || target.Statuses[game.StatusFreeze] != 0 {
					t.Fatal("completed defense should prevent the on-hit losses")
				}
			})
		}
	}
}

func TestDreamDispelCanOpenHitAgainstDefense(t *testing.T) {
	e := scenario(t)
	attacker := e.State.Players[0]
	defender := e.State.Players[1]
	dispel := put(t, e, dreamDispel, 0, 0, 0)
	mind := put(t, e, dreamMind, 0, 0, 0)
	attacker.Skills[1] = dispel
	attacker.Elements["水"] = 3
	attacker.Hero.ElementsGainBonus["水"] = 2
	guard := put(t, e, dreamRivers, 1, 0, 0)
	guard.PowerBonus = 8
	defender.Elements["水"] = 1
	p, _ := NewForProfile(DreamWaterProfileID)
	prepare := next(t, e, p, 0)
	if prepare.Action.Action != "consume" {
		t.Fatalf("should reserve the cost of ice dispel before committing a blockable spell: %+v", prepare)
	}
	if err := e.HandleAction(0, prepare.Action); err != nil {
		t.Fatal(err)
	}
	cast := next(t, e, p, 0)
	if cast.Action.Action != "cast_spell" || cast.Action.Data["instance_id"] != mind.InstanceID {
		t.Fatalf("expected the funded Mind Sea Maze: %+v", cast)
	}
	if err := e.HandleAction(0, cast.Action); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, action("defend", map[string]any{"skill_ids": []string{guard.InstanceID}})); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction == nil || e.State.PendingAction.Type != "dispel_defense_spell" {
		t.Fatal("missing offensive 冰封消解 window")
	}
	d := next(t, e, p, 0)
	startingLife := defender.Hero.CurrentLife
	if err := e.HandleAction(0, d.Action); err != nil {
		t.Fatal(err)
	}
	if defender.Hero.CurrentLife != startingLife-1 || !guard.IsHorizontal || !dispel.IsHorizontal {
		t.Fatal("nullifying defense power should let the hit through and preserve both paid uses")
	}
}
