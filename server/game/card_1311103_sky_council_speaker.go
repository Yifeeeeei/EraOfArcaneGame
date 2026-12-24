package game

type Card1311103SkyCouncilSpeaker struct{ AlwaysActive }

func (Card1311103SkyCouncilSpeaker) ID() string   { return "1311103" }
func (Card1311103SkyCouncilSpeaker) Name() string { return "九霄议庭言主 麦阿提" }
func (Card1311103SkyCouncilSpeaker) EnforcesHandLimit(source *CardInstance, affected int) bool {
	return source.OwnerID != affected
}

func (Card1311103SkyCouncilSpeaker) HandLimitGrant(source *CardInstance, playerID int) HandLimitGrant {
	if source.OwnerID == playerID {
		return HandLimitGrant{}
	}
	return HandLimitGrant{Delta: -1}
}

func (Card1311103SkyCouncilSpeaker) OnCardStateChange(ctx *EffectContext, change CardStateChange) {
	if change.Status == StatusPetrify && change.Before > 0 && change.After == 0 {
		ctx.Engine.applyHandLimitAuras(ctx.PlayerID, []*CardInstance{change.Card}, nil)
	}
}
