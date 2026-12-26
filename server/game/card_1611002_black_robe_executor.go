package game

type Card1611002BlackRobeExecutor struct{ AlwaysActive }

func (Card1611002BlackRobeExecutor) ID() string { return "1611002" }

func (Card1611002BlackRobeExecutor) Name() string { return "黑袍执行官 无心" }

func (Card1611002BlackRobeExecutor) MatchesFriendlyDeath(ctx *EffectContext) bool {
	cause, _ := ctx.ExtraData["death_cause"].(string)
	return ctx.Target != nil && ctx.Target.Card.IsCompanion() && (cause == DeathCauseSacrifice || cause == DeathCauseDevour)
}

func (b Card1611002BlackRobeExecutor) OnFriendlyDeath(ctx *EffectContext) error {
	if b.MatchesFriendlyDeath(ctx) {
		ctx.Source.Statuses["暗影标记"] += max(ctx.Target.CurrentLife, 0)
	}
	return nil
}

func (Card1611002BlackRobeExecutor) OnUltimate(ctx *EffectContext) error {
	targets, _ := (Card1611002BlackRobeExecutor{}).activationChoices(ctx)
	if len(targets) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "black_robe_executor_destroy",
		"黑袍执行官:选择法力范围内1个可支付暗影标记的伙伴消灭", targets, 1, 1,
		func(selected []string) {
			target := selectedUnitFromCandidates(ctx.Engine, selected, targets)
			if target == nil || target.Position == nil || !target.Card.IsCompanion() {
				return
			}
			cost := max(target.CurrentLife, 1)
			if ctx.Source.Statuses["暗影标记"] < cost {
				return
			}
			ctx.Source.Statuses["暗影标记"] -= cost
			ctx.Engine.destroyUnit(target, target.OwnerID)
		})
	return nil
}

func (Card1611002BlackRobeExecutor) activationChoices(ctx *EffectContext) ([]map[string]any, string) {
	targets := ctx.Engine.companionsInRange(ctx.PlayerID, cardHasPierce(ctx.Source), func(c *CardInstance) bool { return ctx.Source.Statuses["暗影标记"] >= max(c.CurrentLife, 1) })
	return targets, "没有暗影标记足够消灭的伙伴"
}
