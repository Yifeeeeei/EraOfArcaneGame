package game

// powerLesson contrasts two uses of the same pair of spells. The attack
// pierces a real ward, the counterattack ties a boosted defense, then the
// player needs both spells as independent attacks to finish the duel.
func powerLesson(l *lessonPlan) {
	l.human = lessonDeck("4111003", []string{
		"1021001", "1021002", "1021003", "1021004", "1021005", "1021013", "1121001", "1121005", "1121006", "1121007", "1121015", "2021001", "2021008", "2121006", "2121103",
	}, []string{"1121001", "1121001", "2121006"}, []string{
		"3121013", "3121002", "3121001", "3121012", "3121003", "3121004", "3121006", "3121009", "3121015", "3121101",
	})
	l.opponent = lessonDeck("4211001", []string{
		"1021001", "1021002", "1021003", "1021004", "1021005", "1021013", "1221002", "1221003", "1221007", "1221009", "1221104", "1221113", "2021001", "2021008", "2221007",
	}, []string{"2221007", "1021001"}, []string{
		"3221106", "3221004", "3221002", "3221001", "3221003", "3221005", "3221006", "3221009", "3221012", "3221014",
	})
	l.Hand(0, "left", 0)
	l.Hand(0, "right", 1)
	l.Hand(0, "mask", 2)
	l.Hand(1, "bracelet", 0)
	l.Hand(1, "apprentice", 1)
	l.Skill(0, "backlash", "3121013")
	l.Skill(0, "scorch", "3121002")
	l.Skill(0, "fireball", "3121001")
	l.Skill(0, "guard", "3121012")
	l.Skill(1, "undertow", "3221106")
	l.Skill(1, "barrier", "3221004")
	l.Skill(1, "ice", "3221002")
	fire := func(n int) map[string]int { return map[string]int{"火": n} }
	water := func(n int) map[string]int { return map[string]int{"水": n} }

	l.Chapter("备战")
	l.Open("「两道火焰，一起打还是分开打？」巴特尔举起手镯。这一战，你要用同一对法术给他两个答案。")
	l.Summon(0, "left", "火焰精灵", 0, 2, nil)
	l.Summon(0, "right", "火焰精灵", 2, 2, nil)
	l.Consume(0, "hero", "梵天")
	l.Learn(0, "backlash", "烈焰反噬", fire(2))
	l.End(0)
	l.Consume(1, "enemy", "巴特尔")
	l.Op("巴特尔装备凝霜手镯", "bracelet", "equip", lessonCard("bracelet", water(1)))
	l.Learn(1, "undertow", "暗流涌动", water(3))
	l.End(1)

	l.Chapter("为攻防蓄力")
	l.Read("让精灵各出一份力", "梵天提供 4 火，两只火焰精灵各提供 1 火。消耗精灵会点燃它们，回合末各受到 1 点伤害。", "card", "left")
	l.Consume(0, "hero", "梵天")
	l.Consume(0, "left", "左侧火焰精灵")
	l.Consume(0, "right", "右侧火焰精灵")
	l.Learn(0, "scorch", "焚烧", fire(3))
	l.Learn(0, "fireball", "火球术", fire(2))
	l.Learn(0, "guard", "烈焰护体", fire(1))
	l.End(0)
	l.Consume(1, "enemy", "巴特尔")
	l.Learn(1, "barrier", "寒冰屏障", water(2))
	l.Learn(1, "ice", "冰锥术", water(2))
	l.End(1)

	l.Chapter("强化主攻")
	l.Read("一张主攻，可用多张强化", "寒冰屏障有 4 威，正好能挡住焚烧。选焚烧主攻，再用火球术强化，两张牌各付使用费，合计 3 火、7 威。", "opponent", "barrier")
	l.Consume(0, "hero", "梵天")
	l.Cast(0, "scorch", "焚烧", 1, 1, fire(3), "fireball")
	l.Op("巴特尔用寒冰屏障迎击", "barrier", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["barrier"]}, "overexert_ids": []string{r["bracelet"]}, "payment": water(1)}
	})
	l.Move("7 威破阵，2 攻伤敌", "巴特尔还剩 4 生命。强化通常只加威，伤害看主攻焚烧的 2 攻。把余下的 1 火换成面甲，留给下一次防御。", "选择火焰面甲，点击「装备」。", "equip", "mask", "equip", lessonCard("mask", fire(1)))
	l.End(0)

	l.Chapter("强化主防")
	l.Consume(1, "enemy", "巴特尔")
	l.Summon(1, "apprentice", "巫师的学徒", 0, 2, water(1))
	l.Cast(1, "undertow", "暗流涌动", 1, 1, water(3), "ice")
	l.Move("用平手换一次反击", "暗流涌动加冰锥术，来袭共 7 威。用烈焰反噬主防，烈焰护体强化，正好 4＋3 威。反噬主防成功还能点燃巴特尔。", "选烈焰反噬主防，烈焰护体强化。透支两只精灵和面甲，支付 3 火。", "defense", "backlash", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["backlash"]}, "boost_ids": []string{r["guard"]},
			"overexert_ids": []string{r["left"], r["right"], r["mask"]}, "payment": fire(3)}
	})
	l.Read("这回点燃的是巴特尔", "烈焰反噬主防成功，巴特尔会在回合末受到 1 点伤害。透支不会触发消耗效果，两只精灵都安然无恙。", "hero", "enemy")
	l.End(1)

	l.Chapter("最后一击")
	l.Ask("这次还要强化吗？", "「这回我收起屏障。」巴特尔只剩 3 生命。你能取得 4 火，怎样在这一回合取胜？", "hero", "enemy",
		[]string{"焚烧主攻，火球术强化", "焚烧与火球术分两次主攻", "火球术主攻，焚烧强化"}, 1,
		"两道法术都能命中时，分开施放可打出 2＋1 点伤害。合在一起有 7 威，但只结算主攻的伤害。")
	l.Consume(0, "hero", "梵天")
	l.Cast(0, "scorch", "焚烧", 1, 1, fire(2))
	l.Pass(1)
	l.Cast(0, "fireball", "火球术", 1, 1, fire(1))
	l.Pass(1)
}
