package game

import (
	"eraofarcane/model"
	"strings"
)

// A full duel with fixed draws. No staged units, life changes, extra elements
// or free skills. The player can plan for Sunwheel Mage from the opening hand.
func dawnLesson(l *lessonPlan) {
	l.human = &model.Deck{
		HeroID: "4511003",
		MainDeck: strings.Fields(
			"1521005 1521006 1521012 1521011 " + // opening
				"2521001 1521008 2521006 1511002 1521005 1521004 " + // rounds 1–6
				"1521006 1521012 1521011 2511001 1521003 1521003 1521007 1521007 1521010 1521010 " +
				"1521002 1521002 1521009 1521009 2521006 1521008 2521001 1521004 2521003 2521003"),
		SkillPool: strings.Fields("3511010 3521013 3521014 3521011 3021012 3521001 3521003 3521006 3521015 3021003"),
		ExtraDeck: []string{"1501001", "3501001"},
	}
	l.opponent = lessonDeck("4111003",
		strings.Fields("1121001 1121002 1121003 1121005 1121006 1121007 1121015 2121006 2121010 2121011 2121013 1021001 1021002 1021003 1021004"),
		strings.Fields("1121006 2121006 2121011 1121006 1121007 1121007 2121013 2121013 2121006"),
		strings.Fields("3121001 3121002 3121003 3121004 3121009 3121012 3121013 3121014 3021003 3021005"))
	l.Hand(0, "angel", 0)
	l.Hand(0, "flower", 1)
	l.Hand(0, "horse", 2)
	l.Hand(0, "sun", 3)
	l.Hand(0, "wand", 6)
	l.Hand(0, "sage", 7)
	l.Hand(0, "second", 8)
	l.Hand(1, "snake", 0)
	l.Hand(1, "mask", 1)
	l.Hand(1, "meteor", 2)
	l.Hand(1, "rear", 3)
	l.Skill(0, "dawn", "3511010")
	l.Skill(0, "moon", "3521013")
	l.Skill(0, "bless", "3521014")
	l.Skill(0, "shelter", "3521011")
	l.Skill(0, "temper", "3021012")
	l.Skill(1, "fireball", "3121001")
	l.Skill(1, "burn", "3121002")

	dawnOpening(l)
	dawnDefense(l)
	dawnFinish(l)
}

func lightCost(amount int) map[string]int { return map[string]int{model.ElementLight: amount} }

// The player may tap the named sources individually or use the ordinary
// client-side consume sequence. The remaining sources survive a reconnect.
func (l *lessonPlan) gatherLight(title, text string, roles ...string) {
	for _, role := range roles {
		l.Move(title, text, "一键消耗，或逐张消耗亮起的牌。", "elements", role, "consume", lessonCard(role, nil))
		l.steps[len(l.steps)-1].groupConsume = true
	}
}

func (l *lessonPlan) lightPartner(role, name string, col, row, cost int, text string) {
	l.Summon(0, role, name, col, row, lightCost(cost))
	s := &l.steps[len(l.steps)-1]
	s.text = text
	s.instruction = "把" + name + "放到亮起的空格。"
}

func (l *lessonPlan) angelPair(parent, child string, col, row, childCol, childRow int, firstText, nextText string) {
	l.lightPartner(parent, "双生天使", col, row, 2, firstText)
	// The token exists only after the real entry effect resolves.
	s := &l.steps[len(l.steps)-1]
	s.createdRole, s.createdNumber = child, "1501001"
	l.lightPartner(child, "孪生天使", childCol, childRow, 1, nextText)
}

func (l *lessonPlan) learnLight(role, name string, cost int, text string) {
	l.Learn(0, role, name, lightCost(cost))
	s := &l.steps[len(l.steps)-1]
	s.text = text
	s.instruction = "在技能池点选" + name + "，再点「学习」。"
}

func (l *lessonPlan) chooseField(title, text, instruction, role string) {
	l.Move(title, text, instruction, "pending", role, "resolve_action", func(e *Engine) map[string]any {
		return map[string]any{"selected": []string{e.tutorial.roles[role]}}
	})
}

func (l *lessonPlan) lightChant(role, name, text string) {
	l.Move("释放"+name, text, "点选"+name+"，再点「释放」。", "card", role, "cast_spell", func(e *Engine) map[string]any {
		d := lessonCard(role, lightCost(2))(e)
		d["target_type"] = "none"
		return d
	})
}

