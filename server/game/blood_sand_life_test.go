package game

import (
	"testing"

	"eraofarcane/adventure/content"
)

func TestBloodSandCountsOnlyEffectLifeLost(t *testing.T) {
	e, array := displaySpellDuel(t, "3411102")
	victim := e.State.Players[1].Hero
	start := e.currentSpellPower(array)
	life := victim.CurrentLife
	e.ApplyDamage(DamageRequest{Target: victim, Amount: 1, Kind: "attack", Source: e.State.Players[0].Hero})
	e.ApplyDamage(DamageRequest{Target: victim, Amount: 1, Kind: "spell", Source: array, Spell: array.Card})
	e.ApplyDamage(DamageRequest{Target: victim, Amount: 1, Status: StatusBurn})
	if victim.CurrentLife != life-3 || e.currentSpellPower(array) != start {
		t.Fatal("ordinary attacks, spell damage and burn must not charge the array")
	}
	// An additional effect on a spell is distinct from the spell hit.
	ctx := &EffectContext{Engine: e, PlayerID: 0, Source: array}
	ctx.DealDamage(victim, 2)
	if got := displayedSpell(t, e)["power"]; victim.CurrentLife != life-5 || got != start+2 {
		t.Fatalf("enemy life lost=%d, displayed power=%v, want %d", life-victim.CurrentLife, got, start+2)
	}
}

func TestBloodSandCapturesOverkillBeforeTriggerOrder(t *testing.T) {
	e, checkGain := bloodSandDuel(t)
	victim := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	victim.CurrentLife = 1
	e.SetManualTriggerOrder(0, true)
	e.ApplyDamage(DamageRequest{Source: NewCardInstance(baseCard(t, "2521109"), 0, 1),
		Target: victim, Amount: 3, Kind: "punishment_rune"})
	ids := deathOrderTokens(t, e, "3411102", "3411102")
	if err := submitOrder(e, 0, ids[1], ids[0]); err != nil {
		t.Fatal(err)
	}
	checkGain(1)
}

func TestBloodSandBothPaymentsInManualOrder(t *testing.T) {
	e, checkGain := bloodSandDuel(t)
	e.SetManualTriggerOrder(0, true)
	hero := e.State.Players[0].Hero
	life := hero.CurrentLife
	order := func() {
		t.Helper()
		ids := deathOrderTokens(t, e, "3411102", "3411102")
		resolvePendingSelection(t, e, 0, ids[1], ids[0])
	}
	e.resolveTurnStartObservers(0)
	order()
	for range 2 {
		resolvePendingSelection(t, e, 0, hero.InstanceID+":")
	}
	// Both arrays observe each payment after the two start triggers finish.
	for gain := 1; gain <= 2; gain++ {
		order()
		checkGain(gain)
	}
	if hero.CurrentLife != life-2 || hero.DamageTakenThisTurn != 0 || e.State.PendingAction != nil {
		t.Fatal("expected exactly two life payments, no damage and no further prompts")
	}
}

func TestBloodSandAdventureLifeLoss(t *testing.T) {
	e, checkGain := bloodSandDuel(t)
	e.adventure = &adventureBattle{journey: "moon", AdventureConfig: AdventureConfig{Node: "m_cup", Hard: true, Aid: true}}
	p := e.State.Players[0]
	p.Shield = 3
	life := p.Hero.CurrentLife
	check := func(want int) {
		t.Helper()
		if lost := life - p.Hero.CurrentLife; lost != want || p.Shield != 3 || p.Hero.DamageTakenThisTurn != 0 {
			t.Fatalf("life lost=%d, want %d without damage or shield use", lost, want)
		}
		checkGain(want)
	}
	adventureAction(t, e, 0, "adventure_power", nil)
	check(0) // The first use is free.
	e.resolveHazard(content.Book.Nodes["m_cup"])
	check(2)
	e.adventure.invoked = false
	adventureAction(t, e, 0, "adventure_power", nil)
	check(3)
}
