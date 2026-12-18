package bot

import (
	"testing"

	"eraofarcane/cards"
	"eraofarcane/game"
)

func TestDuelPoliciesSelectOneMainAndAHandScrollBoost(t *testing.T) {
	for _, profile := range []string{ProfileID, ThunderlightProfileID, DawnProfileID, DreamWaterProfileID, CorrosionProfileID, RedMoonProfileID} {
		for _, kind := range []string{"skill", "scroll"} {
			t.Run(profile+"/"+kind, func(t *testing.T) {
				e := scenario(t)
				p := e.State.Players[0]
				p.Hero.CurrentLife = 1
				scroll := game.NewCardInstance(cards.PlayableCardDB["2121003"], 0, 1)
				p.Hand = []*game.CardInstance{scroll}
				p.Elements["火"] = 2
				needed := 12
				if kind == "skill" {
					// 巨岩崩落 cannot be a boost. Its only legal pairing is as
					// the eight-power main with a four-power scroll boost.
					put(t, e, "3421103", 0, 0, 0)
					p.Elements["地"] = 3
				} else {
					p.Hand = append(p.Hand, game.NewCardInstance(cards.PlayableCardDB["2121003"], 0, 1))
					p.Elements["火"], needed = 4, 8
				}
				incomingHeroSpell(t, e, "3121001")
				e.State.PendingSpell.TotalPower = needed
				policy, err := NewForProfile(profile)
				if err != nil {
					t.Fatal(err)
				}
				d := next(t, e, policy, 0)
				mains, _ := d.Action.Data[kind+"_ids"].([]any)
				boosts, _ := d.Action.Data["boost_ids"].([]any)
				if d.Action.Action != "defend" || len(mains) != 1 || len(boosts) != 1 || mains[0] == boosts[0] {
					t.Fatalf("expected one %s main and a scroll boost, got %+v", kind, d)
				}
				if err := e.HandleAction(0, d.Action); err != nil {
					t.Fatal(err)
				}
				if p.Hero.CurrentLife != 1 || len(p.Hand) != 0 || e.State.PendingSpell != nil {
					t.Fatal("defense should use both sources and prevent lethal damage")
				}
			})
		}
	}
}
