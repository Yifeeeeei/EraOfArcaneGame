package game

type Card2321109MistMask struct{ AlwaysActive }

func (Card2321109MistMask) ID() string { return "2321109" }

func (Card2321109MistMask) Name() string { return "幻雾面罩" }

func (Card2321109MistMask) MatchesIncomingHit(ctx *EffectContext) bool {
	if ctx == nil || ctx.Engine == nil || ctx.Source == nil || ctx.ExtraData == nil || ctx.Source.UltimateUsed {
		return false
	}
	attacker, ok := ctx.ExtraData["attacker"].(int)
	if !ok || !ctx.Engine.isEnemy(ctx.PlayerID, attacker) {
		return false
	}
	return true
}

func (b Card2321109MistMask) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	if !b.MatchesIncomingHit(ctx) {
		return nil
	}
	candidates := ctx.Engine.friendlyHandCards(ctx.PlayerID, nil)
	if len(candidates) == 0 {
		return nil
	}
	mask := ctx.Source
	ctx.Engine.SetPendingAction(ctx.PlayerID, "mist_mask_discard_gain_shield",
		"幻雾面罩:丢弃最多2张手牌并获得等量护盾", candidates, 0, min(2, len(candidates)),
		func(selected []string) {
			if len(selected) == 0 || mask.UltimateUsed || !ctx.Engine.cardStillOnField(mask) {
				return
			}
			discarded := ctx.Engine.discardSelectedHandCardsMatching(ctx.PlayerID, selected, 2, nil)
			if len(discarded) == 0 {
				return
			}
			mask.UltimateUsed = true
			ctx.Engine.gainPlayerShield(ctx.PlayerID, len(discarded))
		})
	return nil
}
