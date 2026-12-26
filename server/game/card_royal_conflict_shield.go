package game

type royalShieldOnEnter struct {
	AlwaysActive
	id     string
	name   string
	amount int
}

func (c royalShieldOnEnter) ID() string   { return c.id }
func (c royalShieldOnEnter) Name() string { return c.name }
func (c royalShieldOnEnter) OnEnter(ctx *EffectContext) error {
	ctx.Engine.gainPlayerShield(ctx.PlayerID, c.amount)
	return nil
}

type Card1421102EmeraldGuard struct{ AlwaysActive }

func (Card1421102EmeraldGuard) ID() string   { return "1421102" }
func (Card1421102EmeraldGuard) Name() string { return "翡翠守卫" }
func (Card1421102EmeraldGuard) OnEnter(ctx *EffectContext) error {
	if ctx.Engine.State.Players[ctx.PlayerID].Shield == 0 {
		ctx.Engine.gainPlayerShield(ctx.PlayerID, 2)
	}
	return nil
}

type Card1021110RockWallGuard struct{ AlwaysActive }

func (Card1021110RockWallGuard) ID() string   { return "1021110" }
func (Card1021110RockWallGuard) Name() string { return "岩壁护卫军" }
func (Card1021110RockWallGuard) MatchesIncomingHit(ctx *EffectContext) bool {
	if ctx == nil || ctx.Source == nil || ctx.Source.UltimateUsed || !isEnemySpellCast(ctx) {
		return false
	}
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	return ps != nil && ps.Shield <= 0
}

func (b Card1021110RockWallGuard) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	if !b.MatchesIncomingHit(ctx) {
		return nil
	}
	ctx.Engine.gainPlayerShield(ctx.PlayerID, 2)
	ctx.Source.UltimateUsed = true
	return nil
}

type Card2011101ArcaneArmorSky struct{ AlwaysActive }

func (Card2011101ArcaneArmorSky) ID() string   { return "2011101" }
func (Card2011101ArcaneArmorSky) Name() string { return "奥术铠甲 天穹" }
func (Card2011101ArcaneArmorSky) OnEnter(ctx *EffectContext) error {
	ctx.Engine.gainPlayerShield(ctx.PlayerID, 4)
	return nil
}

func (Card2011101ArcaneArmorSky) ModifyShieldGain(_ *CardInstance, amount int) int {
	return amount / 2
}

type Card2021102DemonBreakingBlade struct{ AlwaysActive }

func (Card2021102DemonBreakingBlade) ID() string   { return "2021102" }
func (Card2021102DemonBreakingBlade) Name() string { return "破魔之刃" }
func (Card2021102DemonBreakingBlade) OnEnter(ctx *EffectContext) error {
	ctx.Engine.losePlayerShield(ctx.OpponentID, 3)
	return nil
}

type Card2021113ArcaneBarrierScroll struct{ AlwaysActive }

func (Card2021113ArcaneBarrierScroll) ID() string   { return "2021113" }
func (Card2021113ArcaneBarrierScroll) Name() string { return "奥术结界卷轴" }
func (Card2021113ArcaneBarrierScroll) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	ctx.Engine.gainPlayerShield(ctx.PlayerID, 2)
	return nil
}

type Card2221102OceanShieldScroll struct{ AlwaysActive }

func (Card2221102OceanShieldScroll) ID() string   { return "2221102" }
func (Card2221102OceanShieldScroll) Name() string { return "海洋之盾卷轴" }
func (Card2221102OceanShieldScroll) OnUseItem(ctx *EffectContext) error {
	ctx.Engine.gainPlayerShield(ctx.PlayerID, 2)
	return nil
}

type Card2421107EmeraldBarrierScroll struct{ AlwaysActive }

func (Card2421107EmeraldBarrierScroll) ID() string   { return "2421107" }
func (Card2421107EmeraldBarrierScroll) Name() string { return "翡翠结界卷轴" }
func (Card2421107EmeraldBarrierScroll) OnUseItem(ctx *EffectContext) error {
	own := len(ctx.Engine.combatSpellsForSeats(ctx.Engine.teamSeats(ctx.PlayerID)))
	enemy := len(enemySpellInstancesIncludingBound(ctx.Engine, ctx.PlayerID))
	if diff := enemy - own; diff > 0 {
		ctx.Engine.gainPlayerShield(ctx.PlayerID, diff)
	}
	return nil
}

type Card2411101EmeraldImmortality struct{ AlwaysActive }

func (Card2411101EmeraldImmortality) ID() string   { return "2411101" }
func (Card2411101EmeraldImmortality) Name() string { return "翡翠永生" }

func (Card2411101EmeraldImmortality) BoardAuraActive(ctx *EffectContext) bool {
	return ctx.Engine.State.Players[ctx.PlayerID].Shield > 0
}

func (Card2411101EmeraldImmortality) OnEnter(ctx *EffectContext) error {
	hadShield := ctx.Engine.State.Players[ctx.PlayerID].Shield > 0
	ctx.Engine.gainPlayerShield(ctx.PlayerID, 2)
	if hadShield {
		ctx.Engine.applyHandLimitAuras(ctx.PlayerID, ctx.Engine.petrifiedHandLimitAuras(ctx.PlayerID, false), nil)
	}
	return nil
}

func (Card2411101EmeraldImmortality) OnCardStateChange(ctx *EffectContext, change CardStateChange) {
	if change.Status == StatusPetrify && change.Before > 0 && change.After == 0 && ctx.Engine.State.Players[ctx.PlayerID].Shield > 0 {
		ctx.Engine.applyHandLimitAuras(ctx.PlayerID, ctx.Engine.petrifiedHandLimitAuras(ctx.PlayerID, false), nil)
	}
}
func (Card2411101EmeraldImmortality) PreventsFieldDamage(ctx *EffectContext) bool {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	return ps != nil && (ps.Shield > 0 || ctx.ExtraData["shield_blocked_this_hit"] == true)
}

func (Card2411101EmeraldImmortality) AbsorbsWithPlayerShield() bool { return true }

func learnedSkillCount(ps *PlayerState) int {
	if ps == nil {
		return 0
	}
	count := 0
	for _, skill := range ps.Skills {
		if skill != nil {
			count++
		}
	}
	return count
}

func (Card2011101ArcaneArmorSky) PreventsShieldDecay(*CardInstance, int) bool { return true }
func (Card2411101EmeraldImmortality) SuppressesFieldStatus(ctx *EffectContext, target *CardInstance, status string) bool {
	return target != nil && target.Position != nil && isNegativeStatus(status) && ctx.Engine.State.Players[ctx.PlayerID].Shield > 0
}
