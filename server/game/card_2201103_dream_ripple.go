package game

type Card2201103DreamRipple struct{ AlwaysActive }

func (Card2201103DreamRipple) ID() string { return "2201103" }

func (Card2201103DreamRipple) Name() string { return "幻创之梦-波纹" }

func (Card2201103DreamRipple) OnUseItem(ctx *EffectContext) error {
	candidates := ctx.Engine.frontRowEnemyCandidates(ctx.PlayerID)
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetAllocatedPendingAction(ctx.PlayerID, "dream_ripple_damage",
		"幻创之梦-波纹:选择前排敌人分配共计3点伤害", candidates, 1, min(3, len(candidates)), 3,
		func(selected []string) {
			if len(selected) == 0 {
				return
			}
			allocations := map[string]int{}
			order := make([]string, 0, len(selected))
			for _, id := range selected {
				if allocations[id] == 0 {
					order = append(order, id)
				}
				allocations[id]++
			}
			for remaining := 3 - len(selected); remaining > 0 && len(order) > 0; remaining-- {
				allocations[order[0]]++
			}
			for _, id := range order {
				target := ctx.Engine.selectedFrontRowEnemy(ctx.PlayerID, id, candidates)
				if target == nil {
					continue
				}
				ctx.Engine.ApplyDamage(DamageRequest{Target: target, Amount: allocations[id], Kind: "effect", SourcePlayer: ctx.PlayerID, SourceKnown: true, Source: ctx.Source})
			}
		})
	return nil
}
