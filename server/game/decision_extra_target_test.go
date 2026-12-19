package game

import (
	"testing"

	"eraofarcane/model"
)

func TestDecisionOffersPrintedExtraTargetsOnPairedBoard(t *testing.T) {
	for _, tc := range []struct {
		number string
		repeat bool
		back   bool
	}{
		{"3621107", true, false}, // 意志侵蚀 can hit the same enemy twice.
		{"3321001", false, true}, // 闪电链 can jump past the front row.
		{"3621002", false, false},
	} {
		t.Run(tc.number, func(t *testing.T) {
			e := setupTeamMatchTest(t)
			caster := e.State.Players[1]
			skill := readySkill(baseCard(t, tc.number), 1)
			caster.Skills[0] = skill
			caster.Elements[model.ElementShadow], caster.Elements[model.ElementAir] = 10, 10
			front := placeUnit(baseCard(t, "1021001"), 3, 0, 0, e)
			back := e.State.Players[3].Hero
			obs, err := e.ObserveDecision(1)
			if err != nil {
				t.Fatal(err)
			}
			single, repeated, rear := false, false, false
			for _, target := range obs.Cards[skill.InstanceID].Targets {
				if target.InstanceID != front.InstanceID {
					t.Fatalf("unexpected primary target %+v", target)
				}
				if target.ExtraTarget == nil {
					single = true
					continue
				}
				if len(target.Impacts) != 2 || target.Impacts[0].InstanceID != front.InstanceID {
					t.Fatalf("unexpected preview %+v", target)
				}
				switch target.Impacts[1].InstanceID {
				case front.InstanceID:
					repeated = true
				case back.InstanceID:
					rear = true
				default:
					t.Fatalf("extra target on wrong board %+v", target)
				}
			}
			if !single || repeated != tc.repeat || rear != tc.back {
				t.Fatalf("single=%t repeat=%t back=%t, targets=%+v", single, repeated, rear, obs.Cards[skill.InstanceID].Targets)
			}
		})
	}
}
