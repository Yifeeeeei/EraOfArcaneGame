package game

import "eraofarcane/model"

type Card3221111FrostBreath struct{ AlwaysActive }

func (Card3221111FrostBreath) ID() string   { return "3221111" }
func (Card3221111FrostBreath) Name() string { return "寒冰之息" }

func (Card3221111FrostBreath) SpellHitStatuses(*EffectContext) map[string]int {
	return map[string]int{StatusFreeze: 1}
}

func (Card3221111FrostBreath) BoostHitStatuses(spell *CardInstance) map[string]int {
	if spell != nil && spell.Card.Category == model.ElementWater {
		return map[string]int{StatusFreeze: 1}
	}
	return nil
}
