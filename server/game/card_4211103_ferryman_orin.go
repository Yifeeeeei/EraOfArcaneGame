package game

import "strings"

type Card4211103FerrymanOrin struct{ AlwaysActive }

func (Card4211103FerrymanOrin) ID() string   { return "4211103" }
func (Card4211103FerrymanOrin) Name() string { return "引渡者 奥林" }

func (Card4211103FerrymanOrin) OnOwnSkillUseFinished(ctx *EffectContext, skill *CardInstance) {
	tag := skill.Card.Tag
	separator := strings.LastIndexByte(tag, '-')
	if separator < 0 || separator+1 == len(tag) {
		return
	}
	kind := tag[separator+1:]
	if kind != "创造" && kind != "幻变" && kind != "灵媒" {
		return
	}
	key := "orin_seen_skill_kind:" + kind
	if ctx.Source.Statuses[key] > 0 {
		return
	}
	// First use is spent even when another kind already triggered this turn.
	ctx.Source.Statuses[key] = 1
	if ctx.Engine.hasEffectiveStatus(ctx.Source, StatusPetrify) || !useTriggeredTurn(ctx.Source) {
		return
	}
	ctx.Engine.drawCardsThen(ctx.PlayerID, 1, func(drawn []*CardInstance) {
		if len(drawn) > 0 {
			drawn[0].Statuses["入场费用水-1"]++
		}
	})
}
