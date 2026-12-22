package game

import (
	"testing"

	"eraofarcane/model"
)

func TestMarisBeforeSpellDamage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		shield int
		attack int
		loss   int
		jade   bool
	}{
		{"shared shield breaks", 1, 2, 1, false},
		{"shield absorbs whole hit", 2, 2, 0, false},
		{"emerald blocks overflow", 2, 3, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, spell := displaySpellDuel(t, "3121004")
			e.SetManualTriggerOrder(1, true)
			attacker, defender := e.State.Players[0], e.State.Players[1]
			defender.Hero = placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
			defender.Elements[model.ElementLight] = 0
			a := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
			b := placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)
			if tc.jade {
				equipEmeraldForTest(t, e, 1)
			} else {
				defender.Shield = tc.shield
			}
			spell.AttackBonus = tc.attack - spell.Card.Attack
			if err := e.HandleAction(0, modifierAttack(spell)); err != nil {
				t.Fatal(err)
			}
			if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
				t.Fatal(err)
			}
			if p := e.State.PendingAction; p == nil || p.Type != "maris_gain_light" || defender.Shield != tc.shield ||
				a.CurrentLife != 2 || b.CurrentLife != 2 || attacker.SpellHitsThisTurn != 0 {
				t.Fatalf("expected a choice before applying the shared shield or damage, pending=%v shield=%d", p, defender.Shield)
			}
			resolvePendingSelection(t, e, 1, defender.Hero.InstanceID)
			if e.State.PendingAction != nil || e.State.PendingSpell != nil || !defender.Hero.UltimateUsed ||
				defender.Shield != 0 || a.CurrentLife != 2-tc.loss || b.CurrentLife != 2-tc.loss ||
				defender.Elements[model.ElementLight] != 4*tc.loss {
				t.Fatalf("area damage after one choice: pending=%v shield=%d life=%d,%d light=%d",
					e.State.PendingAction, defender.Shield, a.CurrentLife, b.CurrentLife, defender.Elements[model.ElementLight])
			}
			if attacker.SpellHitsThisTurn != 1 || attacker.SpellHitTargetsThisTurn != 2 || attacker.SpellDamageThisTurn != 2*tc.loss {
				t.Fatalf("spell resumed incorrectly: hits=%d targets=%d damage=%d",
					attacker.SpellHitsThisTurn, attacker.SpellHitTargetsThisTurn, attacker.SpellDamageThisTurn)
			}
		})
	}
}

func TestMarisDecliningAllocatedEffectCoversWholeBatch(t *testing.T) {
	e, _ := displaySpellDuel(t, "3121001")
	defender := e.State.Players[1]
	defender.Hero = placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
	a := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	b := placeUnit(baseCard(t, "1121102"), 1, 1, 0, e)
	aLife, bLife := a.CurrentLife, b.CurrentLife
	ripple := e.newCardInstance(baseCard(t, "2201103"), 0, 1)
	if err := (Card2201103DreamRipple{}).OnUseItem(&EffectContext{Engine: e, PlayerID: 0, OpponentID: 1, Source: ripple}); err != nil {
		t.Fatal(err)
	}
	resolvePendingSelection(t, e, 0, a.InstanceID, b.InstanceID)
	if p := e.State.PendingAction; p == nil || p.Type != "maris_gain_light" || a.CurrentLife != aLife || b.CurrentLife != bLife {
		t.Fatalf("expected a single choice before allocating damage, got %v", p)
	}
	resolvePendingSelection(t, e, 1)
	if e.State.PendingAction != nil || defender.Hero.UltimateUsed || a.CurrentLife != aLife-2 || b.CurrentLife != bLife-1 {
		t.Fatalf("declining should apply the entire effect without prompting again, life=%d,%d pending=%v",
			a.CurrentLife, b.CurrentLife, e.State.PendingAction)
	}
	e.ApplyDamage(DamageRequest{Target: a, Source: ripple, Amount: 1, Kind: "effect"})
	if p := e.State.PendingAction; p == nil || p.Type != "maris_gain_light" {
		t.Fatal("a subsequent, independent effect should offer the ultimate again")
	}
}

