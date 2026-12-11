package game

import (
	"eraofarcane/model"
	"testing"
)

func TestMainSpellScrollAcceptsLearnedSpellAndHandScrollBoosts(t *testing.T) {
	e := setupEffectTest(t)
	p0 := e.State.Players[0]
	main := e.newCardInstance(baseCard(t, "2121003"), 0, 1)
	handBoost := e.newCardInstance(main.Card, 0, 1)
	learned := readySkill(baseCard(t, "3121001"), 0)
	p0.Hand = []*CardInstance{main, handBoost}
	p0.Skills[0] = learned
	p0.Elements[model.ElementFire] = 8
	target := placeUnit(baseCard(t, "1021002"), 1, 0, 0, e)
	target.CurrentLife = 8
	data := map[string]any{
		"instance_id": main.InstanceID, "target_col": 0, "target_row": 0,
		"boost_ids": []any{main.InstanceID, learned.InstanceID},
	}
	action := ActionMessage{Action: "use_item", Data: data}
	if err := e.HandleAction(0, action); err == nil {
		t.Fatal("the main scroll cannot also boost its own cast")
	}
	if len(p0.Hand) != 2 || learned.IsHorizontal || p0.Elements[model.ElementFire] != 8 {
		t.Fatal("invalid declarations must leave hand, orientation and payment intact")
	}
	data["boost_ids"] = []any{learned.InstanceID, handBoost.InstanceID}
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	cast := e.State.PendingSpell
	if cast == nil || cast.Skill != main || cast.TotalPower != 11 || len(cast.PowerSources) != 3 {
		t.Fatalf("expected both boosts in the main scroll's declared power, got %+v", cast)
	}
	if !learned.IsHorizontal || len(p0.Hand) != 0 || len(p0.Graveyard) != 2 ||
		p0.Elements[model.ElementFire] != 3 || spellUsePaymentTotal(main) != 2 {
		t.Fatal("main and boost costs should be paid once, with both scrolls discarded and the skill tapped")
	}
	if err := e.HandleAction(1, ActionMessage{Action: "no_defend"}); err != nil {
		t.Fatal(err)
	}
	if target.CurrentLife != 7 {
		t.Fatalf("the boosted spell should use the main scroll's attack, life = %d", target.CurrentLife)
	}
}
