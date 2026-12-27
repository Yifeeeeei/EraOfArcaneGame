package game

type Card4511002Ailimer struct{ AlwaysActive }

func (Card4511002Ailimer) ID() string { return "4511002" }

func (Card4511002Ailimer) Name() string { return "神之眷子 爱里默" }

func (Card4511002Ailimer) OnEnter(ctx *EffectContext) error {
	ailimerShuffleShacklesOnce(ctx)
	ailimerUnlockIfShacklesCleared(ctx)
	return nil
}

func (Card4511002Ailimer) OnTurnStart(ctx *EffectContext) error {
	ailimerShuffleShacklesOnce(ctx)
	ailimerUnlockIfShacklesCleared(ctx)
	return nil
}

func (Card4511002Ailimer) MatchesItemUse(ctx *EffectContext) bool {
	return ctx.Target != nil && ctx.Target.Card != nil && ctx.Target.Card.Number == "2501001"
}

func (b Card4511002Ailimer) HasActiveEnemyGraveyardEntry(hero *CardInstance) bool {
	return !b.HasActiveUltimate(hero)
}

func (b Card4511002Ailimer) OnEnemyGraveyardEntry(ctx *EffectContext) {
	if b.MatchesItemUse(ctx) {
		ailimerUnlockIfShacklesCleared(ctx)
	}
}

func (b Card4511002Ailimer) OnUseItem(ctx *EffectContext) error {
	b.OnEnemyGraveyardEntry(ctx)
	return nil
}

func (Card4511002Ailimer) HasActiveUltimate(card *CardInstance) bool {
	return card != nil && card.Statuses["爱里默解放"] > 0
}

func (Card4511002Ailimer) OnUltimate(ctx *EffectContext) error {
	candidates, _ := (Card4511002Ailimer{}).activationChoices(ctx)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "ailimer_remove_cards", "爱里默:移除最多3张非人物场上卡牌", candidates, 0, min(3, len(candidates)), func(selected []string) {
		for _, id := range selected {
			ctx.Engine.removeFieldCardFromGameByID(id)
		}
	})
	return nil
}

func (Card4511002Ailimer) activationChoices(ctx *EffectContext) ([]map[string]any, string) {
	candidates := ctx.Engine.nonHeroFieldCardCandidates(ctx.PlayerID)
	return candidates, "没有可移除的非人物牌"
}
