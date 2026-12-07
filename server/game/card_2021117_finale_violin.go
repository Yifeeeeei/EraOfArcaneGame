package game

import "strings"

type Card2021117FinaleViolin struct{ AlwaysActive }

func (Card2021117FinaleViolin) ID() string   { return "2021117" }
func (Card2021117FinaleViolin) Name() string { return "落幕提琴" }

var skillFamilies = []string{"创造", "驱动", "幻变", "聚能", "灵媒", "神秘"}

func skillFamily(skill *CardInstance) string {
	for _, family := range skillFamilies {
		if skill != nil && hasCardTag(skill.Card, family) {
			return family
		}
	}
	return ""
}

func (Card2021117FinaleViolin) OnPerTurn(ctx *EffectContext) error {
	e := ctx.Engine
	ps := e.State.Players[ctx.PlayerID]
	candidates := e.friendlySkillsIncludingBound(ctx.PlayerID, func(skill *CardInstance) bool {
		return skillFamily(skill) != ""
	})
	if len(candidates) == 0 {
		return nil
	}
	e.SetPendingAction(ctx.PlayerID, "finale_violin_skill", "落幕提琴:选择自己场上1个技能", candidates, 1, 1, func(selected []string) {
		skill := e.findSkill(ps, firstSelected(selected))
		if skillFamily(skill) == "" {
			return
		}
		options := elementChoiceCandidates(ctx.Source.Card.Number, skillFamilies...)
		for _, option := range options {
			option["type"] = "技能类型"
			delete(option, "number")
		}
		e.SetPendingAction(ctx.PlayerID, "finale_violin_family", "落幕提琴:选择该技能的新类型", options, 1, 1, func(selected []string) {
			if e.isBattlefieldInstance(skill) {
				changeSkillFamily(skill, firstSelected(selected))
			}
		})
	})
	return nil
}

func changeSkillFamily(skill *CardInstance, family string) {
	if skill.printedCard == nil {
		skill.printedCard = skill.Card
	}
	changed := *skill.Card
	changed.Tag = strings.Replace(changed.Tag, skillFamily(skill), family, 1)
	skill.Card = &changed
}
