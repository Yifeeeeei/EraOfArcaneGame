package game

import "testing"

func bloodSandDuel(t *testing.T) (*Engine, func(int)) {
	t.Helper()
	e, own := displaySpellDuel(t, "3411102")
	other := readySkill(own.Card, 1)
	e.State.Players[1].Skills[0] = other
	initial := []int{e.currentSpellPower(own), e.currentSpellPower(other)}
	return e, func(want int) {
		t.Helper()
		for seat, array := range []*CardInstance{own, other} {
			if got := e.currentSpellPower(array) - initial[seat]; got != want {
				t.Errorf("seat %d: Blood Sand gained %d power, want %d", seat, got, want)
			}
		}
	}
}

func TestBloodSandOkoruDrawDamage(t *testing.T) {
	e, checkGain := bloodSandDuel(t)
	p := e.State.Players[0]
	okoru := placeUnit(baseCard(t, "1611001"), 0, 0, 0, e)
	first := NewCardInstance(baseCard(t, "1021001"), 0, 1)
	second := NewCardInstance(baseCard(t, "1021002"), 0, 1)
	p.Deck = []*CardInstance{first, second}
	life := p.Hero.CurrentLife
	e.triggerEffects(TriggerOnEnter, okoru, nil, nil)
	resolvePendingSelection(t, e, 0, first.InstanceID, second.InstanceID)
	if p.DrawCountThisTurn != 2 || life-p.Hero.CurrentLife != 2 || p.Hero.DamageTakenThisTurn != 2 {
		t.Fatalf("Okoru: draws=%d life lost=%d damage=%d", p.DrawCountThisTurn, life-p.Hero.CurrentLife, p.Hero.DamageTakenThisTurn)
	}
	checkGain(2)
}

func TestBloodSandVoodooDollCopiedDamage(t *testing.T) {
	e, checkGain := bloodSandDuel(t)
	doll := NewCardInstance(baseCard(t, "2621002"), 0, 1)
	e.State.Players[0].Equipment[0] = doll
	attacker := placeUnit(baseCard(t, "1021013"), 0, 1, 0, e)
	target := placeUnit(baseCard(t, "1021002"), 1, 1, 0, e)
	e.triggerEffects(TriggerOnEquip, doll, nil, nil)
	resolvePendingSelection(t, e, 0, attacker.InstanceID, target.InstanceID)
	if err := e.HandleAction(0, ActionMessage{Action: "attack", Data: map[string]any{
		"attacker_id": attacker.InstanceID, "target_col": 1, "target_row": 0,
	}}); err != nil {
		t.Fatal(err)
	}
	checkGain(0)
	resolvePendingSelection(t, e, 0, attacker.InstanceID)
	if attacker.CurrentLife != attacker.Card.Life-1 || target.CurrentLife != target.Card.Life-1 ||
		doll.Statuses["暗影标记"] != 2 || e.State.PendingAction != nil {
		t.Fatalf("expected a single copy: attacker=%d target=%d marks=%v pending=%v",
			attacker.CurrentLife, target.CurrentLife, doll.Statuses, e.State.PendingAction)
	}
	checkGain(1)
}
