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
	c.damageFront(ctx, ctx.OpponentID, (attack-defense)/4)
	return nil
}

func (c Card3121111FireWall) OnDefend(ctx *EffectContext) error {
	if !boolFromData(ctx.ExtraData, "defense_success") || !cardInstanceInSlice(spellInstancesFromData(ctx.ExtraData, "defense_skills"), ctx.Source) {
		return nil
	}
	attacker, _ := ctx.ExtraData["attacker"].(int)
	attack, _ := ctx.ExtraData["attack_power"].(int)
	defense, _ := ctx.ExtraData["defense_power"].(int)
	c.damageFront(ctx, attacker, (defense-attack)/4)
	return nil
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
