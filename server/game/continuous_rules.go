package game

// Continuous grants are pure queries. Nonempty groups explicitly prevent
// stacking copies of the same rule; different groups compose in field order.
type HandLimitGrant struct {
	Group string
	Delta int
}
type HandLimitBehavior interface {
	HasActiveHandLimit(*CardInstance) bool
	HandLimitGrant(*CardInstance, int) HandLimitGrant
}
type SpellPowerScale struct {
	Group                  string
	Numerator, Denominator int
}
type SpellPowerScaleBehavior interface {
	HasActiveSpellPowerScale(*CardInstance) bool
	SpellPowerScale(*CardInstance, *CardInstance) SpellPowerScale
}

func (AlwaysActive) HasActiveHandLimit(*CardInstance) bool       { return true }
func (AlwaysActive) HasActiveSpellPowerScale(*CardInstance) bool { return true }

func (e *Engine) handLimitForPlayer(ps *PlayerState) int {
	limit := e.State.HandLimit
	if ps == nil {
		return limit
	}
	seen := map[string]bool{}
	for _, owner := range e.State.Players {
		if owner == nil {
			continue
		}
		for _, source := range e.getAllFieldCards(owner) {
			if source == nil || e.hasEffectiveStatus(source, StatusPetrify) {
				continue
			}
			b, ok := cardBehavior(source).(HandLimitBehavior)
			if !ok || !b.HasActiveHandLimit(source) {
				continue
			}
			grant := b.HandLimitGrant(source, ps.PlayerID)
			if grant.Group != "" {
				if seen[grant.Group] {
					continue
				}
				seen[grant.Group] = true
			}
			limit += grant.Delta
		}
	}
	return max(0, limit)
}

// An aura can start affecting an existing hand without a draw or an entry
// trigger. Check each opponent against the live board after prior choices.
func (e *Engine) applyHandLimitAuras(playerID int, sources []*CardInstance, after func()) {
	for _, source := range sources {
		if !e.hasEffectiveStatus(source, StatusPetrify) {
			var steps []func()
			for _, seat := range e.enemySeats(playerID) {
				steps = append(steps, func() {
					if e.liveSeat(seat) {
						e.enforceImmediateHandLimitAfterHandGain(seat)
					}
				})
			}
			e.runResolution("hand limit aura", append(steps, after)...)
			return // A single check includes all simultaneously active auras.
		}
	}
	if after != nil {
		after()
	}
}

// Snapshot only inactive auras before movement or protection. If a card
// already ignored petrification, an unrelated move must not interrupt a draw.
func (e *Engine) suspendedHandLimitAuras(playerID int) []*CardInstance {
	return e.petrifiedHandLimitAuras(playerID, true)
}

func (e *Engine) petrifiedHandLimitAuras(playerID int, activePetrifyOnly bool) []*CardInstance {
	var sources []*CardInstance
	for _, column := range e.State.Players[playerID].Units {
		for _, card := range column {
			if card == nil || card.Statuses[StatusPetrify] == 0 {
				continue
			}
			if _, ok := cardBehavior(card).(HandLimitEnforcementBehavior); ok && (!activePetrifyOnly || e.hasEffectiveStatus(card, StatusPetrify)) {
				sources = append(sources, card)
			}
		}
	}
	return sources
}

func (e *Engine) arrivingHandLimitAuras(playerID int, card *CardInstance) []*CardInstance {
	switch cardBehavior(card).(type) {
	case HandLimitEnforcementBehavior:
		return []*CardInstance{card}
	case AdjacentNegativeStatusProtectionBehavior:
		return e.suspendedHandLimitAuras(playerID)
	}
	return nil
}

func (e *Engine) spellPowerScales(playerID int, skill *CardInstance) []SpellPowerScale {
	if cardImmuneToOtherEffects(skill) {
		return nil
	}
	var scales []SpellPowerScale
	seen := map[string]bool{}
	for _, source := range e.getAllFieldCards(e.State.Players[playerID]) {
		if source == nil || e.hasEffectiveStatus(source, StatusPetrify) {
			continue
		}
		b, ok := cardBehavior(source).(SpellPowerScaleBehavior)
		if !ok || !b.HasActiveSpellPowerScale(source) {
			continue
		}
		scale := b.SpellPowerScale(source, skill)
		if scale.Denominator <= 0 {
			continue
		}
		if scale.Group != "" {
			if seen[scale.Group] {
				continue
			}
			seen[scale.Group] = true
		}
		scales = append(scales, scale)
	}
	return scales
}
