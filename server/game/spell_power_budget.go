package game

// Spell power bonuses are assigned in declaration order. One charge pays for
// one qualifying source, even if the declaration contains several spells.
type spellPowerBonuses map[string]int

func (e *Engine) consumeNextSpellPowerBonuses(ps *PlayerState, skill *CardInstance) {
	e.allocateSpellPowerBonuses(ps.PlayerID, []*CardInstance{skill}, nil, skillPurposeAttack, skillPurposeAttackBoost, true)
}

func (e *Engine) allocateSpellPowerBonuses(playerID int, mains, boosts []*CardInstance, mainPurpose, boostPurpose skillPurpose, commit bool) spellPowerBonuses {
	ps := e.State.Players[playerID]
	uses := make([]int, len(ps.TempModifiers))
	allocated := make(spellPowerBonuses)
	assign := func(cards []*CardInstance, purpose skillPurpose) {
		for _, card := range cards {
			if !canReceiveSpellModifier(card) {
				continue
			}
			for i, modifier := range ps.TempModifiers {
				if modifier.RemainingUses <= uses[i] {
					continue
				}
				switch {
				case nextPowerBonusApplies(modifier, card, purpose):
					allocated[card.InstanceID] += modifier.Amount
				case modifier.Type == TempModNextSpellExtraTarget && modifier.spendOnSpellUse && modifier.matchesSpellInstance(card):
					// The optional target expires with this spell's power bonus,
					// even when a defense or boost has no target of its own.
				case modifier.Type == TempModNextSkillUseAttackBonus && purpose == skillPurposeAttack:
					// Reserve a shared attack bonus for the main spell until hit
					// or miss. A boost (even one added later) must not spend it.
					if commit && modifier.RemainingUses == 1 && modifier.TargetInstanceID == "" {
						ps.TempModifiers[i].TargetInstanceID = card.InstanceID
					}
					continue
				case modifier.Type == TempModNextSkillUseAttackBonus && !modifier.mainAttackOnly &&
					modifier.matchesSpellInstance(card):
					// Only a main attack carries its attack bonus to damage
					// resolution. A boost or defense still consumes this use.
				default:
					continue
				}
				uses[i]++
			}
		}
	}
	assign(mains, mainPurpose)
	assign(boosts, boostPurpose)
	if playerID == 0 && mainPurpose == skillPurposeAttack && len(mains) == 1 && len(boosts) == 0 &&
		e.relicAvailable("scabbard") && mains[0] != nil && isCombatSpellCard(mains[0].Card) {
		allocated[mains[0].InstanceID] += 2
		if commit {
			e.useRelic("scabbard", "单张主攻法术增加 2 威")
		}
	}
	if commit {
		kept := ps.TempModifiers[:0]
		for i, modifier := range ps.TempModifiers {
			modifier.RemainingUses -= uses[i]
			if uses[i] == 0 || modifier.RemainingUses > 0 {
				kept = append(kept, modifier)
			}
		}
		ps.TempModifiers = kept
	}
	return allocated
}

func nextPowerBonusApplies(modifier TemporaryModifier, skill *CardInstance, purpose skillPurpose) bool {
	switch modifier.Type {
	case TempModSkillPowerBonus:
		return (modifier.Element == "" || modifier.Element == skill.Card.Category) && modifier.matchesSpellInstance(skill)
	case TempModNextAttackSpellPowerBonus:
		return purpose == skillPurposeAttack && modifier.matchesSpellInstance(skill)
	case TempModNextElementSpellPowerBonus:
		return modifier.Status == skill.Card.Category
	case TempModNextTaggedSpellPowerBonus:
		return hasCardTag(skill.Card, modifier.Status)
	}
	return false
}

// Only show charges reserved for this instance on an idle card. Shared
// charges are allocated in declaration order once the player picks a spell.
func scopedNextPower(ps *PlayerState, skill *CardInstance) (attackOnly bool, useBonus int) {
	if !canReceiveSpellModifier(skill) {
		return false, 0
	}
	for _, modifier := range ps.TempModifiers {
		if modifier.TargetInstanceID == "" || modifier.RemainingUses <= 0 ||
			!nextPowerBonusApplies(modifier, skill, skillPurposeAttack) {
			continue
		}
		switch modifier.Type {
		case TempModNextAttackSpellPowerBonus:
			attackOnly = true
		case TempModSkillPowerBonus:
			useBonus += modifier.Amount
		}
	}
	return attackOnly, useBonus
}

func (e *Engine) commitAttackSpellPower(playerID int, skill *CardInstance, boosts []*CardInstance, targets ...SpellTarget) (int, []SpellPowerSource, spellPowerBonuses) {
	bonuses := e.allocateSpellPowerBonuses(playerID, []*CardInstance{skill}, boosts, skillPurposeAttack, skillPurposeAttackBoost, true)
	power, sources := e.attackSpellPower(playerID, skill, boosts, bonuses, targets...)
	return power, sources, bonuses
}
