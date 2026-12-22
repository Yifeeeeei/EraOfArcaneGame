package game

import "slices"

type Card3521111JiuxiaoEdict struct{ AlwaysActive }

func (Card3521111JiuxiaoEdict) ID() string    { return "3521111" }
func (Card3521111JiuxiaoEdict) Name() string  { return "九霄敕令" }
func (Card3521111JiuxiaoEdict) Cooldown() int { return 1 }
func (Card3521111JiuxiaoEdict) HasRush() bool { return true }

func (b Card3521111JiuxiaoEdict) OnSorceryResolved(ctx *EffectContext) {
	e := ctx.Engine
	enemies := e.enemySeats(ctx.PlayerID)
	if len(enemies) == 0 {
		return
	}
	if len(enemies) == 1 {
		b.revealDeck(ctx, enemies[0])
		return
	}
	candidates := e.seatCandidates(ctx.PlayerID, enemies)
	e.SetPendingAction(ctx.PlayerID, "jiuxiao_edict_enemy", "九霄敕令:选择要翻开卡组的敌方玩家", candidates, 1, 1,
		func(selected []string) {
			if target := selectedSeat(candidates, firstSelected(selected)); target >= 0 {
				b.revealDeck(ctx, target)
			}
		})
}

func (Card3521111JiuxiaoEdict) revealDeck(ctx *EffectContext, target int) {
	e := ctx.Engine
	opponent := e.State.Players[target]
	top := opponent.Deck[:min(5, len(opponent.Deck))]
	if len(top) == 0 {
		return
	}
	candidates := make([]map[string]any, 0, len(top))
	var marks []*CardInstance
	for _, card := range top {
		info := candidateInfo(card, "deck", "enemy")
		info["can_select"] = false
		candidates = append(candidates, info)
		if card.Card.Number == jiuxiaoMarkNumber {
			marks = append(marks, card)
		}
	}
	e.emit(GameEvent{Type: "deck_reveal", Player: -1, Data: map[string]any{
		"player": target, "source": cardToInfo(ctx.Source), "cards": cardsToInfo(top),
	}})
	e.SetPendingAction(ctx.PlayerID, "jiuxiao_edict_reveal", "九霄敕令:翻开对方卡组顶牌",
		candidates, 0, 0, func(_ []string) {
			e.runResolution("jiuxiao edict draws",
				func() {
					opponent.Deck = slices.DeleteFunc(opponent.Deck, func(card *CardInstance) bool {
						return slices.Contains(marks, card)
					})
					e.appendCardsToHand(target, marks)
					for _, mark := range marks {
						e.notifyCardDrawn(target, mark)
					}
					if len(marks) > 0 {
						e.enforceImmediateHandLimitAfterHandGain(target)
					}
				},
				func() { e.drawCards(ctx.PlayerID, len(marks)) },
				func() { e.shuffleDeck(target) },
			)
		})
}
