package game

type Card1121113LavaFortHellhound struct{ AlwaysActive }

func (Card1121113LavaFortHellhound) ID() string { return "1121113" }

func (Card1121113LavaFortHellhound) Name() string { return "熔岩堡地狱犬" }

func (Card1121113LavaFortHellhound) MatchesConsumption(ctx *EffectContext) bool {
	if ctx == nil || ctx.Source == nil || ctx.Engine == nil || !triggeredTurnAvailable(ctx.Source) || ctx.ExtraData == nil {
		return false
	}
	if ctx.Target != nil && ctx.Target != ctx.Source {
		return false
	}
	if source, _ := ctx.ExtraData["consume_source"].(string); source == "" || source == ctx.Source.Card.Number {
		return false
	}
	return true
}

func (b Card1121113LavaFortHellhound) OnConsume(ctx *EffectContext) error {
	if !b.MatchesConsumption(ctx) {
		return nil
	}
	candidates := append(ctx.Engine.friendlyUnits(ctx.PlayerID, true, nil), ctx.Engine.enemyUnits(ctx.PlayerID, true, func(card *CardInstance) bool {
		return card.Position != nil && ctx.Engine.isInSpellRangeOn(ctx.PlayerID, card.OwnerID, card.Position.Col, card.Position.Row, false)
	})...)
	if len(candidates) == 0 {
		return nil
	}
	if !useTriggeredTurn(ctx.Source) {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "lava_fort_hellhound_damage",
		"熔岩堡地狱犬:选择法力范围内2个不同单位各造成1点伤害", candidates, min(2, len(candidates)), min(2, len(candidates)),
		func(selected []string) {
			seen := map[string]bool{}
			for _, id := range selected {
				if seen[id] {
					continue
				}
				seen[id] = true
				target := ctx.Engine.findUnitByInstanceID(id)
				if target == nil || target.Card == nil || target.Position == nil {
					continue
				}
				if target.OwnerID != ctx.PlayerID && !ctx.Engine.isInSpellRangeOn(ctx.PlayerID, target.OwnerID, target.Position.Col, target.Position.Row, false) {
					continue
				}
				ctx.Engine.ApplyDamage(DamageRequest{Target: target, Amount: 1, Kind: "effect", SourcePlayer: ctx.PlayerID, SourceKnown: true, Source: ctx.Source})
			}
		})
	return nil
}
