package game

type Card1011103SeveredFinger struct{ AlwaysActive }

func (Card1011103SeveredFinger) ID() string   { return "1011103" }
func (Card1011103SeveredFinger) Name() string { return "\"断指\"" }

func (c Card1011103SeveredFinger) OnEnter(ctx *EffectContext) error {
	for _, modifier := range ctx.Engine.State.Players[ctx.PlayerID].TempModifiers {
		if modifier.Type == TempModCannotDefendWithSpells {
			return nil
		}
	}
	ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
		Type: TempModCannotDefendWithSpells, SourceCardNumber: c.ID(), SourceName: c.Name(),
	})
	return nil
}

func (Card1011103SeveredFinger) ModifySpellStats(_ *EffectContext, stats *SpellStats) {
	stats.PowerBonus++
	stats.DamageBonus++
}