func dawnOpening(l *lessonPlan) {
	l.Chapter("起手 · 先学破晓")
	l.Open("起手可以整手重抽一次。双生天使和生命之花花费低，都能提供光，值得留下。日轮法师留到最后用，破晓在技能池里，不用抽。")
	l.Read("先铺场，再进攻", "把对方人物的 6 点生命打到 0 就赢。前几回合多召唤伙伴，每回合能用的光就越多。等破晓成型，再集中出手。", "hero", "hero")
	l.Move("先手的 2 光", "场上卡牌右上角的负载表示能提供多少元素。消耗竖置的牌就能获得元素，牌会横置、变暗。先手第一回合人物负载减半。", "消耗骑士团长蕾曦娅。", "hero", "hero", "consume", lessonCard("hero", nil))
	l.learnLight("dawn", "破晓", 2, "破晓是传奇法术，技能池只能带一张传奇。先花 2 光学会它，之后每次施放花 3 光。")
	l.Read("为什么要先学？", "「诱发」会在条件满足时触发。学会破晓后，每召唤一个负载带光的伙伴，破晓就永久加 1 威。它从 1 威起步，达到 9 威才能攻击。先召唤再学就少算一次。", "card", "dawn")
	l.End(0)
	l.explain("通常，刚学的技能和刚召唤的伙伴都横置入场。己方回合结束时重置，也就是恢复竖置。没用完的元素会清空。")
	l.Consume(1, "enemy", "梵天")
	l.Summon(1, "snake", "熔岩烽蛇", 1, 0, fireCost(3))
	l.Op("梵天装备火焰面甲", "mask", "equip", lessonCard("mask", fireCost(1)))
	l.End(1)

	l.Chapter("铺场 · 让每张伙伴都算数")
	l.Consume(0, "hero", "蕾曦娅")
	l.explain("对方也在积累负载。装备放在装备区，也能提供元素。梵天还没学攻击法术，先把这回合的 4 光都用来铺场。")
	l.angelPair("angel", "twin", 1, 0, 1, 2,
		"「入场」在牌进场时生效，双生天使会给你一张伙伴牌。让她站在最靠近对手的一排，独自守住前排，挡住普通单体法术。",
		"「衍生」是由效果产生的牌。刚到手的孪生天使只花 1 光，召唤它也会给破晓加 1 威。后排同样可以提供负载。")
	l.lightPartner("flower", "生命之花", 0, 2, 1, "还剩 1 光，正好再召唤一个伙伴。生命之花入场时，可以给另一个友方单位加 1 生命。")
	l.chooseField("让前排多扛一下", "人物和伙伴都叫单位。给前排的双生天使加 1 生命，她就能扛住一次 1 点伤害。", "在决策区选中双生天使并确认。", "angel")
	l.End(0)
	l.explain("3 次召唤让破晓从 1 威升到 4 威，下回合还能多用 3 光。手牌上限是 5 张，回合结束时才需要弃掉多出的牌。")
	l.Consume(1, "enemy", "梵天")
	l.Consume(1, "mask", "火焰面甲")
	l.Learn(1, "burn", "焚烧", fireCost(3))
	l.Learn(1, "fireball", "火球术", fireCost(2))
	l.End(1)
}

