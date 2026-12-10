package game

import "eraofarcane/model"

type Card3121111FireWall struct{ AlwaysActive }

func (Card3121111FireWall) ID() string                      { return "3121111" }
func (Card3121111FireWall) Name() string                    { return "火墙术" }
func (Card3121111FireWall) DefenseOnlyBoostElement() string { return model.ElementFire }

func (c Card3121111FireWall) OnSpellHit(ctx *EffectContext) error {
	if ctx.ExtraData["spell_source"] != ctx.Source {
		return nil
	}
	attack, _ := ctx.ExtraData["power"].(int)
	defense, _ := ctx.ExtraData["defense_power"].(int)
	c.damageFront(ctx, ctx.OpponentID, fireWallDamage(attack, defense))
	return nil
}

func (c Card3121111FireWall) OnDefend(ctx *EffectContext) error {
	if !boolFromData(ctx.ExtraData, "defense_success") || !cardInstanceInSlice(spellInstancesFromData(ctx.ExtraData, "defense_skills"), ctx.Source) {
		return nil
	}
	attacker, _ := ctx.ExtraData["attacker"].(int)
	attack, _ := ctx.ExtraData["attack_power"].(int)
	defense, _ := ctx.ExtraData["defense_power"].(int)
	c.damageFront(ctx, attacker, fireWallDamage(defense, attack))
	return nil
}

func fireWallDamage(power, opposingPower int) int {
	return max(0, power-opposingPower) / 4
}

func (Card3121111FireWall) previewHit(e *Engine, spell *SpellCast, defender int, _ []*CardInstance, impacts map[*CardInstance]*DecisionImpact) {
	damage := fireWallDamage(spell.TotalPower, 0)
	board := e.State.Players[defender]
	front := board.GetFrontRow()
	if front < 0 || damage == 0 {
		return
	}
	shield := board.Shield
	for _, column := range board.Units {
		unit := column[front]
		if unit == nil {
			continue
		}
		impact := impacts[unit]
		if impact == nil {
			impact = &DecisionImpact{InstanceID: unit.InstanceID}
			impacts[unit] = impact
		}
		if impact.Damage >= unit.CurrentLife || e.temporaryDamageAndNegativeImmunityActive(unit) || unit.Statuses[scatterAwayUntilPlayerStartStatus] > 0 {
			continue
		}
		event := DamageRequest{Target: unit, Source: spell.Skill, Amount: damage, Kind: "effect", Element: model.ElementFire}
		ctx := &EffectContext{Engine: e, Source: unit, Target: unit, PlayerID: defender, OpponentID: spell.AttackerID, ExtraData: event.triggerData()}
		ctx.ExtraData["damage"] = damage
		if b, ok := cardBehavior(unit).(DamagePreventionBehavior); ok && b.HasActiveDamagePrevention(unit) && b.PreventsDamage(ctx) {
			continue
		}
		if e.fieldDamagePreventionSource(unit, defender, ctx.ExtraData) != nil {
			continue
		}
		adjusted := e.adjustedDamage(damageEventFromContext(ctx))
		if unit.Statuses[sturdyScrollShieldUntilStatus] >= e.State.TurnNumber {
			adjusted = max(0, adjusted-unit.Statuses[sturdyScrollShieldStatus])
		}
		blocked := min(shield, max(0, adjusted))
		shield -= blocked
		impact.EffectDamage = e.planDamageModifiers(unit, max(0, adjusted-blocked), defender, ctx.ExtraData).Amount
		if impact.EffectDamage >= unit.CurrentLife && (e.lightShelterActive(unit) || unit.Statuses["防止致命"] > 0 && unit.Statuses[lightShelterUntilStatus] == 0) {
			impact.EffectDamage = 0
		}
	}
}

func (Card3121111FireWall) damageFront(ctx *EffectContext, seat, damage int) {
	if damage <= 0 {
		return
	}
	e := ctx.Engine
	board := e.State.Players[seat]
	front := board.GetFrontRow()
	if front < 0 {
		return
	}
	actual, _ := ctx.ExtraData["actual_damage_by_instance"].(map[string]int)
	e.beginResolution()
	defer e.endResolution()
	for _, column := range board.Units {
		unit := column[front]
		if unit != nil {
			e.ApplyDamage(DamageRequest{Target: unit, Source: ctx.Source, Amount: damage, Kind: "effect", Element: model.ElementFire, ActualDamage: actual})
		}
	}
}
