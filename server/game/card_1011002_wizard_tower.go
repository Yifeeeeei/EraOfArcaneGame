package game

import (
	"slices"

	"eraofarcane/model"
)

type Card1011002WizardTower struct{ AlwaysActive }

func (Card1011002WizardTower) ID() string { return "1011002" }

func (Card1011002WizardTower) Name() string { return "巫师之塔 通天阁" }

func (Card1011002WizardTower) HasGlobalSpellRange() bool {
	return true
}

func (Card1011002WizardTower) OnEnter(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	// Count every skill on this board, including bindings that occupy no slot.
	for _, source := range ctx.Engine.ruleSources(ps) {
		if source.Card != nil && source.Card.IsSkill() && slices.Contains(model.AllElements, source.Card.Category) {
			ps.Elements[source.Card.Category]++
		}
	}
	ctx.Source.Statuses["全场法力范围"] = 1
	return nil
}
