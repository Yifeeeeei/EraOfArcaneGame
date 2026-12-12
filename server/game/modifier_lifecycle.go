package game

// A skill keeps its instance ID even when replaced and learned again. Ordinary
// targeted modifiers belong to just one field visit. They follow control
// transfers, while game-long rewards are already queried across all players.
func (e *Engine) detachSkillModifiers(skill *CardInstance, next *PlayerState) {
	if skill == nil || skill.Card == nil || !skill.Card.IsSkill() || skill.InstanceID == "" {
		return
	}
	owner := e.State.Players[skill.OwnerID]
	kept := owner.TempModifiers[:0]
	for _, m := range owner.TempModifiers {
		if m.TargetInstanceID != skill.InstanceID || m.Type == TempModGameSkillPowerBonus || m.Type == TempModGameSkillAttackBonus {
			kept = append(kept, m)
		} else if next != nil {
			next.TempModifiers = append(next.TempModifiers, m)
		}
	}
	clear(owner.TempModifiers[len(kept):])
	owner.TempModifiers = kept
}

// Lifetime boundaries are evaluated by turn cleanup, not by UI/stat queries.
// ExpiresTurn is inclusive: the modifier participates in that turn's effects,
// then leaves during cleanup. Player-specific expiry is a separate boundary.
func (m TemporaryModifier) expiresAfterTurn(turn int) bool {
	return m.ExpiresTurn > 0 && m.ExpiresTurn <= turn
}

func (m TemporaryModifier) expiresAfterPlayerTurn(playerID int) bool {
	return m.ExpiresAtTurnEnd && m.ExpiresOnPlayerID == playerID
}

// spendUse only runs when an operation commits. Zero means no uses remain;
// unlimited duration is expressed by a continuous modifier kind, never by
// decrementing a counter below zero. Queries must not call this method.
func (m *TemporaryModifier) spendUse() bool {
	if m == nil || m.RemainingUses <= 0 {
		return false
	}
	m.RemainingUses--
	return true
}
