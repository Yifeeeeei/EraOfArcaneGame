package game

import "fmt"

type Card2211001MermaidTear struct{ AlwaysActive }

func (Card2211001MermaidTear) ID() string { return "2211001" }

func (Card2211001MermaidTear) Name() string { return "人鱼之泪" }

func (Card2211001MermaidTear) ValidateAbility(ctx *EffectContext, _ EffectTrigger) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	for _, card := range ps.Graveyard {
		if revivableCompanion(card) && ctx.Engine.canEffectEntry(ctx.PlayerID, card, ctx.Source, nil) {
			return nil
		}
	}
	return fmt.Errorf("人鱼之泪需要能满足入场条件的弃牌堆伙伴")
}

func (Card2211001MermaidTear) OnUltimate(ctx *EffectContext) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	candidates := make([]map[string]any, 0)
	for _, card := range ps.Graveyard {
		if revivableCompanion(card) && ctx.Engine.canEffectEntry(ctx.PlayerID, card, ctx.Source, nil) {
			candidates = append(candidates, candidateInfo(card, "graveyard", "own"))
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "mermaid_tear_revive",
		"选择1个死亡伙伴复活并令其只有1血", candidates, 1, 1,
		func(selected []string) {
			card := ps.graveyardCard(firstSelected(selected))
			if !revivableCompanion(card) {
				return
			}
			revive := revival{card: card, life: 1, exileEquipment: ctx.Source}
			ctx.Engine.chooseEffectEntry(ctx.PlayerID, card, ctx.Source, nil, "mermaid_tear_position",
				"选择复活位置", func(pos Position, materials []*CardInstance) error {
					return ctx.Engine.commitRevival(ctx.PlayerID, revive, pos, materials, nil)
				})
		})
	return nil
}
