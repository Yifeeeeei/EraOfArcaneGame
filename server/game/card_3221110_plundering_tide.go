package game

import "strings"

type Card3221110PlunderingTide struct{ AlwaysActive }

func (Card3221110PlunderingTide) ID() string { return "3221110" }

func (Card3221110PlunderingTide) Name() string { return "劫掠之潮" }

func (Card3221110PlunderingTide) OnSpellHit(ctx *EffectContext) error {
	if !isOwnSpellHit(ctx) {
		return nil
	}
	pirates := 0
	for _, unit := range ctx.Engine.getAllFieldCards(ctx.Engine.State.Players[ctx.PlayerID]) {
		if unit.Card.IsCompanion() && strings.Contains(unit.Card.Name, "掠夺者") {
			pirates++
		}
	}
	e := ctx.Engine
	hand := e.State.Players[ctx.OpponentID].Hand
	discards := min(pirates, len(hand))
	if pirates == 0 {
		return nil
	}
	selected := make([]string, 0, discards)
	if discards > 0 {
		shuffled := append([]*CardInstance(nil), hand...)
		e.shuffleCards(shuffled)
		for _, card := range shuffled[:discards] {
			selected = append(selected, card.InstanceID)
		}
	}
	e.runResolution("plundering tide", func() {
		e.discardSelectedHandCards(ctx.OpponentID, selected, discards)
	}, func() {
		if shortage := pirates - discards; shortage > 0 {
			targets, _ := ctx.ExtraData["affected_units"].([]*CardInstance)
			for _, unit := range e.unitsStillOnField(targets) {
				ctx.DealDamage(unit, shortage)
			}
		}
	})
	return nil
}