func dawnDefense(l *lessonPlan) {
	l.Chapter("防守 · 该学月之辉了")
	l.gatherLight("从 4 光到 7 光", "梵天已学会焚烧和火球术。通常等对方能威胁场面时再学防御法术，把前期的光留给伙伴。", "hero", "angel", "twin", "flower")
	l.lightPartner("horse", "独角天马", 2, 2, 3, "天马提供 2 光，放在后排。破晓每次看的是有没有光负载，所以这次仍只加 1 威。")
	l.learnLight("moon", "月之辉", 3, "法术的威力决定能否突破防御，攻击决定命中时的基础伤害。月之辉平时 4 威，用来防御时加 2 威。")
	l.learnLight("bless", "光之祝福", 1, "咒术直接结算效果，不能用来攻防。趁还剩 1 光，先学这道能增加负载的咒术。「冷却 1」表示使用后会跳过一次常规重置。")
	l.End(0)
	l.explain("回合结束后，刚学的月之辉和刚召唤的独角天马都会重置，正好能一起防御。")
	l.Consume(1, "enemy", "梵天")
	l.Consume(1, "snake", "熔岩烽蛇")
	l.Summon(1, "rear", "熔岩烽蛇", 0, 2, fireCost(3))
	l.Cast(1, "meteor", "火流星卷轴", 2, 2, fireCost(3))
	l.Read("后排也会遇袭", "普通单体法术受法力范围限制，通常只能打到最前一排。火流星卷轴有「穿透」，能越过前排。卷轴从手牌施放，用完就弃。", "incoming", "meteor")
	l.Ask("用最少的光保住天马", "卷轴有 5 威、2 攻，天马只有 2 生命。主防只能选一道法术，威力不足可用其他法术强化。防御威力追平来袭威力就能挡住。", "incoming", "moon",
		[]string{"破晓主防", "月之辉主防", "月之辉主防，破晓强化"}, 1,
		"破晓有 5 威，但要花 3 光。月之辉防御时有 4＋2＝6 威，只花 2 光就能挡住卷轴，省下 1 光给下回合。")
	l.instruct("能挡住，但还有更省光的办法。把月之辉用于防御时的额外 2 威也算进去。")
	l.Move("用天马的 2 光防御", "「透支」让竖置的牌横置，临时提供防御所需的元素，多出的部分不保留。用天马刚好付清，留住人物的 4 光。", "月之辉主防，跳过强化，透支独角天马。", "defense", "moon", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["moon"]}, "overexert_ids": []string{r["horse"]}, "payment": lightCost(2)}
	})
	l.End(1)

	l.Chapter("咒术 · 补负载，守前排")
	l.Move("先别一键消耗", "天马透支后仍然横置，这回合只有 7 光。手里没有便宜的伙伴，想花 2 光祝福、3 光装备，再用 3 光保护前排，还差 1 光。", "只消耗蕾曦娅，留下竖置的伙伴。", "hero", "hero", "consume", lessonCard("hero", nil))
	l.lightChant("bless", "光之祝福", "花 2 光让伙伴增加 1 生命和 1 光负载。先祝福一个还没消耗的伙伴，这回合就能多拿 1 光。")
	l.chooseField("把祝福留在后排", "前排的天使能保护生命之花，让它持续提供元素。增加负载不会触发破晓，只有召唤才算。", "在决策区选中生命之花并确认。", "flower")
	l.gatherLight("现在有足够的光了", "生命之花能提供 2 光，两名天使各提供 1 光。加上手里的 2 光，正好剩 6 光。", "angel", "twin", "flower")
	l.Move("装备绿玉权杖", "装备能提供负载，还能把战场的空位留给伙伴。权杖每回合多给 2 光，但它不算伙伴，破晓仍是 5 威。", "点选手牌中的绿玉权杖，再点己方装备区。", "hand", "wand", "equip", lessonCard("wand", lightCost(3)))
	l.learnLight("shelter", "光之庇护", 1, "「速攻」让技能竖置入场，学完就能用。「冷却 2」会让它用完后跳过两次常规重置。")
	l.Move("保护唯一的前排", "到下个敌方回合结束，光之庇护会防止这名伙伴受到致命伤害。只要双生天使不倒，火球术和焚烧就够不到后面的伙伴。", "释放光之庇护，选择前排双生天使。", "cast", "shelter", "cast_spell", func(e *Engine) map[string]any {
		d := lessonCard("shelter", lightCost(2))(e)
		d["target_type"], d["target_owner"], d["target_col"], d["target_row"] = "unit", 0, 1, 0
		return d
	})
	l.End(0)
	l.explain("对手的两道攻击法术都已竖置。天使有 2 生命，留意两次命中分别会发生什么。")
	l.Op("梵天发动绝技", "enemy", "use_ability", lessonAbility("enemy"))
	l.Consume(1, "enemy", "梵天")
	l.Cast(1, "fireball", "火球术", 1, 0, fireCost(1))
	l.Read("梵天也在积累负载", "「主动」由玩家选择发动时机，「绝技」每张牌每局只能用一次。梵天刚发动了绝技，本回合他的火焰法术每命中一次，人物负载永久加 1 火。", "opponent", "enemy")
	l.Pass(0)
	l.explain("火球术只有 1 攻，打不倒 2 生命的天使。庇护不挡普通伤害，这次会扣 1 生命。省下透支的光，下回合更有用。")
	l.instruct("选择「不防御」。")
	l.Cast(1, "burn", "焚烧", 1, 0, fireCost(2))
	l.Pass(0)
	l.explain("天使只剩 1 生命，焚烧有 2 攻。庇护能防止这次致命伤害，天使会活下来。但法术仍然命中，梵天依旧能加负载。")
	l.instruct("选择「不防御」。")
	l.End(1)
}

// For a quiz, show the instruction only after an unsuccessful attempt.
func (l *lessonPlan) instruct(text string) { l.steps[len(l.steps)-1].instruction = text }

func lessonAbility(role string) func(*Engine) map[string]any {
	return func(e *Engine) map[string]any {
		return map[string]any{"instance_id": e.tutorial.roles[role], "ability_type": "ultimate"}
	}
}

func (l *lessonPlan) strengthenDawn(source, reason string) {
	l.chooseField(source+" · 选法术", "永久加成在法术重置后仍然保留，能让两次破晓都受益。", "在决策区选中破晓并确认。", "dawn")
	l.Move("提高破晓的攻击", reason, "在决策区选中「+1攻」并确认。", "pending", "", "resolve_action", lessonData(map[string]any{"selected": []string{"attack"}}))
}