func TestMarisResumesDeathrattleAfterOriginalSpell(t *testing.T) {
	e, spell := displaySpellDuel(t, "3121001")
	own := e.State.Players[0]
	own.Hero = placeUnit(baseCard(t, "4511001"), 0, 1, 1, e)
	own.Elements[model.ElementLight] = 0
	enemy := placeUnit(baseCard(t, "1621016"), 1, 0, 0, e)
	spell.AttackBonus = enemy.CurrentLife - spell.Card.Attack
	life := own.Hero.CurrentLife
	if err := e.HandleAction(0, modifierAttack(spell)); err != nil {
		t.Fatal(err)
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if p := e.State.PendingAction; p == nil || p.Type != "maris_gain_light" || p.PlayerID != 0 || own.Hero.CurrentLife != life {
		t.Fatalf("the deathrattle should offer Maris a choice before its retaliation, got %v", p)
	}
	resolvePendingSelection(t, e, 0, own.Hero.InstanceID)
	if e.State.PendingAction != nil || e.State.PendingSpell != nil || e.State.Phase != PhaseMain ||
		own.Hero.CurrentLife != life-2 || own.Elements[model.ElementLight] != 2 || len(e.State.Players[1].Graveyard) != 1 {
		t.Fatalf("deathrattle should resume exactly once: phase=%v life=%d light=%d",
			e.State.Phase, own.Hero.CurrentLife, own.Elements[model.ElementLight])
	}
}

func TestMarisOnlyEnemyDamageUntilNextOwnTurnEnds(t *testing.T) {
	for _, start := range []int{0, 1} {
		e, spell := displaySpellDuel(t, "3121001")
		e.State.FirstPlayer, e.State.CurrentTurn = 0, start
		defender := e.State.Players[1]
		maris := placeUnit(baseCard(t, "4511001"), 1, 1, 1, e)
		defender.Hero = maris
		defender.Elements[model.ElementLight] = 0
		hit := func(source *CardInstance) {
			e.ApplyDamage(DamageRequest{Target: maris, Amount: 1, Source: source, Kind: "spell"})
		}
		defender.Shield = 1
		companion := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
		e.ApplyDamage(DamageRequest{Target: companion, Amount: 1, Source: maris})
		e.ApplyDamage(DamageRequest{Target: companion, Amount: 1})
		if e.State.PendingAction != nil || defender.Shield != 1 {
			t.Fatal("self-inflicted and unattributed damage should not offer the ultimate")
		}
		hit(spell)
		if e.State.PendingAction == nil || defender.Shield != 1 {
			t.Fatal("the ultimate must be available before the individual shield check")
		}
		resolvePendingSelection(t, e, 1)
		if defender.Shield != 0 || maris.UltimateUsed {
			t.Fatal("declining should consume the shield and leave the ultimate available")
		}
		hit(spell)
		resolvePendingSelection(t, e, 1, maris.InstanceID)
		hit(maris)
		if defender.Elements[model.ElementLight] != 2 {
			t.Fatal("only the first enemy hit after activation should reward light so far")
		}
		finishTurn := func() {
			e.clearTemporaryModifiersAtTurnEnd(e.State.CurrentTurn)
			e.State.CurrentTurn = 1 - e.State.CurrentTurn
			if e.State.CurrentTurn == e.State.FirstPlayer {
				e.State.TurnNumber++
			}
		}
		if start == 1 {
			finishTurn()
		}
		finishTurn()
		hit(spell)
		if defender.Elements[model.ElementLight] != 4 {
			t.Fatalf("start %d: must reward light during the next own turn", start)
		}
		finishTurn()
		hit(spell)
		if defender.Elements[model.ElementLight] != 4 || e.State.PendingAction != nil {
			t.Fatalf("start %d: must expire without another prompt after the next own turn", start)
		}
	}
}
