package game

import "fmt"

type Card4611001Alice struct{ AlwaysActive }

func (Card4611001Alice) ID() string { return "4611001" }

func (Card4611001Alice) Name() string { return "暗影学者 爱莉斯" }

func (Card4611001Alice) canTarget(skill *CardInstance) bool {
	return skill != nil && isCombatSpellCard(skill.Card) && !cardImmuneToOtherEffects(skill)
}

func (b Card4611001Alice) targets(ctx *EffectContext) []map[string]any {
	if ctx == nil || ctx.Engine == nil || !triggeredTurnAvailable(ctx.Source) ||
		ctx.Target == nil || ctx.Target.Card == nil || !ctx.Target.Card.IsCompanion() || ctx.Target.Card.IsHero() {
		return nil
	}
	return ctx.Engine.friendlySkillsIncludingBound(ctx.PlayerID, b.canTarget)
}

func (b Card4611001Alice) MatchesFriendlyDeath(ctx *EffectContext) bool {
	return len(b.targets(ctx)) > 0
}

func (b Card4611001Alice) OnFriendlyDeath(ctx *EffectContext) error {
	candidates := b.targets(ctx)
	if len(candidates) == 0 || !useTriggeredTurn(ctx.Source) {
		return nil
	}
	sourceID := ctx.Source.InstanceID
	ctx.Engine.SetPendingAction(ctx.PlayerID, "alice_boost_spell",
		fmt.Sprintf("%s: 选择1个你的法术+1威", ctx.Source.Card.Name), candidates, 1, 1,
		func(selected []string) {
			if len(selected) == 0 {
				return
			}
			source := ctx.Engine.findCardOnField(ctx.Engine.State.Players[ctx.PlayerID], sourceID)
			if source == nil {
				return
			}
			skill := ctx.Engine.findSkill(ctx.Engine.State.Players[ctx.PlayerID], selected[0])
			if !b.canTarget(skill) {
				return
			}
			skill.PowerBonus++
			ctx.Engine.refreshPendingSpellPowerForModifiedSkill(ctx.PlayerID, skill)
			ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
				"source": cardToInfo(source),
				"target": cardToInfo(skill),
				"effect": "modify_spell_power",
				"amount": 1,
			}})
		})
	return nil
}
