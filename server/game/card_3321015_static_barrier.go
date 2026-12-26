package game

type Card3321015StaticBarrier struct{ AlwaysActive }

func (Card3321015StaticBarrier) ID() string { return "3321015" }

func (Card3321015StaticBarrier) Name() string { return "静电屏障" }

func (Card3321015StaticBarrier) MatchesSpellBattle(ctx *EffectContext) bool {
	if !isMainDefense(ctx) {
		return false
	}
	if success, known := ctx.ExtraData["defense_success"].(bool); !known || success {
		return false
	}
	return true
}

func (b Card3321015StaticBarrier) OnDefend(ctx *EffectContext) error {
	if !b.MatchesSpellBattle(ctx) {
		return nil
	}
	attackerID, _ := ctx.ExtraData["attacker"].(int)
	attacker := ctx.Engine.State.Players[attackerID]
	row := attacker.GetFrontRow()
	if row < 0 {
		return nil
	}
	targets := ctx.Engine.unitCandidates(attackerID, "enemy", true, func(u *CardInstance) bool {
		return u.Position != nil && u.Position.Row == row && !ctx.Engine.hasStealthFromOpponent(ctx.PlayerID, u) && !ctx.Engine.rejectsNegativeStatusApplication(u, StatusStun)
	})
	if len(targets) == 0 {
		return nil
	}
	apply := func(ids []string) {
		unit := selectedUnitFromCandidates(ctx.Engine, ids, targets)
		if unit != nil && ctx.Engine.addStatus(unit, StatusStun, 1) {
			ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{"source": cardToInfo(ctx.Source), "target": cardToInfo(unit), "effect": "apply_status", "status": StatusStun, "amount": 1}})
		}
	}
	if len(targets) == 1 {
		apply([]string{targets[0]["instance_id"].(string)})
	} else {
		ctx.Engine.SetPendingAction(ctx.PlayerID, "static_barrier_stun", "静电屏障 · 选择前排敌人晕眩", targets, 1, 1, apply)
	}
	return nil
}
