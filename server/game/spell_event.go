package game

// SpellEvent separates the spell being observed from the observing card.
// The registry's map-shaped trigger envelope remains private plumbing; card
// predicates use this projection instead of guessing ownership from Target.
type SpellEvent struct {
	Spell            *CardInstance
	Caster           int
	CasterKnown      bool
	Purpose          skillPurpose
	Power, Damage    int
	BoostCount       int
	AffectedUnits    []*CardInstance
	DefenseSucceeded bool
	Timing           string
	Element          string
}

// A battle is shared by the attack, defense and observing cards. Membership
// in that battle alone never makes an observer or boost a main spell.
func isMainAttack(ctx *EffectContext) bool {
	if ctx == nil || ctx.Source == nil || !isCombatSpellCard(ctx.Source.Card) {
		return false
	}
	if attack, ok := ctx.ExtraData["attack_skill"]; ok {
		return attack == ctx.Source
	}
	event := ctx.SpellEvent()
	return event.Purpose == skillPurposeAttack && event.Spell == ctx.Source
}

func isMainDefense(ctx *EffectContext) bool {
	if ctx == nil || ctx.Source == nil || !isCombatSpellCard(ctx.Source.Card) {
		return false
	}
	data := ctx.ExtraData
	if _, ok := data["defense_skills"]; ok {
		mains := spellInstancesFromData(data, "defense_skills")
		return len(mains) == 1 && mains[0] == ctx.Source
	}
	if _, ok := data["purpose"]; ok {
		event := ctx.SpellEvent()
		return event.Purpose == skillPurposeDefend && event.Spell == ctx.Source
	}
	// Direct OnDefend callbacks can supply only the result and no roster.
	_, resultKnown := data["defense_success"]
	return resultKnown && ctx.Target == nil && data["attack_skill"] != ctx.Source &&
		!boolFromData(data, "boost_use") && !cardInstanceInSlice(spellInstancesFromData(data, "defense_boosts"), ctx.Source)
}

func (ctx *EffectContext) SpellEvent() SpellEvent {
	event := SpellEvent{Caster: -1, Purpose: skillPurposeAttack}
	if ctx == nil {
		return event
	}
	data := ctx.ExtraData
	event.Spell, _ = data["spell_source"].(*CardInstance)
	event.Caster, event.CasterKnown = data["attacker"].(int)
	if !event.CasterKnown {
		event.Caster, event.CasterKnown = data["cast_player"].(int)
	}
	if !event.CasterKnown {
		event.Caster = -1
	}
	if purpose, ok := data["purpose"].(string); ok && purpose != "" {
		event.Purpose = skillPurpose(purpose)
	} else if boolFromData(data, "defense_use") {
		event.Purpose = skillPurposeDefend
		if boolFromData(data, "boost_use") {
			event.Purpose = skillPurposeDefenseBoost
		}
	} else if boolFromData(data, "boost_use") || boolFromData(data, "attack_boost") {
		event.Purpose = skillPurposeAttackBoost
	}
	if event.Spell == nil {
		if attack, ok := data["attack_skill"].(*CardInstance); ok {
			event.Spell = attack
			if ctx.Source != nil && cardInstanceInSlice(spellInstancesFromData(data, "defense_skills"), ctx.Source) {
				event.Spell = ctx.Source
				event.Caster, event.CasterKnown = ctx.Source.OwnerID, true
				event.Purpose = skillPurposeDefend
			}
		} else if _, casting := data["cast_player"].(int); casting {
			// Own cast callbacks have no target. Field observers receive the
			// actual skill or scroll as the target of their callback.
			event.Spell = ctx.Target
			if event.Spell == nil {
				event.Spell = ctx.Source
			}
		}
	}
	event.Power = spellPowerFromData(data)
	event.Damage = damageFromData(data)
	event.BoostCount = intFromData(data, "boost_count", -1)
	event.DefenseSucceeded = boolFromData(data, "defense_success")
	event.Timing, _ = data["timing"].(string)
	event.AffectedUnits, _ = data["affected_units"].([]*CardInstance)
	if event.Spell != nil && event.Spell.Card != nil {
		event.Element = event.Spell.Card.Category
	} else if ctx.Target != nil && ctx.Target.Card != nil {
		event.Element = ctx.Target.Card.Category
	} else if skill, ok := data["skill"].(map[string]any); ok {
		event.Element, _ = skill["category"].(string)
	}
	return event
}
