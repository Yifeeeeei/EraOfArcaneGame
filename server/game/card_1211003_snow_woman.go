package game

type Card1211003SnowWoman struct{ AlwaysActive }

func (Card1211003SnowWoman) ID() string { return "1211003" }

func (Card1211003SnowWoman) Name() string { return "\"雪女\" 天户凌" }

func (Card1211003SnowWoman) OnEnter(ctx *EffectContext) error {
	ctx.Source.Statuses["引魔"] = 1
	return nil
}

func (Card1211003SnowWoman) MatchesDraw(ctx *EffectContext) bool {
	if !boolFromData(ctx.ExtraData, "searched") || ctx.ExtraData["drawn_player"] != ctx.PlayerID ||
		ctx.Target == nil || ctx.Target.Card == nil || !triggeredTurnAvailable(ctx.Source) {
		return false
	}
	// Do not disclose the element of an opponent's hidden search in the
	// turn player's ordering menu. Check the actual card again on resolution.
	return (ctx.Engine.State.CurrentTurn != ctx.PlayerID || isWaterCard(ctx.Target)) &&
		len(ctx.Engine.enemyUnitsInSpellRange(ctx.PlayerID)) > 0
}

func (b Card1211003SnowWoman) OnDraw(ctx *EffectContext) error {
	if !b.MatchesDraw(ctx) || !isWaterCard(ctx.Target) {
		return nil
	}
	e, source, playerID := ctx.Engine, ctx.Source, ctx.PlayerID
	targets := e.enemyUnits(playerID, true, func(target *CardInstance) bool {
		return target.Position != nil && e.isInSpellRangeOn(playerID, target.OwnerID, target.Position.Col, target.Position.Row, false)
	})
	if len(targets) == 0 || !useTriggeredTurn(source) {
		return nil
	}
	e.SetPendingAction(playerID, "snow_woman_freeze_after_search",
		"雪女:你检索了水纹卡牌,选择1个法力范围内的敌人冻结1", targets, 1, 1, func(selected []string) {
			target := selectedUnitFromCandidates(e, selected, targets)
			if target != nil {
				e.addStatus(target, StatusFreeze, 1)
			}
		})
	return nil
}
