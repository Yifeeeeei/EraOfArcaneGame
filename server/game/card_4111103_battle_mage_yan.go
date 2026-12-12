package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card4111103BattleMageYan struct{ AlwaysActive }

func (Card4111103BattleMageYan) ID() string   { return "4111103" }
func (Card4111103BattleMageYan) Name() string { return "战狂 炎者" }

const battleMageYanCounter = "战狂 炎者标记物"

func (Card4111103BattleMageYan) OnEnter(ctx *EffectContext) error {
	ctx.Source.Statuses[battleMageYanCounter] = 3
	return nil
}

func (Card4111103BattleMageYan) MatchesSpellHit(ctx *EffectContext) bool {
	event := ctx.SpellEvent()
	return event.CasterKnown && event.Caster == ctx.PlayerID && event.Element == model.ElementFire &&
		event.Spell != nil && isCombatSpellCard(event.Spell.Card) &&
		ctx.Source.Statuses[battleMageYanCounter] != 0 && triggeredTurnAvailable(ctx.Source)
}

func (b Card4111103BattleMageYan) OnSpellHit(ctx *EffectContext) error {
	if !b.MatchesSpellHit(ctx) {
		return nil
	}
	e, source := ctx.Engine, ctx.Source
	event := ctx.SpellEvent()
	cost := map[string]int{model.ElementFire: 1}
	player := e.State.Players[ctx.PlayerID]
	if !e.canPayCost(player, cost) {
		return nil
	}
	targets := spellInstancesFromData(ctx.ExtraData, "affected_units")
	if target, ok := ctx.ExtraData["target"].(SpellTarget); ok && target.Type == "hero" && len(targets) == 0 {
		targets = []*CardInstance{e.playerHeroCard(e.spellDefenderID(ctx.PlayerID, event.Spell, target))}
	}
	var candidates []map[string]any
	for _, unit := range targets {
		if unit != nil && e.unitStillOnField(unit) && e.acceptsCardEffect(source, unit) {
			side := "enemy"
			if e.sameTeam(ctx.PlayerID, unit.OwnerID) {
				side = "ally"
				if unit.OwnerID == ctx.PlayerID {
					side = "own"
				}
			}
			candidates = append(candidates, candidateInfo(unit, "unit", side))
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingActionWithError(ctx.PlayerID, "battle_mage_yan_damage", "战狂 炎者:支付1火并移除1个标记物，对一个命中目标造成1点伤害",
		candidates, 0, 1, cost, false, func(selected []string, data map[string]any) error {
			if len(selected) == 0 {
				return nil
			}
			unit := selectedUnitFromCandidates(e, selected, candidates)
			if unit == nil || !e.unitStillOnField(unit) || !e.cardStillOnField(source) ||
				!triggeredTurnAvailable(source) || source.Statuses[battleMageYanCounter] == 0 {
				return fmt.Errorf("战狂 炎者的目标或发动条件已经失效")
			}
			if !e.payCostForAction(player, cost, ActionMessage{Data: data}) {
				return fmt.Errorf("战狂 炎者需要支付1火")
			}
			source.Statuses[battleMageYanCounter]--
			useTriggeredTurn(source)
			ctx.DealDamage(unit, 1)
			return nil
		})
	return nil
}
