package game

// Both players use the same spell. Sophia's immunity, the end-of-turn
// reset and the choice to spend the second freeze all use real card effects.
func timingLesson(l *lessonPlan) {
	l.human = lessonDeck("4211102", []string{
		"1021001", "1021002", "1021003", "1021004", "1021005", "1021013", "1221002", "1221003", "1221007", "1221009", "1221104", "1221106", "2021001", "2021008", "2221007",
	}, []string{"1221106", "1221009"}, []string{
		"3221111", "3221109", "3221001", "3221002", "3221003", "3221004", "3221005", "3221009", "3221012", "3221106",
	})
	l.opponent.SkillPool[0] = "3221111"
	l.Hand(0, "lotus", 0)
	l.Hand(0, "spare", 1)
	l.Hand(1, "firstDiscard", 0)
	l.Hand(1, "secondDiscard", 1)
	l.Skill(0, "breath", "3221111")
	l.Skill(0, "slash", "3221109")
	l.Skill(1, "enemyBreath", "3221111")
	water := func(n int) map[string]int { return map[string]int{"水": n} }

	l.Chapter("同一阵寒气")
	l.Open("双方都将学会寒冰之息。第一次冻结用来拖住对手，第二次留给索菲娅的绝技。")
	l.Consume(0, "hero", "索菲娅")
	l.Learn(0, "breath", "寒冰之息", water(2))
	l.End(0)
	l.Consume(1, "enemy", "巴特尔")
	l.Learn(1, "enemyBreath", "寒冰之息", water(2))
	l.End(1)

	l.Consume(0, "hero", "索菲娅")
	l.Read("把这回合的水留给莲花", "镜花海之莲入场时只有 1 水负载。等它经历一次祈咒，下一回合就能同时学习波纹斩、施放寒冰之息。", "hand", "lotus")
	l.Summon(0, "lotus", "镜花海之莲", 0, 2, water(3))
	l.End(0)
	l.Consume(1, "enemy", "巴特尔")
	l.Cast(1, "enemyBreath", "寒冰之息", 1, 1, water(2))
	l.Move("留住寒冰之息", "索菲娅的光环让她免疫冻结。这次承受 1 点伤害，保留竖置的法术，下一回合就能反击。", "在右侧选择「不防御」。", "no_defend", "", "no_defend", lessonData(nil))
	l.End(1)
	l.Discard(1, "firstDiscard")

	l.Chapter("祈咒与重置")
	l.Move("莲花的负载长到了 2 水", "祈咒在己方抽牌阶段结束、出牌前结算。跳过抽牌也会触发，额外抽牌不会让它再长一次。", "消耗镜花海之莲，取得 2 水。", "card", "lotus", "consume", lessonCard("lotus", nil))
	l.Consume(0, "hero", "索菲娅")
	l.Learn(0, "slash", "波纹斩", water(4))
	l.Cast(0, "breath", "寒冰之息", 1, 1, water(2))
	l.Pass(1)
	l.Ask("下一回合，巴特尔是什么状态？", "巴特尔带着冻结 1，仍能消耗自己。冻结会阻止重置。回合结束时先尝试重置，再减少冻结。轮到你时会看到什么？", "opponent", "enemy",
		[]string{"恢复竖置，冻结消失", "保持横置，冻结消失", "保持横置，仍有冻结 1"}, 1,
		"重置时冻结还在。等到标记消失，本回合的重置时机已经过去了。")
	l.End(0)
	l.Discard(0, "spare")
	l.Consume(1, "enemy", "巴特尔")
	l.Cast(1, "enemyBreath", "寒冰之息", 1, 1, water(2))
	l.Pass(0)
	l.End(1)
	l.Discard(1, "secondDiscard")

	l.Chapter("碎冰一击")
	l.Read("冰已融化，人物仍然横置", "巴特尔现在无法透支人物来防御。趁这个空当，先用波纹斩削去 2 生命，再用寒冰之息留下新的冻结。", "opponent", "enemy")
	l.Consume(0, "hero", "索菲娅")
	l.Cast(0, "slash", "波纹斩", 1, 1, water(2))
	l.Pass(1)
	l.Cast(0, "breath", "寒冰之息", 1, 1, water(2))
	l.Pass(1)
	l.Move("发动索菲娅的绝技", "巴特尔还剩 2 生命，身上又有了冻结。索菲娅的绝技每局可用一次，即使她已经横置也能发动。", "点击索菲娅，选择「绝技」并确认。", "hero", "hero", "use_ability", func(e *Engine) map[string]any {
		return map[string]any{"instance_id": e.tutorial.roles["hero"], "ability_type": "ultimate"}
	})
	l.Move("让最后一层冰碎裂", "移除目标的 1 层冻结，对其造成 2 点伤害。", "选择巴特尔，确认目标。", "pending", "enemy", "resolve_action", func(e *Engine) map[string]any {
		return map[string]any{"selected": []string{e.tutorial.roles["enemy"]}}
	})
}
