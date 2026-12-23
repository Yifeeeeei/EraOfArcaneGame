package game

import (
	"maps"
	"testing"
)

func TestBloodFeastCannotDefend(t *testing.T) {
	for _, zone := range []string{"learned", "bound"} {
		for _, role := range []string{"main", "boost"} {
			t.Run(zone+"/"+role, func(t *testing.T) {
				e, attack := displaySpellDuel(t, "3121001")
				p := e.State.Players[1]
				placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
				wall := readySkill(baseCard(t, "3221004"), 1)
				feast := readySkill(baseCard(t, "3601101"), 1)
				p.Skills[0] = wall
				if zone == "bound" {
					markTransferredBoundSkill(feast)
					p.Hero.BoundSkills = []*CardInstance{feast}
				} else {
					p.Skills[1] = feast
				}
				if err := e.HandleAction(0, modifierAttack(attack)); err != nil {
					t.Fatal(err)
				}
				incoming, before := e.State.PendingSpell, maps.Clone(p.Elements)
				data := map[string]any{"skill_ids": []any{feast.InstanceID}}
				if role == "boost" {
					data = map[string]any{"skill_ids": []any{wall.InstanceID}, "boost_ids": []any{feast.InstanceID}}
				}
				if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: data}); err == nil {
					t.Fatalf("accepted Blood Feast as defense %s, tapped=%t, phase=%s", role, feast.IsHorizontal, e.State.Phase)
				}
				if feast.IsHorizontal || wall.IsHorizontal || !maps.Equal(before, p.Elements) ||
					e.State.PendingSpell != incoming || e.State.PendingAction != nil || e.State.Phase != PhaseDefenseWindow {
					t.Fatal("invalid defense spent resources or changed the defense window")
				}
				if err := e.HandleAction(1, ActionMessage{Action: "defend", Data: map[string]any{
					"skill_ids": []any{wall.InstanceID},
				}}); err != nil || !wall.IsHorizontal || e.State.PendingSpell != nil {
					t.Fatalf("corrected defense should still work: %v", err)
				}
			})
		}
	}
}

func TestBloodFeastOnlyAttacksFriendlyUnits(t *testing.T) {
	e, feast := displaySpellDuel(t, "3601101")
	for _, info := range []map[string]any{ruleInfoForCard(feast.Card), displayedSpell(t, e)} {
		if info["can_attack"] != true || info["can_be_boosted"] != true ||
			info["can_defend"] != false || info["can_defense_boost"] != false || info["can_attack_boost"] != false {
			t.Error("card view must offer Blood Feast only as a main attack that can receive boosts")
		}
	}
	obs, err := e.ObserveDecision(0)
	if err != nil {
		t.Fatal(err)
	}
	if opt := obs.Cards[feast.InstanceID]; !opt.CanCast || opt.CanDefend || opt.CanAttackBoost || opt.CanDefenseBoost {
		t.Error("bot and player must see the same legal uses")
	}
	other := readySkill(baseCard(t, "3121001"), 0)
	e.State.Players[0].Skills[1] = other
	placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
	placeUnit(baseCard(t, "1121102"), 0, 0, 0, e)
	if err := e.HandleAction(0, modifierAttack(other, feast)); err == nil {
		t.Fatal("Blood Feast cannot boost an attack")
	}
	action := modifierAttack(feast, other)
	action.Data["target_owner"] = float64(0)
	if err := e.HandleAction(0, action); err != nil {
		t.Fatal(err)
	}
	if p := e.State.PendingAction; p == nil || p.Type != "blood_feast_reward" || !other.IsHorizontal {
		t.Fatalf("boosted friendly attack should still grant the hit reward, pending=%+v", p)
	}
}
