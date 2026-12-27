package game

// Every lesson uses normal legal actions. The introductory duel spreads its
// explanations over the turns in which the learner actually needs each rule.
func firstLesson(l *lessonPlan) {
	l.Hand(0, "apprentice", 0)
	l.Hand(0, "mask", 1)
	l.Hand(0, "spare_mask", 3)
	l.Skill(0, "blast", "3121009")
	l.Skill(0, "shield", "3121012")
	l.Skill(0, "fireball", "3121001")
	l.Skill(1, "ice", "3221002")
	fire := func(n int) map[string]int { return map[string]int{"火": n} }
	water := func(n int) map[string]int { return map[string]int{"水": n} }
	ice := func() { l.Consume(1, "enemy", "巴特尔"); l.Cast(1, "ice", "冰锥术", 1, 1, water(1)) }
	enemyEnd := func(discard string) { l.End(1); l.Discard(1, discard) }
	for i, r := range []string{"discard1", "discard2", "discard3"} {
		l.Hand(1, r, i)
	}
	guard := func() {
		l.Move("按三个步骤完成防御", "烈焰护体和来袭的冰锥术都是 3 威。平手就能挡住这一击。", "选择烈焰护体，跳过强化，透支面甲，支付 1 火。", "defense", "shield", "defend", func(e *Engine) map[string]any {
			return map[string]any{"skill_ids": []string{e.tutorial.roles["shield"]}, "overexert_ids": []string{e.tutorial.roles["mask"]}, "payment": fire(1)}
		})
	}

	l.Chapter("认识战场")
	l.Read("让敌方人物生命归零", "你操纵下方的梵天，与巴特尔各有 6 生命。双方各有九个格子，人物从中央出发。你可以召唤伙伴，与人物并肩作战。", "board", "")
	l.Read("你的起手牌", "一套牌有 1 个人物、30 张主卡和 10 张技能。伙伴与道具来自主卡组，技能放在技能池。先看看手里的 4 张牌。", "hand", "apprentice")
	l.Open("开局可以保留手牌或整手重抽一次。学徒和面甲正好能用上，留下它们。先手也会抽 1 张牌。")
	l.Chapter("建立场面")
	l.Move("消耗梵天，取得 2 火", "消耗会将竖置牌转为横置，并把负载加入元素池。梵天负载 4 火，先手第一个回合的人物负载折半。", "点击己方人物，选择「消耗」。", "hero", "hero", "consume", lessonCard("hero", nil))
	l.Read("读懂一张伙伴牌", "巫师的学徒是奥术属性的巫师伙伴，生命 1。费用 1 奥术是召唤时的花费，负载 1 奥术是以后消耗它的收获。右键卡牌可以查看原卡。", "hand", "apprentice")
	l.Read("用火支付奥术费用", "元素池里有火焰、水纹、大气、地脉、光辉、暗影和奥术。普通元素各有用途。奥术费用可以用任意元素支付，奥术也能补足普通元素费用。", "elements", "")
	l.Summon(0, "apprentice", "巫师的学徒", 0, 2, fire(1))
	l.Move("装备火焰面甲", "伙伴通常横置入场，刚召唤的学徒还不能消耗。把最后 1 火花在面甲上，装备也会横置进入装备区。", "点击手里的火焰面甲，选择「使用 / 装备」。", "equip", "mask", "equip", lessonCard("mask", fire(1)))
	l.Move("结束自己的回合", "自己的回合结束时，先处理弃牌，再重置自己的卡牌、结算状态和回合末效果，最后清空元素。留意学徒和面甲的方向。", "点击「结束回合」。", "end_turn", "", "end_turn", lessonData(nil))
	l.Consume(1, "enemy", "巴特尔")
	l.Learn(1, "ice", "冰锥术", water(2))
	l.End(1)

	l.Chapter("学习法术")
	l.Read("从场上取得元素", "巴特尔已经学会冰锥术。我们用梵天、面甲与学徒备战。它们分别提供 4 火、1 火和 1 奥术。", "elements", "")
	l.Consume(0, "hero", "梵天")
	l.Consume(0, "mask", "火焰面甲")
	l.Consume(0, "apprentice", "巫师的学徒")
	l.Move("学习爆焰一击", "从技能池学习法术，放进五个技能位中的一个。学习花 5 火，今后每次施放只花 3 火。", "点选爆焰一击，牌上出现「学习」后再点一次。支付 5 火，留下 1 奥术。", "skills", "blast", "learn_skill", lessonCard("blast", fire(5)))
	l.Move("用奥术学习防御法术", "烈焰护体的「防御」表示只能用于主防或强化防御。和爆焰一击一样，它会横置入场，等回合结束重置。", "学习烈焰护体，用 1 奥术支付 1 火。", "skills", "shield", "learn_skill", lessonCard("shield", map[string]int{"无": 1}))
	l.End(0)
	ice()
	l.Chapter("拦下冰锥术")
	l.Read("先看威，再看攻", "冰锥术有 3 威、1 攻。威力决定能否突破防御，攻击决定命中的基础伤害。现在需要至少 3 威才能挡住它。", "incoming", "ice")
	guard()
	l.Read("防御成功", "梵天仍有 6 生命。透支只为这次防御提供元素，面甲会横置。透支不会触发普通消耗效果。", "card", "mask")
	enemyEnd("discard1")

	l.Chapter("主动进攻")
	l.Read("透支的卡还没有重置", "面甲在对手回合被透支，要等自己的回合结束才重置。这一轮用人物与学徒取得 4 火、1 奥术。", "card", "mask")
	l.Consume(0, "hero", "梵天")
	l.Consume(0, "apprentice", "巫师的学徒")
	l.Ask("爆焰一击能打掉多少生命？", "巴特尔站在最前面，可以直接选作目标。爆焰一击有 7 威、2 攻，若他不防御，会受到多少伤害？", "card", "blast",
		[]string{"2 点", "3 点", "7 点"}, 0, "命中后看攻击，所以造成 2 点伤害。3 是施放费用，7 是用来对抗防御的威力。")
	l.Cast(0, "blast", "爆焰一击", 1, 1, fire(3))
	l.Pass(1)
	l.Move("趁机学会火球术", "巴特尔还剩 4 生命。爆焰一击使用后横置，仍留在场上。再学一道只需 1 火就能施放的法术。", "学习火球术，用剩下的 1 火和 1 奥术支付 2 火。", "skills", "fireball", "learn_skill", lessonCard("fireball", map[string]int{"火": 1, "无": 1}))
	l.End(0)
	ice()
	l.Move("这次放过冰锥术", "冰锥术只有 1 攻。承受这次伤害，面甲就能保持竖置，下一回合可以继续提供负载。", "点击「不防御」。", "no_defend", "", "no_defend", lessonData(nil))
	enemyEnd("discard2")

	l.Chapter("连续施法")
	l.Read("先行动，回合末再弃牌", "梵天还剩 5 生命。你现在有 6 张手牌，回合结束时才检查 5 张的手牌上限。先用两道法术反击。", "hand", "")
	l.Consume(0, "hero", "梵天")
	l.Consume(0, "mask", "火焰面甲")
	l.Consume(0, "apprentice", "巫师的学徒")
	l.Cast(0, "fireball", "火球术", 1, 1, fire(1))
	l.Pass(1)
	l.Read("还能再施放一次", "火球术打掉了 1 生命。只要还有足够的元素和能使用的法术，同一回合就能继续发动攻击。", "card", "blast")
	l.Cast(0, "blast", "爆焰一击", 1, 1, fire(3))
	l.Pass(1)
	l.Move("整理手牌", "巴特尔只剩 1 生命。结束回合后，先弃掉手里多余的面甲，再重置卡牌，清空剩余的 1 火和 1 奥术。", "点击「结束回合」。", "end_turn", "", "end_turn", lessonData(nil))
	l.Discard(0, "spare_mask")
	ice()
	guard()
	enemyEnd("discard3")

	l.Chapter("最后一击")
	l.Read("最后 1 点生命", "火球术已经重置。花 1 火就能结束战斗，人物生命归零时立刻判定胜负。", "hero", "enemy")
	l.Consume(0, "hero", "梵天")
	l.Cast(0, "fireball", "火球术", 1, 1, fire(1))
	l.Pass(1)
}
