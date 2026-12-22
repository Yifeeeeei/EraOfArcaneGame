package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card4511001Maris struct{ AlwaysActive }

func (Card4511001Maris) ID() string { return "4511001" }

func (Card4511001Maris) Name() string { return "圣使 玛丽斯 南森埃尔" }

const marisBlessing ModifierKind = "maris_blessing"

func (Card4511001Maris) HasActiveIncomingDamage(hero *CardInstance) bool {
	return !hero.UltimateUsed
}

func (Card4511001Maris) OnIncomingDamage(ctx *EffectContext, amount int) {
	choice := cardToInfo(ctx.Source)
	choice["name"] = "发动玛丽斯的绝技"
	choice["zone"] = "choice"
	prompt := fmt.Sprintf("敌方即将造成 %d 点伤害。是否发动玛丽斯的绝技？直到你的下个回合结束，你的单位每次受到敌方伤害，获得 2 光。", amount)
	ctx.Engine.SetPendingAction(ctx.PlayerID, "maris_gain_light",
		prompt, []map[string]any{choice}, 0, 1,
		func(selected []string) {
			if len(selected) == 0 || ctx.Source.UltimateUsed {
				return
			}
			ctx.Source.UltimateUsed = true
			until := ctx.Engine.turnOrdinal() + 1
			if ctx.Engine.isOwnTurn(ctx.PlayerID) {
				until++
			}
			ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
				Type: marisBlessing, ExpiresAtOrdinal: until, SourceCardNumber: ctx.Source.Card.Number,
				SourceName: ctx.Source.Card.Name, Element: model.ElementLight, Amount: 2,
			})
		})
}

func (Card4511001Maris) MatchesDamage(ctx *EffectContext, event DamageEvent) bool {
	return event.Target != nil && event.Target.OwnerID == ctx.PlayerID && event.IsEnemyDamage(ctx.PlayerID) &&
		ctx.Engine.State.Players[ctx.PlayerID].hasTemporaryModifier(marisBlessing)
}

func (Card4511001Maris) DamageScope() DamageScope { return DamageFriendly }

func (b Card4511001Maris) OnDamaged(ctx *EffectContext, event DamageEvent) error {
	if b.MatchesDamage(ctx, event) {
		ctx.Engine.State.Players[ctx.PlayerID].GainElements(map[string]int{model.ElementLight: 2})
		ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
			"source": cardToInfo(ctx.Source), "effect": "gain_element", "elem": model.ElementLight, "amount": 2,
		}})
	}
	return nil
}
