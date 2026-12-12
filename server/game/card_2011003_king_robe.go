package game

type Card2011003KingRobe struct{ AlwaysActive }

func (Card2011003KingRobe) ID() string { return "2011003" }

func (Card2011003KingRobe) Name() string { return "君王法袍 至贤" }

func (Card2011003KingRobe) MatchesIncomingHit(ctx *EffectContext) bool {
	hit := ctx.SpellEvent()
	damage, _ := ctx.ExtraData["damage_ptr"].(*int)
	return isEnemySpellCast(ctx) && hit.Spell != nil && damage != nil && !cardImmuneToOtherEffects(hit.Spell)
}

func (Card2011003KingRobe) OnSpellHitBeforeDamage(ctx *EffectContext) error {
	e := ctx.Engine
	hit := ctx.SpellEvent()
	damage, _ := ctx.ExtraData["damage_ptr"].(*int)
	if hit.Spell == nil || !hit.CasterKnown || !e.isEnemy(ctx.PlayerID, hit.Caster) ||
		damage == nil || cardImmuneToOtherEffects(hit.Spell) {
		return nil
	}
	ps := e.State.Players[ctx.PlayerID]
	candidates := make([]map[string]any, 0, len(ps.SkillPool))
	for _, skill := range ps.SkillPool {
		if skill != nil {
			candidates = append(candidates, candidateInfo(skill, "skill_pool", "own"))
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingAction(ctx.PlayerID, "king_robe_remove_skill",
		"君王法袍 至贤:可以移出技能池1张技能，使该法术本回合-2攻", candidates, 0, 1,
		func(selected []string) {
			id := firstSelected(selected)
			for _, skill := range ps.SkillPool {
				if skill == nil || skill.InstanceID != id || !e.exileCard(ctx.PlayerID, skill) {
					continue
				}
				*damage = max(*damage-2, 0)
				ctx.ExtraData["damage"] = *damage
				e.addTemporaryModifier(hit.Caster, TemporaryModifier{
					Type:             TempModSkillAttackBonus,
					SourceCardNumber: ctx.Source.Card.Number,
					SourceName:       ctx.Source.Card.Name,
					TargetInstanceID: hit.Spell.InstanceID,
					Amount:           -2,
					RemainingUses:    -1,
					ExpiresAtOrdinal: e.turnOrdinal(),
				})
				return
			}
		})
	return nil
}
