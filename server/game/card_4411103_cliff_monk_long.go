package game

import "eraofarcane/model"

type Card4411103CliffMonkLong struct{ AlwaysActive }

func (Card4411103CliffMonkLong) ID() string   { return "4411103" }
func (Card4411103CliffMonkLong) Name() string { return "岩壁修士 陇" }

func (Card4411103CliffMonkLong) MasteryMax() int          { return 8 }
func (Card4411103CliffMonkLong) MasteryThresholds() []int { return []int{4, 8} }

func (Card4411103CliffMonkLong) OnMastery(ctx *EffectContext, level int) error {
	switch level {
	case 4:
		ctx.Engine.addElementsGainBonus(ctx.Source, ctx.PlayerID, model.ElementEarth, 1, ctx.Source)
	case 8:
		ctx.Source.AttackBonus += 2
	}
	return nil
}
