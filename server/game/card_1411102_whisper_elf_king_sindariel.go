package game

import "eraofarcane/model"

type Card1411102WhisperElfKingSindariel struct{ AlwaysActive }

func (Card1411102WhisperElfKingSindariel) ID() string { return "1411102" }

func (Card1411102WhisperElfKingSindariel) Name() string { return "谧语精灵王 辛达瑞尔" }

func (Card1411102WhisperElfKingSindariel) OnEnter(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.PlayerID < 0 || ctx.PlayerID >= len(ctx.Engine.State.Players) {
		return nil
	}
	var hits, hitTargets, damage int
	for _, seat := range ctx.Engine.enemySeats(ctx.PlayerID) {
		opponent := ctx.Engine.State.Players[seat]
		hits += opponent.SpellHitsLastTurn
		hitTargets += opponent.SpellHitTargetsLastTurn
		damage += opponent.SpellDamageLastTurn
	}
	maxTargets := 0
	if hits >= 3 {
		maxTargets++
	}
	if hitTargets >= 3 {
		maxTargets++
	}
	if damage >= 3 {
		maxTargets++
	}
	if maxTargets == 0 {
		return nil
	}
	candidates := ctx.Engine.enemyUnits(ctx.PlayerID, true, func(unit *CardInstance) bool {
		return !ctx.Engine.hasStealthFromOpponent(ctx.PlayerID, unit)
	})
	if len(candidates) == 0 {
		return nil
	}
	if maxTargets > len(candidates) {
		maxTargets = len(candidates)
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "sindariel_entry_damage",
		"谧语精灵王 辛达瑞尔:选择敌人造成2点伤害", candidates, 0, maxTargets,
		func(selected []string) {
			for _, id := range selected {
				target := findEnemyCardCandidate(ctx.Engine, ctx.PlayerID, id, candidates)
				if target == nil || !ctx.Engine.unitInOwnerGrid(target, target.OwnerID) {
					continue
				}
				ctx.Engine.ApplyDamage(DamageRequest{Target: target, Amount: 2, Kind: "effect", Element: model.ElementEarth, Source: ctx.Source, SourcePlayer: ctx.PlayerID, SourceKnown: true})
			}
		})
	return nil
}
