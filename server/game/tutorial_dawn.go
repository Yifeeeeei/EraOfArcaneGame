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
	l.Chapter("起手")
	l.openWithTitle("起手换牌", "游戏开始时你会抽4张牌，可以全部洗回卡组重抽一次。破晓卡组前期需要低费的伙伴来铺场，而双生天使和生命之花都是不错的选择，值得留下。日轮法师可以重置破晓，也可以留下等到后期使用。")
	l.Read("先铺场，再进攻", "这个游戏的发育并不线性，前几回合多提高场上的负载，这样后续才有足够的费用支付你的法术。等到发育成型再集中法术进攻。", "hero", "hero")
	l.Move("负载和消耗", "场上卡牌右上角的负载表示能提供多少元素，消耗后卡牌就会横置变暗。为了平衡先后手，先手第一回合的人物负载会减半。", "消耗骑士团长蕾曦娅。", "hero", "hero", "consume", lessonCard("hero", nil))
	l.learnLight("dawn", "破晓", 2, "与其他卡组不同，破晓最好在第一回合学习，这样可以吃到后续召唤伙伴的威力加成。破晓在达到9威力时才能用来进攻。")
	l.Read("为什么要先学？", "「诱发」的意思是会在条件满足时触发。学会破晓后，每召唤一个负载带光的伙伴，破晓就永久加 1 威。", "card", "dawn")
	l.End(0)
	l.explain("通常，刚学的技能和刚召唤的伙伴都会横置入场。己方回合结束时会重置所有卡牌，没用完的元素也会清空。")
	l.Consume(1, "enemy", "梵天")
	l.Summon(1, "snake", "熔岩烽蛇", 1, 0, fireCost(3))
	l.Op("梵天装备火焰面甲", "mask", "equip", lessonCard("mask", fireCost(1)))
	l.End(1)

	l.Chapter("铺场")
	l.Consume(0, "hero", "蕾曦娅")
	l.explain("对方也在积累负载。梵天还没学攻击法术，先把这回合的 4 光都用来铺场。")
	l.angelPair("angel", "twin", 1, 0, 1, 2,
		"「入场」效果在牌进场时就会生效，双生天使会给你一张伙伴牌，因此是一张优质的铺场牌。让她站在最前排，这样可以挡住普通的单体法术。",
		"「衍生」卡牌是由效果产生的牌，一开始不会在你的卡组出现。")
	l.lightPartner("flower", "生命之花", 0, 2, 1, "还剩 1 光，正好再召唤一个伙伴。生命之花入场时，可以给另一个友方单位加 1 生命，单位是人物牌和伙伴牌的统称。")
	l.chooseField("选择目标", "给前排的双生天使加 1 生命，她就能多扛住 1 点伤害。", "在决策区选中双生天使并确认。", "angel")
	l.End(0)
	l.explain("3 次召唤让破晓从 1 威升到了 4 威，下回合还能多用 3 光。手牌上限是 5 张，回合结束时才需要弃掉多出的牌。")
	l.Consume(1, "enemy", "梵天")
	l.Consume(1, "mask", "火焰面甲")
	l.Learn(1, "burn", "焚烧", fireCost(3))
	l.Learn(1, "fireball", "火球术", fireCost(2))
	l.End(1)
}

