package game

import (
	"fmt"
)

type Card3211102DragonSnowfield struct{ AlwaysActive }

func (Card3211102DragonSnowfield) ID() string { return "3211102" }

func (Card3211102DragonSnowfield) Name() string { return "龙吟雪域" }

// Casting the sorcery activates its aura. Its hit handler only observes
// subsequent combat spells, never the activation itself.
func (Card3211102DragonSnowfield) ResolvesSorceryHit(*CardInstance) bool { return false }

func (Card3211102DragonSnowfield) MatchesSpellHit(ctx *EffectContext) bool {
	return ctx != nil && len(ctx.Engine.dragonSnowfieldFreezeCandidates(ctx.SpellEvent())) > 0
}

func (Card3211102DragonSnowfield) OnSpellHit(ctx *EffectContext) error {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil {
		return nil
	}
	event := ctx.SpellEvent()
	candidates := ctx.Engine.dragonSnowfieldFreezeCandidates(event)
	if len(candidates) == 0 {
		return nil
	}
	casterID := event.Caster
	sourceID := ctx.Source.InstanceID
	ownerID := ctx.PlayerID
	ctx.Engine.SetPendingActionWithError(casterID, "dragon_snowfield_freeze",
		"龙吟雪域:选择法力范围内1个单位冻结1", candidates, 1, 1, nil, false,
		func(selected []string, _ map[string]any) error {
			target := ctx.Engine.findUnitByInstanceID(firstSelected(selected))
			if target == nil || target.Position == nil || (target.OwnerID != casterID && !ctx.Engine.isInSpellRangeOn(casterID, target.OwnerID, target.Position.Col, target.Position.Row, false)) {
				return fmt.Errorf("invalid dragon snowfield freeze target")
			}
			if ctx.Engine.addStatus(target, StatusFreeze, 1) {
				ctx.Engine.emitLegendaryVFX("snowfield_freeze", map[string]any{"target_id": target.InstanceID})
			}
			source := ctx.Engine.findSkill(ctx.Engine.State.Players[ownerID], sourceID)
			if source == nil {
				return nil
			}
			source.Statuses[dragonSnowfieldTriggerStatus]++
			ctx.Engine.promptDragonSnowfieldSummon(ownerID, source)
			return nil
		})
	return nil
}

const dragonSnowfieldTriggerStatus = "dragon_snowfield_trigger_count"

func (e *Engine) dragonSnowfieldFreezeCandidates(event SpellEvent) []map[string]any {
	if e == nil || !event.CasterKnown || !e.validSeat(event.Caster) || event.Spell == nil || !isCombatSpellCard(event.Spell.Card) {
		return nil
	}
	casterID := event.Caster
	var candidates []map[string]any
	for _, unit := range e.enemyUnitsInSpellRange(casterID) {
		if unit.CurrentLife > 0 {
			candidates = append(candidates, candidateInfo(unit, "unit", "enemy"))
		}
	}
	return append(candidates, e.alliedUnits(casterID, true, func(unit *CardInstance) bool {
		return unit.CurrentLife > 0
	})...)
}

func (e *Engine) promptDragonSnowfieldSummon(ownerID int, source *CardInstance) {
	if e == nil || source == nil || source.Statuses[dragonSnowfieldTriggerStatus] != 5 || ownerID < 0 || ownerID >= len(e.State.Players) {
		return
	}
	positions := e.friendlyEmptyUnitPositions(ownerID)
	if len(positions) == 0 {
		return
	}
	sourceID := source.InstanceID
	e.SetPendingActionWithError(ownerID, "dragon_snowfield_summon_frost_dragon",
		"龙吟雪域:是否召唤凛冰之龙", positions, 0, 1, nil, false,
		func(selected []string, _ map[string]any) error {
			if len(selected) == 0 {
				return nil
			}
			pos, ok := positionFromSelectionID(firstSelected(selected))
			if !ok || !pos.Valid() || e.State.Players[ownerID].Units[pos.Col][pos.Row] != nil {
				return fmt.Errorf("invalid dragon snowfield summon position")
			}
			source := e.findSkill(e.State.Players[ownerID], sourceID)
			if source == nil || source.Statuses[dragonSnowfieldTriggerStatus] != 5 {
				return nil
			}
			if e.summonFreshCardAtPosition(ownerID, "1201101", pos, true) == nil {
				return fmt.Errorf("failed to summon frost dragon")
			}
			e.emitLegendaryVFX("snowfield_dragon", map[string]any{"player": ownerID, "position": pos})
			return nil
		})
}

func (Card3211102DragonSnowfield) HasActiveSpellHit(card *CardInstance) bool {
	return abilityDurationActive(card)
}
