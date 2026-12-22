package game

type Card3021009Sleep struct{ AlwaysActive }

func (Card3021009Sleep) ID() string   { return "3021009" }
func (Card3021009Sleep) Name() string { return "昏睡" }

func (Card3021009Sleep) SpellHitStatuses(ctx *EffectContext) map[string]int {
	if ctx == nil || ctx.Target == nil || ctx.Target.Card == nil || !ctx.Target.Card.IsCompanion() {
		return nil
	}
	return map[string]int{StatusStun: 1}
}
