package game

import "fmt"

type Card2611101ErebosSoulChain struct{ AlwaysActive }

func (Card2611101ErebosSoulChain) ID() string   { return "2611101" }
func (Card2611101ErebosSoulChain) Name() string { return "厄瑞波斯的魂链" }

const erebosSoulChainMarkedUnitStatus = "厄瑞波斯的魂链标记物"

func (b Card2611101ErebosSoulChain) OnEnter(ctx *EffectContext) error {
	e := ctx.Engine
	candidates := e.enemyUnits(ctx.PlayerID, false, func(unit *CardInstance) bool {
		return !e.hasStealthFromOpponent(ctx.PlayerID, unit) && e.acceptsCardEffect(ctx.Source, unit)
	})
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingActionWithError(ctx.PlayerID, "erebos_soul_chain_mark", "厄瑞波斯的魂链:标记1个敌方伙伴",
		candidates, 1, 1, nil, false, func(selected []string, _ map[string]any) error {
			target := selectedUnitFromCandidates(e, selected, candidates)
			if target == nil || !e.unitStillOnField(target) || !e.isEnemy(ctx.PlayerID, target.OwnerID) ||
				!e.cardStillOnField(ctx.Source) || !e.acceptsCardEffect(ctx.Source, target) {
				return fmt.Errorf("厄瑞波斯的魂链的目标已失效")
			}
			b.ClearFieldExitState(e, ctx.Source)
			target.Statuses[soulChainUnitKey(ctx.Source)] = 1
			target.Statuses[erebosSoulChainMarkedUnitStatus]++
			return nil
		})
	return nil
}

func (Card2611101ErebosSoulChain) ClearFieldExitState(e *Engine, source *CardInstance) {
	key := soulChainUnitKey(source)
	for _, player := range e.State.Players {
		for _, unit := range e.ruleSources(player) {
			if unit.Statuses[key] > 0 {
				delete(unit.Statuses, key)
				unit.Statuses[erebosSoulChainMarkedUnitStatus]--
				if unit.Statuses[erebosSoulChainMarkedUnitStatus] <= 0 {
					delete(unit.Statuses, erebosSoulChainMarkedUnitStatus)
				}
			}
		}
	}
}

func (Card2611101ErebosSoulChain) MatchesConsumption(ctx *EffectContext) bool {
	return ctx.Target != nil && ctx.Engine.isEnemy(ctx.PlayerID, ctx.Target.OwnerID) && ctx.Target.Statuses[soulChainUnitKey(ctx.Source)] > 0
}

func (b Card2611101ErebosSoulChain) OnConsume(ctx *EffectContext) error {
	b.weakenAfterMarkedUnit(ctx, ctx.Target)
	return nil
}

func (b Card2611101ErebosSoulChain) OnEnemyOverexertPayment(ctx *EffectContext, event OverexertPaymentEvent) {
	for _, unit := range event.Units {
		b.weakenAfterMarkedUnit(ctx, unit)
	}
}

func (Card2611101ErebosSoulChain) weakenAfterMarkedUnit(ctx *EffectContext, unit *CardInstance) {
	e, source := ctx.Engine, ctx.Source
	if unit == nil || !e.isEnemy(ctx.PlayerID, unit.OwnerID) || unit.Statuses[soulChainUnitKey(source)] == 0 {
		return
	}
	for _, seat := range e.enemySeats(ctx.PlayerID) {
		for _, spell := range e.ruleSources(e.State.Players[seat]) {
			if isCombatSpellCard(spell.Card) && canInstanceBeWeakened(spell) && e.acceptsCardEffect(source, spell) {
				e.addStatus(spell, StatusWeaken, 1)
			}
		}
	}
}

func soulChainUnitKey(source *CardInstance) string { return "soul_chain_source:" + source.InstanceID }
