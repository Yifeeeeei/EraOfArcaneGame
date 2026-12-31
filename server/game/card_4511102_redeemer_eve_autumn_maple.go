package game

type Card4511102RedeemerEveAutumnMaple struct{ AlwaysActive }

func (Card4511102RedeemerEveAutumnMaple) ID() string { return "4511102" }

func (Card4511102RedeemerEveAutumnMaple) Name() string { return "救赎者 伊芙 秋枫" }

func (Card4511102RedeemerEveAutumnMaple) OnEnter(ctx *EffectContext) error {
	if grace := replaceSkillInPool(ctx, "3521108", "3501102"); grace != nil {
		ps := ctx.Engine.State.Players[ctx.PlayerID]
		ps.Exile = append(ps.Exile, grace)
		ctx.Engine.emit(GameEvent{Type: "card_exiled", Player: ctx.PlayerID, Data: map[string]any{"card": cardToInfo(grace)}})
	}
	return nil
}