func dawnDefense(l *lessonPlan) {
	l.Chapter("防守")
	l.gatherLight("观察敌方动向", "梵天已学会焚烧和火球术，可能会进攻。通常我们的防御法术可以等到对方能威胁场面时再学，这样前期有更多资源能用来铺场。", "hero", "angel", "twin", "flower")
	l.lightPartner("horse", "独角天马", 2, 2, 3, "天马是高质量费用来源，放在后排。")
	l.learnLight("moon", "月之辉", 3, "法术的威力值决定能否突破防御，攻击值决定命中时造成的伤害。月之辉平时 4 威，用来防御时加 2 威，是一个优质的防御法术。")
	l.learnLight("bless", "光之祝福", 1, "咒术与法术不同，不能用来战斗，而是直接结算效果来给你提供收益。现在还剩 1 光，正好学习光之祝福来进一步增加负载。「冷却 1」表示这张牌使用后会跳过一次重置。")
	l.End(0)
	l.explain("回合结束后，刚学的月之辉和刚召唤的独角天马都会重置，正好能一起防御。")
	l.Consume(1, "enemy", "梵天")
	l.Consume(1, "snake", "熔岩烽蛇")
	l.Summon(1, "rear", "熔岩烽蛇", 0, 2, fireCost(3))
	l.Cast(1, "meteor", "火流星卷轴", 2, 2, fireCost(3))
	l.Read("穿透攻击", "普通单体法术受法力范围限制，只能打到最前一排。但是火流星卷轴有「穿透」效果，能越过前排。", "incoming", "meteor")
	l.Ask("保住天马", "敌方卷轴有 5 威、2 攻，天马只有 2 生命。防御时威力不足可用其他法术强化，想省下更多费用，你该如何选择？", "incoming", "moon",
		[]string{"破晓主防", "月之辉主防", "月之辉主防，破晓强化"}, 1,
		"破晓有 5 威，但要花 3 光。月之辉防御时有 4＋2＝6 威，只花 2 光就能挡住卷轴，省下 1 光给下回合。")
	l.instruct("能挡住，但还有更省费用的办法。把月之辉用于防御时的额外 2 威也算进去。")
	l.Move("法术防御", "「透支」与消耗类似，会临时提供防御所需的元素，但多出的部分不保留。", "月之辉主防，跳过强化，透支独角天马。", "defense", "moon", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["moon"]}, "overexert_ids": []string{r["horse"]}, "payment": lightCost(2)}
	})
	l.End(1)

	l.Chapter("使用咒术")
	l.Move("先别一键消耗", "天马透支后仍然横置，这回合只有 7 光。如果要使用光之祝福就先别着急消耗伙伴。", "只消耗蕾曦娅，留下竖置的伙伴。", "hero", "hero", "consume", lessonCard("hero", nil))
	l.lightChant("bless", "光之祝福", "花 2 光让伙伴增加 1 生命和 1 光负载。先祝福一个还没消耗的伙伴，这样这回合就能多拿 1 光。")
	l.chooseField("祝福后排", "在增加负载时，选择后排单位更加安全", "在决策区选中生命之花并确认。", "flower")
	l.gatherLight("继续行动", "现在场上的负载不会再变化了，可以一键消耗。", "angel", "twin", "flower")
	l.Move("装备绿玉权杖", "装备能提供负载，且通常不会被对方消灭。权杖每回合能提供 2 光，但是不能提高破晓的威力。", "点选手牌中的绿玉权杖，再点己方装备区。", "hand", "wand", "equip", lessonCard("wand", lightCost(3)))
	l.learnLight("shelter", "光之庇护", 1, "光之庇护是一个强力的防御型咒术。「速攻」让技能竖置入场，学完就能用。")
	l.Move("保护前排", "到下个敌方回合结束，光之庇护会防止这名伙伴受到致命伤害。只要双生天使不倒，火球术和焚烧就够不到后面的伙伴。", "释放光之庇护，选择前排双生天使。", "cast", "shelter", "cast_spell", func(e *Engine) map[string]any {
		d := lessonCard("shelter", lightCost(2))(e)
		d["target_type"], d["target_owner"], d["target_col"], d["target_row"] = "unit", 0, 1, 0
		return d
	})
	l.End(0)
	l.explain("对手虽然有两个攻击法术，但我们已做好防护，可以结束回合。")
	l.Op("梵天发动绝技", "enemy", "use_ability", lessonAbility("enemy"))
	l.Consume(1, "enemy", "梵天")
	l.Cast(1, "fireball", "火球术", 1, 0, fireCost(1))
	l.Read("梵天也在积累负载", "「主动」效果由玩家在自己的回合选择发动时机，「绝技」意味着每张牌每局只能用一次。梵天刚发动了绝技，本回合他的火焰法术每命中一次，人物负载永久加 1 火。", "opponent", "enemy")
	l.Pass(0)
	l.explain("上个回合已经使用了光之庇护，可以不防御来保留更多的费用下个回合使用。")
	l.instruct("选择「不防御」。")
	l.Cast(1, "burn", "焚烧", 1, 0, fireCost(2))
	l.Pass(0)
	l.explain("上个回合已经使用了光之庇护，可以不防御来保留更多的费用下个回合使用。")
	l.instruct("选择「不防御」。")
	l.End(1)
}

// For a quiz, show the instruction only after an unsuccessful attempt.
func (l *lessonPlan) strengthenDawn(summary, reason string) {
	l.chooseField("选择法术", summary, "在决策区选中破晓并确认。", "dawn")
	l.Move("提高破晓的攻击", reason, "在决策区选中「+1攻」并确认。", "pending", "", "resolve_action", lessonData(map[string]any{"selected": []string{"attack"}}))
}

