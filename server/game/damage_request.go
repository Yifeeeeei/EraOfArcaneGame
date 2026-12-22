package game

import "eraofarcane/model"

// DamageRequest is the only production entry for damage. Target owns the
// affected player; Source or an explicit SourceKnown attributes the cause.
// A zero request has an unknown source, never an implicit player 0 attacker.
type DamageRequest struct {
	Target               *CardInstance
	Amount               int
	Source               *CardInstance
	SourcePlayer         int
	SourceKnown          bool
	Kind                 string
	Element              string
	Status               string
	Spell                *model.Card
	BoostCount           int
	SkipPlayerShield     bool
	shieldBlockedThisHit bool
	ForcedAttack         bool
	Reason               string
	ActualDamage         map[string]int
	ActualFriendlyDamage map[string]int
}

func (r DamageRequest) triggerData() map[string]any {
	element := r.Element
	if r.Source != nil && r.Source.Card != nil && (element == "" || r.Source.Card.Category == model.ElementFire) {
		element = r.Source.Card.Category
	}
	if element == "" && r.Spell != nil {
		element = r.Spell.Category
	}
	data := map[string]any{"damage_source": r.Kind, "damage_element": element, "status_damage": r.Status}
	if r.Source != nil {
		data["source_card"] = r.Source
		data["attacker"] = r.Source.OwnerID
	} else if r.SourceKnown {
		data["attacker"] = r.SourcePlayer
	}
	if r.Spell != nil {
		data["skill"] = r.Spell.Number
		data["boost_count"] = r.BoostCount
	}
	if r.SkipPlayerShield {
		data["skip_player_shield"] = true
	}
	if r.shieldBlockedThisHit {
		data["shield_blocked_this_hit"] = true
	}
	if r.ForcedAttack {
		data["forced_attack"] = true
	}
	if r.Reason != "" {
		data["reason"] = r.Reason
	}
	if r.ActualDamage != nil {
		data["actual_damage_by_instance"] = r.ActualDamage
	}
	if r.ActualFriendlyDamage != nil {
		data["actual_friendly_damage_by_instance"] = r.ActualFriendlyDamage
	}
	return data
}

func (e *Engine) ApplyDamage(request DamageRequest) {
	if request.Target == nil {
		return
	}
	e.resolveDamage(request.Target, request.Amount, request.Target.OwnerID, request.triggerData())
}

func (e *Engine) applySpellHitDamage(targets []*CardInstance, amount int, request DamageRequest) {
	data := request.triggerData()
	e.withIncomingDamageWindow(targets, amount, data, func() {
		remaining := amount
		if len(targets) > 1 {
			for _, unit := range targets {
				if unit != nil && !e.companionSpellDamageImmune(unit) {
					remaining = e.applyPlayerShieldDamage(unit, amount, data)
					break
				}
			}
			request.SkipPlayerShield = true
			// All targets share protection active before the last shield broke.
			request.shieldBlockedThisHit = remaining < amount
			data = request.triggerData()
		}
		for _, unit := range targets {
			if unit != nil {
				e.reduceAndCommitDamage(unit, remaining, unit.OwnerID, data)
			}
		}
	})
}
