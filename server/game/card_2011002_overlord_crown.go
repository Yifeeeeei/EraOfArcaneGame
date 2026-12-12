package game

type Card2011002OverlordCrown struct{ AlwaysActive }

func (Card2011002OverlordCrown) ID() string { return "2011002" }

func (Card2011002OverlordCrown) Name() string { return "统御者之冠" }

func (c Card2011002OverlordCrown) OnEnter(ctx *EffectContext) error {
	if !ctx.Engine.State.Players[ctx.PlayerID].hasTemporaryModifier(TempModFutureCompanionLoadZero) {
		ctx.Engine.addTemporaryModifier(ctx.PlayerID, TemporaryModifier{
			Type:             TempModFutureCompanionLoadZero,
			SourceCardNumber: c.ID(),
			SourceName:       c.Name(),
		})
	}
	return nil
}