func dawnFinish(l *lessonPlan) {
	l.Chapter("成型")
	l.gatherLight("一键消耗", "庇护已经结束。现在可以一键消耗了。", "hero", "angel", "twin", "flower", "horse", "wand")
	l.angelPair("second", "otherTwin", 0, 0, 2, 1,
		"继续召唤双生天使提高破晓威力。",
		"继续召唤孪生天使提高破晓威力。")
	l.lightPartner("sage", "大法师 伦德萨尔", 0, 1, 7, "大法师入场时能永久强化一个法术。「遗言」在伙伴死亡时触发，他倒下时还能再强化一次。")
	l.Ask("破晓现在 8 威，该选哪个加成？", "这回合只剩 2 光，连一次破晓都打不出。但是手里的日轮法师可以让我们下回合连攻两次。", "card", "dawn",
		[]string{"永久加 1 攻", "永久加 3 威"}, 0,
		"日轮法师进场就能把破晓提升到 9 威，超过对方两个法术。加 1 攻可以让每次多打 1 点伤害。")
	l.instruct("日轮法师进场就能补上缺的 1 威。想让破晓多打伤害，应该提高哪项数值？")
	l.strengthenDawn("永久加成能让每次破晓都受益。", "破晓已有 8 威，先把 1 攻提高到 2 攻。")
	l.learnLight("temper", "心炼", 2, "奥术元素较为特殊，它可以用任意元素支付，你获得的奥术元素也可以用来当做任意元素使用。现在用剩下的 2 光学习心炼，下回合它就能再给破晓加 1 攻。")
	l.End(0)
	l.explain("这一轮的元素都用完了，结束回合。")
	l.Consume(1, "enemy", "梵天")
	l.Cast(1, "burn", "焚烧", 1, 0, fireCost(3), "fireball")
	l.Pass(0)
	l.explain("焚烧主攻，火球术强化，合计 7 威、2 攻。月之辉单独挡不住。用 8 威的破晓能防住，却下回合就没法使用了。不如放弃防御，留破晓反击。")
	l.instruct("选择「不防御」。")
	l.End(1)

	l.Chapter("决胜")
	l.gatherLight("准备反击", "现在有 15 光。日轮法师花 5 光，心炼花 2 光，两次破晓再花 6 光。合计 13 光，够在这一回合取胜。", "hero", "twin", "flower", "horse", "second", "otherTwin", "sage", "wand")
	l.lightPartner("sun", "日轮法师", 1, 0, 5, "这是第八次召唤带光负载的伙伴。日轮法师让破晓达到 9 威，等第一次破晓打完，再用他的主动绝技重置它。")
	l.lightChant("temper", "心炼", "破晓已能进攻。对手还有 6 生命，可以用心炼补足伤害。")
	l.strengthenDawn("永久加成在法术重置后仍然保留，能让两次破晓都受益。", "选加攻，让破晓达到 3 攻、9 威。两次命中正好打掉梵天的 6 生命。")
	l.Ask("该攻击哪个目标？", "尽管破晓本身没有穿透，但选中敌方伙伴时，还会同时命中和它属性相同的所有敌方单位。前后两条烽蛇和梵天都是火焰属性。", "opponent", "snake",
		[]string{"直接点中排的梵天", "选前排的熔岩烽蛇"}, 1,
		"破晓没有穿透，但攻击烽蛇也会同时打到梵天。")
	l.instruct("梵天还在法力范围外。前排有没有和他同属性的伙伴？")
	l.Cast(0, "dawn", "破晓", 1, 0, lightCost(3))
	l.instruct("点选破晓，再点前排的熔岩烽蛇。")
	l.explain("梵天的两个法术就算一起防御也只有 7 威。用 9 威的破晓攻击。")
	l.Pass(1)
	l.Move("重置破晓", "梵天还剩 3 生命。日轮法师的绝技不需要消耗，刚召唤的回合也能发动。", "点击日轮法师的「绝技」。", "card", "sun", "use_ability", lessonAbility("sun"))
	l.chooseField("再次进攻", "日轮法师可以重置横置的光辉法术，让破晓恢复竖置。", "在决策区选中破晓并确认。", "dawn")
	l.Cast(0, "dawn", "破晓", 1, 1, lightCost(3))
	l.instruct("点选破晓，再点梵天。")
	l.explain("两条烽蛇都倒下了，梵天成了新的前排，已经在法力范围内。再花 3 光就能结束这场对决。")
	l.Pass(1)
}