func dawnFinish(l *lessonPlan) {
	l.Chapter("成型 · 把威力和攻击分开算")
	l.gatherLight("前排还在，负载也在", "天使保住了 1 生命，庇护已经结束。天马也重置了。现在有 12 光，能花 10 光召唤三次，再留 2 光学心炼。", "hero", "angel", "twin", "flower", "horse", "wand")
	l.angelPair("second", "otherTwin", 0, 0, 2, 1,
		"让只提供 1 光的天使守住前排，把人物旁边的位置留给大法师。这样对方就不能直接用焚烧打掉大法师的 2 光负载。",
		"两张天使一共只花 3 光。破晓这时是 6 威，召唤这张后会升到 7 威。")
	l.lightPartner("sage", "大法师 伦德萨尔", 0, 1, 7, "大法师入场时能永久强化一道法术。「遗言」在伙伴死亡时触发，他倒下时还能再强化一次。")
	l.Ask("破晓现在 8 威，该选哪个加成？", "这回合只剩 2 光，连一次破晓都打不出。手里的日轮法师带有光负载，下回合要靠他连攻两次。", "card", "dawn",
		[]string{"永久加 1 攻", "永久加 3 威"}, 0,
		"日轮法师进场就能把破晓推到 9 威，超过对方两道法术的 7 威。加 1 攻则能让两次命中一共多打 2 点伤害。")
	l.instruct("日轮法师进场就能补上缺的 1 威。想让破晓每次命中多打 1 点伤害，应该提高哪项数值？")
	l.strengthenDawn("大法师", "破晓已有 8 威，先把 1 攻提高到 2 攻。")
	l.learnLight("temper", "心炼", 2, "灰色的奥术费用可以用任意元素支付。现在用剩下的 2 光学心炼，下回合它就能再给破晓加 1 攻。")
	l.End(0)
	l.explain("这一轮的光都用完了。对方还有两道法术，下一轮要留够元素，把蓄积的威力换成连续攻击。")
	l.Consume(1, "enemy", "梵天")
	l.Cast(1, "burn", "焚烧", 1, 0, fireCost(3), "fireball")
	l.Pass(0)
	l.explain("焚烧主攻，火球术强化，只加威力，合计 7 威、2 攻。月之辉单独挡不住。用 8 威的破晓能防住，却会让它下回合仍横置。舍掉这 1 光负载，留破晓反击。")
	l.instruct("选择「不防御」。")
	l.End(1)

	l.Chapter("决胜 · 两次破晓")
	l.gatherLight("天使离场，破晓仍有 8 威", "现在有 15 光。日轮法师花 5 光，心炼花 2 光，两次破晓再花 6 光。合计 13 光，够在这一回合取胜。", "hero", "twin", "flower", "horse", "second", "otherTwin", "sage", "wand")
	l.lightPartner("sun", "日轮法师", 1, 0, 5, "这是第八次召唤带光负载的伙伴。日轮法师让破晓达到 9 威，等第一次破晓打完，再用他的主动绝技重置它。")
	l.lightChant("temper", "心炼", "破晓已能进攻。对手还有 6 生命，若每次只打 2 点，两次也不够。用心炼补足伤害。")
	l.strengthenDawn("心炼", "选加攻，让破晓达到 3 攻、9 威。两次命中正好打掉梵天的 6 生命。")
	l.Ask("前排的烽蛇挡住了梵天，打谁？", "破晓选中敌方伙伴时，还会同时命中和它属性相同的所有敌方单位。前后两条烽蛇和梵天都属火。", "opponent", "snake",
		[]string{"直接点中排的梵天", "选前排的熔岩烽蛇"}, 1,
		"先选法力范围内的烽蛇。这一击会同时打到两条烽蛇和梵天，清掉前排还能伤到人物。")
	l.instruct("破晓没有穿透，梵天还在法力范围外。前排有没有和他同属性的伙伴？")
	l.Cast(0, "dawn", "破晓", 1, 0, lightCost(3))
	l.instruct("点选破晓，再点前排的熔岩烽蛇。")
	l.explain("梵天的两道法术就算一起防御也只有 7 威。用 9 威的破晓主攻，省下元素再打一次。")
	l.Pass(1)
	l.Move("重置破晓", "梵天还剩 3 生命。日轮法师的绝技不用消耗他，刚召唤也能发动。实战中如果没抽到日轮法师，也可以用万灵药重置技能。", "点击日轮法师的「绝技」。", "card", "sun", "use_ability", lessonAbility("sun"))
	l.chooseField("再用一次主攻法术", "日轮法师只能重置横置的光辉法术。让破晓恢复竖置，攻击和威力都会保留。", "在决策区选中破晓并确认。", "dawn")
	l.Cast(0, "dawn", "破晓", 1, 1, lightCost(3))
	l.instruct("点选破晓，再点梵天。")
	l.explain("两条烽蛇都倒下了，梵天成了新的前排，已经在法力范围内。再花 3 光就能结束这场对决。")
	l.Pass(1)
}
