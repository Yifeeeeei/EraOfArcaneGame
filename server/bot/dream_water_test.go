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
	for _, profile := range []string{ProfileID, ThunderlightProfileID, DawnProfileID, DreamWaterProfileID} {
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
	attacker.Elements["水"] = 5
	guard := put(t, e, dreamRivers, 1, 0, 0)
	guard.PowerBonus = 2
	defender.Elements["水"] = 1
	cast := action("cast_spell", map[string]any{"instance_id": mind.InstanceID, "target_type": "unit", "target_col": 1, "target_row": 1})
	if err := e.HandleAction(0, cast); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, action("defend", map[string]any{"skill_ids": []string{guard.InstanceID}})); err != nil {
		t.Fatal(err)
	}
	if e.State.PendingAction == nil || e.State.PendingAction.Type != "dispel_defense_spell" {
		t.Fatal("missing offensive 冰封消解 window")
	}
	p, _ := NewForProfile(DreamWaterProfileID)
	d := next(t, e, p, 0)
	startingLife := defender.Hero.CurrentLife
	if err := e.HandleAction(0, d.Action); err != nil {
		t.Fatal(err)
	}
	if defender.Hero.CurrentLife != startingLife-1 || !guard.IsHorizontal || !dispel.IsHorizontal {
		t.Fatal("nullifying defense power should let the hit through and preserve both paid uses")
	}
}
