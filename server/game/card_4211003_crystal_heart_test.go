package game

import "testing"

func TestCrystalHeartFreezesOnlySkillZoneSpells(t *testing.T) {
	for _, zone := range []string{"skill", "bound", "scroll", "virtual", "learned copy", "scroll copy"} {
		t.Run(zone, func(t *testing.T) {
			e, skill := displaySpellDuel(t, "3221003")
			own := e.State.Players[0]
			own.Hero = placeUnit(baseCard(t, "4211003"), 0, 1, 1, e)
			target := placeUnit(baseCard(t, "1121102"), 1, 0, 0, e)
			spell := skill
			expected := 0
			switch zone {
			case "skill":
				expected = 1
			case "bound":
				own.Skills[0] = nil
				own.Hero.BoundSkills = []*CardInstance{skill}
			case "scroll":
				spell = e.newCardInstance(baseCard(t, "2121011"), 0, 1)
				own.Hand = []*CardInstance{spell}
			case "virtual":
				// An independent copy of a learned card has no skill slot.
				spell = e.cloneVirtualSpell(skill, 0, 1)
			case "learned copy":
				own.Skills[1] = readySkill(baseCard(t, "3311101"), 0)
				spell = e.copiedSpellForm(own.Skills[1], skill)
				expected = 1
			case "scroll copy":
				scroll := e.newCardInstance(baseCard(t, "2221104"), 0, 1)
				own.Hand = []*CardInstance{scroll}
				own.LastLowCostWaterSpell = skill
				spell = e.copiedSpellForm(scroll, skill)
			}
			if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
				"instance_id": own.Hero.InstanceID, "ability_type": "ultimate",
			}}); err != nil {
				t.Fatal(err)
			}
			aim := SpellTarget{Type: "unit", Position: *target.Position}
			cast := &SpellCast{AttackerID: 0, Skill: spell, Target: aim, TotalPower: spell.Card.Power}
			impacts := e.decisionIncomingImpacts(cast, 1, []*CardInstance{target})
			e.resolveSpellHit(0, spell, aim, nil, nil)
			if len(impacts) != 1 || impacts[0].Freeze != expected || target.Statuses[StatusFreeze] != expected {
				t.Fatalf("expected freeze %d for %s, preview=%+v actual=%d", expected, zone, impacts, target.Statuses[StatusFreeze])
			}
		})
	}
}
