package game

type Card2421005PetrifyScroll struct{ AlwaysActive }

func (Card2421005PetrifyScroll) ID() string   { return "2421005" }
func (Card2421005PetrifyScroll) Name() string { return "石化卷轴" }

func (Card2421005PetrifyScroll) OnUseItem(ctx *EffectContext) error {
	e := ctx.Engine
	eligible := func(unit *CardInstance) bool {
		return e.acceptsCardEffect(ctx.Source, unit) && !e.hasStealthFromOpponent(ctx.PlayerID, unit)
	}
	candidates := append(e.alliedUnits(ctx.PlayerID, true, eligible), e.enemyUnits(ctx.PlayerID, true, eligible)...)
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingAction(ctx.PlayerID, "petrify_scroll", "石化卷轴:选择1个单位石化2", candidates, 1, 1,
		func(selected []string) {
			if unit := selectedUnitFromCandidates(e, selected, candidates); unit != nil && eligible(unit) {
				e.applyExplicitSpellHitStatuses(ctx.Source, unit)
			}
		})
	return nil
}
