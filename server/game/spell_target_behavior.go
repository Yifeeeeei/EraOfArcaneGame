package game

// SpellAffectedUnitsBehavior overrides geometry when a spell selects units by
// a rule such as matching the primary target's element. Both resolution and
// the public affected-position projection use this same query.
type SpellAffectedUnitsBehavior interface {
	HasActiveAffectedSpellUnits(*CardInstance) bool
	AffectedSpellUnits(*EffectContext, int, SpellTarget) ([]*CardInstance, bool)
}

// OptionalExtraTargetBehavior describes a spell's own second selection.
// The client, decision previews and cast validation all use this pure query.
type OptionalExtraTargetBehavior interface {
	HasActiveExtraTarget(*CardInstance) bool
}

func spellOffersExtraTarget(skill *CardInstance) bool {
	b, ok := cardBehavior(skill).(OptionalExtraTargetBehavior)
	return ok && b.HasActiveExtraTarget(skill)
}

type SpellTargetExpansionBehavior interface {
	HasActiveSpellTargetExpansion(*CardInstance) bool
	ExpandSpellTargets(*EffectContext, SpellTarget, []SpellTarget, []*CardInstance) []SpellTarget
}

type DefenseSpellCancellationBehavior interface {
	CanCancelDefenseSpell(*CardInstance) bool
}

func (AlwaysActive) HasActiveAffectedSpellUnits(*CardInstance) bool   { return true }
func (AlwaysActive) HasActiveSpellTargetExpansion(*CardInstance) bool { return true }

func (e *Engine) customSpellAffectedUnits(defenderID int, skill *CardInstance, target SpellTarget) ([]*CardInstance, bool) {
	if b, ok := cardBehavior(skill).(SpellAffectedUnitsBehavior); ok && b.HasActiveAffectedSpellUnits(skill) {
		return b.AffectedSpellUnits(e.skillContext(skill.OwnerID, skill), defenderID, target)
	}
	return nil, false
}

func (e *Engine) expandSpellTargets(playerID int, skill *CardInstance, target SpellTarget, extra []SpellTarget, boosts []*CardInstance) []SpellTarget {
	if cardImmuneToOtherEffects(skill) {
		return e.spellTargetsOnBoard(playerID, target, extra)
	}
	for _, source := range e.getAllFieldCards(e.State.Players[playerID]) {
		if source == nil || e.hasEffectiveStatus(source, StatusPetrify) {
			continue
		}
		if b, ok := cardBehavior(source).(SpellTargetExpansionBehavior); ok && b.HasActiveSpellTargetExpansion(source) {
			ctx := e.skillContext(playerID, source)
			ctx.Target = skill
			extra = b.ExpandSpellTargets(ctx, target, extra, boosts)
		}
	}
	return e.spellTargetsOnBoard(playerID, target, extra)
}

// Target grants combine monotonically. Card code determines whether its own
// or another friendly spell receives the grant; the engine combines grants.
type SpellTargetGrant struct{ Pierce, IgnoreRange, AllowSameExtraTarget, ExtraTargetIgnoreRange bool }
type SpellTargetGrantBehavior interface {
	HasActiveSpellTargetGrant(*CardInstance) bool
	SpellTargetGrant(*EffectContext, *CardInstance, SpellTarget) SpellTargetGrant
}

func (AlwaysActive) HasActiveSpellTargetGrant(*CardInstance) bool { return true }
func (e *Engine) spellTargetGrants(playerID int, skill *CardInstance, target SpellTarget) SpellTargetGrant {
	var result SpellTargetGrant
	if skill == nil || skill.Card == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return result
	}
	sources := append([]*CardInstance{skill}, e.getAllFieldCards(e.State.Players[playerID])...)
	seen := map[*CardInstance]bool{}
	for _, source := range sources {
		if source == nil || seen[source] || e.hasEffectiveStatus(source, StatusPetrify) {
			continue
		}
		if !e.acceptsCardEffect(source, skill) {
			continue
		}
		seen[source] = true
		b, ok := cardBehavior(source).(SpellTargetGrantBehavior)
		if !ok || !b.HasActiveSpellTargetGrant(source) {
			continue
		}
		grant := b.SpellTargetGrant(e.skillContext(playerID, source), skill, target)
		result.Pierce = result.Pierce || grant.Pierce
		result.IgnoreRange = result.IgnoreRange || grant.IgnoreRange
		result.ExtraTargetIgnoreRange = result.ExtraTargetIgnoreRange || grant.ExtraTargetIgnoreRange
		result.AllowSameExtraTarget = result.AllowSameExtraTarget || grant.AllowSameExtraTarget
	}
	return result
}

func (e *Engine) extraTargetIgnoresRange(playerID int, skill *CardInstance) bool {
	if e.spellTargetGrants(playerID, skill, SpellTarget{}).ExtraTargetIgnoreRange {
		return true
	}
	for _, m := range e.State.Players[playerID].TempModifiers {
		if !m.ExtraTargetIgnoreRange || m.RemainingUses == 0 || (m.TargetInstanceID != "" && m.TargetInstanceID != skill.InstanceID) {
			continue
		}
		if m.Type == TempModNextSpellExtraTarget || (m.Type == TempModNextDriveSpellExtraTarget && hasCardTag(skill.Card, "驱动")) {
			return true
		}
	}
	return false
}
