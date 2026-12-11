package game

import "eraofarcane/model"

type Card3521111JiuxiaoEdict struct{ AlwaysActive }

func (Card3521111JiuxiaoEdict) ID() string    { return "3521111" }
func (Card3521111JiuxiaoEdict) Name() string  { return "九霄敕令" }
func (Card3521111JiuxiaoEdict) Cooldown() int { return 1 }

func (Card3521111JiuxiaoEdict) CanReactToSpell(ctx *EffectContext, spell *SpellCast) bool {
	return spell != nil && spell.Skill != nil && ctx.Engine.isEnemy(ctx.PlayerID, spell.AttackerID) && isCombatSpellCard(spell.Skill.Card)
}

func (Card3521111JiuxiaoEdict) OnSpellReaction(ctx *EffectContext, spell *SpellCast) error {
	e := ctx.Engine
	opponent := e.State.Players[spell.AttackerID]
	top := opponent.Deck[:min(5, len(opponent.Deck))]
	if len(top) == 0 {
		return nil
	}
	candidates := make([]map[string]any, 0, len(top))
	marks := 0
	for _, card := range top {
		info := candidateInfo(card, "deck", "enemy")
		info["can_select"] = false
		candidates = append(candidates, info)
		if card.Card.Number == jiuxiaoMarkNumber {
			marks++
		}
	}
	e.emit(GameEvent{Type: "deck_reveal", Player: -1, Data: map[string]any{
		"player": spell.AttackerID, "source": cardToInfo(ctx.Source), "cards": cardsToInfo(top),
	}})
	e.SetPendingAction(ctx.PlayerID, "jiuxiao_edict_reveal", "九霄敕令:翻开对方卡组顶牌",
		candidates, 0, 0, func(_ []string) {
			e.State.Players[ctx.PlayerID].GainElements(map[string]int{model.ElementArcane: marks})
			e.gainPlayerShield(ctx.PlayerID, marks)
			e.shuffleDeck(spell.AttackerID)
		})
	return nil
}
