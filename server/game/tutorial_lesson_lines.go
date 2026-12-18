package game

// Two puppets flank the empty splash center. A fourth unit on the diagonal
// survives both casts, so the last attack depends on the new front row.
func linesLesson(l *lessonPlan) {
	l.human = lessonDeck("4211101", []string{
		"1221014", "2221007", "1221002", "1221003", "1221004", "1221006", "1221007", "1221011",
		"1221103", "1221109", "1221113", "2221002", "2221005", "2221101", "2221102",
	}, []string{"1221014", "2221007"}, []string{
		"3221005", "3221106", "3221002", "3221003", "3221004", "3221008", "3221009", "3221012", "3221014", "3221111",
	})
	l.opponent = lessonDeck("4611002", []string{
		"1621103", "1621007", "1021001", "1621001", "1621002", "1621005", "1621008", "1621011",
		"1621014", "1621015", "1621101", "1621112", "1621113", "2621006", "2621007",
	}, []string{"1621103", "1621007", "1021001"}, []string{
		"3621004", "3621001", "3621003", "3621005", "3621007", "3621008", "3621013", "3621014", "3621105", "3621109",
	})
	l.Hand(0, "fish", 0)
	l.Hand(0, "bracelet", 1)
	l.Hand(1, "puppet", 0)
	l.Hand(1, "doll", 1)
	l.Hand(1, "apprentice", 2)
	l.Skill(0, "cross", "3221005")
	l.Skill(0, "current", "3221106")
	l.Skill(1, "arrow", "3621004")

	l.Open("芙雅夫人会把两名守卫放在最前排。找到一个落点，让玄冰阵同时击中守卫和她。")
	l.Consume(0, "hero", "人物")
	l.Summon(0, "fish", "北海飞鱼", 0, 0, map[string]int{"水": 1})
	l.Move("装备凝霜手镯", "从前往后找，第一个非隐蔽单位所在的整排就是前排。飞鱼守在侧翼，也能护住中间的贝莉。", "选择凝霜手镯，点击「装备」。", "equip", "bracelet", "equip", lessonCard("bracelet", map[string]int{"水": 1}))
	l.End(0)
	l.Consume(1, "enemy", "人物")
	l.Summon(1, "puppet", "鲜血傀儡", 0, 0, map[string]int{"暗": 2})
	l.Summon(1, "doll", "巫师的人偶", 2, 0, map[string]int{"暗": 2})
	l.End(1)

	l.Chapter("法力范围")
	l.Read("中间有空位，人物仍在防线后", "你的法力范围包括己方全场、敌方前排和更靠前的格子。鲜血傀儡入场后，芙雅夫人还剩 4 生命。她在守卫身后，普通单体法术现在只能打到两名守卫。", "opponent", "")
	l.Consume(0, "hero", "人物")
	l.Consume(0, "bracelet", "凝霜手镯")
	l.Learn(0, "cross", "玄冰阵", map[string]int{"水": 5})
	l.End(0)
	l.Consume(1, "enemy", "人物")
	l.Learn(1, "arrow", "暗影箭", map[string]int{"暗": 2})
	l.Summon(1, "apprentice", "巫师的学徒", 0, 1, map[string]int{"暗": 1})
	l.End(1)

	l.Chapter("十字溅射")
	l.Consume(0, "hero", "人物")
	l.Consume(0, "fish", "北海飞鱼")
	l.Consume(0, "bracelet", "凝霜手镯")
	l.Ask("玄冰阵该落在哪一格？", "溅射波及中心和上下左右，中心可以是空格。选哪里能同时击中两名守卫和芙雅夫人？", "opponent", "",
		[]string{"鲜血傀儡所在格", "两名守卫之间的空格", "芙雅夫人所在格"}, 1,
		"前排中央空格在法力范围内。左右是两名守卫，正后方是芙雅夫人。斜角的学徒在十字之外。")
	l.Cast(0, "cross", "玄冰阵", 1, 0, map[string]int{"水": 3})
	l.Pass(1)
	l.Read("三人受击，学徒安然无恙", "贝莉让玄冰阵永久增加 3 威，攻击仍为 1。鲜血傀儡阵亡，巫师的人偶和芙雅夫人各受 1 点伤害并冻结。斜角的学徒毫发无伤。", "opponent", "")
	l.Learn(0, "current", "暗流涌动", map[string]int{"水": 3})
	l.End(0)
	l.Consume(1, "enemy", "人物")
	l.Cast(1, "arrow", "暗影箭", 1, 1, map[string]int{"暗": 2})
	l.Move("暗影箭越过飞鱼", "穿透能无视法力范围，直接指定飞鱼身后的贝莉。即使有穿透，也不能单独指定隐蔽单位。", "在右侧选择「不防御」，承受 1 点伤害。", "no_defend", "", "no_defend", lessonData(map[string]any{}))
	l.End(1)

	l.Chapter("打开缺口")
	l.Read("最后一名守卫", "只剩一名人偶，仍能守住整排。再向同一个空格施放玄冰阵，就能清空前排，并把芙雅夫人的生命压到 2。", "opponent", "")
	l.Consume(0, "hero", "人物")
	l.Consume(0, "bracelet", "凝霜手镯")
	l.Cast(0, "cross", "玄冰阵", 1, 0, map[string]int{"水": 3})
	l.Pass(1)
	l.Read("前排已经改变", "最前一排空了，学徒与芙雅夫人所在的这一排成为新前排。暗流涌动现在能直接指定芙雅夫人，2 攻正好取胜。", "card", "enemy")
	l.Cast(0, "current", "暗流涌动", 1, 1, map[string]int{"水": 2})
	l.Pass(1)
}
