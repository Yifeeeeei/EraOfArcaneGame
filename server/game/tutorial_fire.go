package game

import (
	"eraofarcane/model"
	"fmt"
	"slices"
	"strings"
)

// Fire chapters begin in the middle of a duel. Only the opening is staged.
// All subsequent costs, resets, defenses and lethal damage use ordinary actions.
func storyDeck(hero, opening string) *model.Deck {
	main := "1021001 1021002 1021003 1021004 1021005 1021013 2021001 2021008 "
	var skills string
	switch hero {
	case "4311003":
		main += "1321011 1321001 1321005 1321007 1321008 1321009 1321014"
		skills = "3321002 3321010 3321001 3321003 3321004 3321005 3321006 3321009 3321011 3321013"
	case "4411003":
		main += "1421003 1421004 1421005 1421006 1421007 1421008 1421011"
		skills = "3421005 3421001 3421002 3421003 3421004 3421006 3421007 3421008 3421010 3421011"
	default:
		main += "1121001 1121006 1121007 1121015 2121006 2121011 2121013"
		skills = "3121001 3121002 3121003 3121004 3121005 3121006 3121009 3121012 3121013 3121015"
	}
	return lessonDeck(hero, strings.Fields(main), strings.Fields(opening), strings.Fields(skills))
}
func fireCost(n int) map[string]int { return map[string]int{"火": n} }
func airCost(n int) map[string]int  { return map[string]int{"气": n} }

func teacherDeck() *model.Deck {
	return storyDeck("4111001", "2121011 2121013 2121013 1121015 1121015")
}

func fireStory(l *lessonPlan) {
	var learned []string
	switch l.id {
	case "fire-wind":
		l.human, l.opponent = TutorialDecks()
		l.Hand(0, "sprite", 0)
		l.Skill(0, "bolt", "3321002")
		l.Skill(0, "wind", "3321010")
		learned = []string{"wind"}
	case "fire-union":
		l.human = storyDeck("4111001", "1121007 1121001 2121013 2121013 1121015")
		l.opponent = storyDeck("4411003", "1421003 1421005 1421005 1421007")
		l.Hand(0, "pure", 0)
		l.Hand(0, "spark", 1)
		l.Hand(1, "tree", 0)
		l.Skill(1, "wall", "3421005")
		l.Skill(0, "ball", "3121001")
		l.Skill(0, "burn", "3121002")
		l.Skill(0, "union", "3101002")
		l.Skill(0, "blast", "3121009")
		learned = []string{"wall", "ball", "burn", "union", "blast"}
	case "fire-night":
		l.opponent = teacherDeck()
		l.human = storyDeck("4111003", "1121001 1121006 2121006 2121013 2121013")
		l.Hand(0, "spark", 0)
		l.Hand(0, "snake", 1)
		l.Hand(0, "mask", 2)
		l.Skill(0, "ball", "3121001")
		l.Skill(0, "burn", "3121002")
		l.Skill(0, "blast", "3121009")
		l.Skill(0, "guard", "3121012")
		l.Skill(0, "counter", "3121013")
		learned = []string{"ball", "burn", "blast", "guard", "counter"}
	}
	if l.id != "fire-union" {
		l.Hand(1, "scroll", 0)
	}
	l.opening = func(e *Engine) error {
		// Skip mulligan for the staged board. Draw and announce the correct round.
		for i, ps := range e.State.Players {
			ps.redrawsRemaining = 0
			e.State.MulliganDone[i] = true
		}
		e.startGameAt(4)
		enemy := e.State.Players[1].Hero
		switch l.id {
		case "fire-wind":
			enemy.CurrentLife = 1
		case "fire-union":
			// A room-local character, never registered in the playable card pool.
			six := *enemy.Card
			six.Number = "tutorial-six"
			six.Name = "地脉掌门 六枝"
			six.Description = "地脉门派掌门 · 教程限定人物"
			six.Quote = ""
			six.OutputPath = ""
			six.EffectCategories = nil
			six.EffectOptionality = nil
			enemy.Card = &six
			enemy.CurrentLife = 3
		case "fire-night":
			e.State.Players[0].Hero.CurrentLife = 1
			e.State.Players[0].Hero.IsHorizontal = true
		}
		for _, b := range l.bindings {
			ps := e.State.Players[b.player]
			if slices.Contains(learned, b.role) {
				if !e.learnSkillFromPoolWithoutCost(b.player, e.tutorial.roles[b.role], "") {
					return fmt.Errorf("cannot prepare %s", b.role)
				}
				for _, s := range ps.Skills {
					if s != nil {
						s.IsHorizontal = false
					}
				}
			}
			var pos Position
			switch b.role {
			case "pure", "snake":
				pos = Position{Col: 0, Row: 2}
			case "spark":
				pos = Position{Col: 2, Row: 2}
			case "tree":
				pos = Position{Col: 1, Row: 0}
			default:
				continue
			}
			c, i := ps.FindHandCard(e.tutorial.roles[b.role])
			if c == nil {
				return fmt.Errorf("missing %s", b.role)
			}
			ps.Hand = slices.Delete(ps.Hand, i, i+1)
			ps.Units[pos.Col][pos.Row] = c
			c.Position = &pos
			c.IsHorizontal = b.role == "snake"
		}
		return nil
	}
	switch l.id {
	case "fire-wind":
		windLesson(l)
	case "fire-union":
		unionLesson(l)
	case "fire-night":
		nightLesson(l)
	}
}

func (l *lessonPlan) scrollAttack(text string) {
	l.End(0)
	l.explain(text)
	l.Consume(1, "enemy", "龙卷火")
	l.Cast(1, "scroll", "火流星卷轴", 1, 1, fireCost(3))
}

func windLesson(l *lessonPlan) {
	l.Chapter("二十多年前 · 演武场")
	l.Read("", "", "scene", "")
	l.Read("龙卷火", "「穆伶，为师只剩一点生命值了。接住我这最后一招，再用你的法术赢我一次。」", "hero", "enemy")
	l.Read("你是穆伶", "上方和下方3x3的区域是双方的战场，中央的是人物牌，人物的生命值归零另一方就获胜。", "board", "")
	l.Move("你是穆伶", "消耗意味着将牌横置，并把卡牌上的负载变成元素。穆伶身上有4点负载，能够提供 4 点大气元素。", "点击穆伶，消耗她的负载。", "hero", "hero", "consume", lessonCard("hero", nil))
	l.Summon(0, "sprite", "雷精灵", 0, 2, airCost(2))
	l.steps[len(l.steps)-1].freeSummon = true
	l.instruct("点选任一雷精灵，再点击己方空格。")
	l.explain("你的手牌里有伙伴牌和道具牌。请花费 2 气召唤一只雷精灵，任选己方空格。")
	l.Read("召唤雷精灵", "雷精灵自身有1气1光负载，但是在入场后会自动横置，因此这个回合不能再获得元素了", "card", "sprite")
	l.Read("学习雷击", "接下来从技能池学习技能。技能不需要抽到手牌，你可以直接花费元素学习", "skill_tab", "")
	l.instruct("点击切换到技能池")
	l.Learn(0, "bolt", "雷击", airCost(2))
	l.explain("从技能池花费 2 气学习雷击。技能在学习后会一直留在你的技能槽中，以后每次施放还需要花费 1 气。")
	l.Read("学习雷击", "与伙伴相同，技能学习后也会进入横置状态，这个回合无法使用了", "card", "bolt")
	l.scrollAttack("你的元素已经用完，可以结束回合了。结束回合时，你横置的卡牌都会重置，你剩余的元素也都会清空。")
	l.Chapter("防御对手的攻击")
	l.Move("法术防御", "对手使用火流星卷轴来进攻。法术卷轴是一种一次性的法术。你可以用你已学的技能来进行防御，防御威力达到或超过攻击威力就能挡住。", "点选涡旋屏障。", "defense", "wind", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["wind"]}, "overexert_ids": []string{r["hero"]}, "payment": airCost(2)}
	})
	l.steps[len(l.steps)-1].defenseCues = []tutorialCue{
		{Title: "法术防御", Text: "攻击和防御时都可以使用其他法术强化来提升威力。不过此时火流星有5点威力，涡旋屏障也是5点，这次不需要强化了。", Instruction: "点击跳过强化。"},
		{Title: "法术防御", Text: "由于刚刚回合结束时你的元素已清空，此时使用技能需要透支你卡牌上的负载来支付花费。透支卡牌剩余的元素不会保留", Instruction: "点击透支穆伶。"},
	}
	l.End(1)
	l.Consume(0, "sprite", "雷精灵")
	l.explain("龙卷火：「不错。现在，轮到你了。」穆伶已透支进入横置状态，现在消耗雷精灵来取得元素。")
	l.Cast(0, "bolt", "雷击", 1, 1, airCost(1))
	l.explain("师父现在没有法术可以防御。雷击具有 1 点攻击，不被防御的话会造成 1 点伤害，正好打掉最后一点生命。")
	l.instruct("施放雷击，选择标出的落点并确认。")
	l.Pass(1)
}

func unionLesson(l *lessonPlan) {
	l.Chapter("多年后 · 地脉山门")
	l.Read("", "", "scene", "")
	l.Read("梵天", "「师尊，六枝还躲在树人身后。」普通的单体法术通常只能选最前一排的敌人，因此要攻击六枝，你需要先消灭他的树人。", "opponent", "tree")
	l.Consume(0, "hero", "龙卷火")
	l.Cast(0, "ball", "火球术", 1, 0, fireCost(1))
	l.explain("先用最便宜的火球术来试探。树人只剩下 1 生命，六枝若想防御，就得使用掉岩石壁垒。")
	l.Op("六枝透支，以 6 威挡下火球术", "wall", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["wall"]}, "overexert_ids": []string{r["enemy"]}, "payment": map[string]int{"地": 2}}
	})
	l.Cast(0, "burn", "焚烧", 1, 0, fireCost(2))
	l.explain("岩石壁垒已经横置了，这个回合六枝不能再使用它。接下来用焚烧清理掉前排，这样对方人物就会进入你的法力范围。")
	l.Pass(1)
	l.Chapter("万火归一")
	l.Consume(0, "pure", "至纯之火")
	l.steps[len(l.steps)-1].alternative = 1
	l.explain("龙卷火：「梵天，把你的火焰力量借给我。」消耗你场上的伙伴来获得法术需要的元素。")
	l.Consume(0, "spark", "火焰精灵")
	l.explain("消耗你场上的伙伴来获得法术需要的元素。")
	l.Cast(0, "union", "万火合一术", 1, 1, fireCost(5), "blast")
	l.explain("法术被强化时通常不会叠加攻击力和效果，不过万火合一不同，它可以通过叠加威力来增加攻击。用爆焰一击来强化它到 12 威，这样就有 3 点攻击。")
	l.instruct("先选万火合一，再点爆焰一击来强化，最后选择目标。")
	l.Pass(1)
}

func nightLesson(l *lessonPlan) {
	l.Chapter("第九夜 · 掌门大殿")
	l.Read("", "", "scene", "")
	l.Read("梵天", "「师尊，穆伶说得对。我们赢下了一座座空山，却连王国的一支军队都抵挡不住。弟子不能再跟您走下去了。」", "hero", "hero")
	l.Consume(0, "spark", "火焰精灵")
	l.explain("你是梵天，只剩 1 生命。用火焰精灵的元素装备面甲，这样下回合能有更多的元素。")
	l.Move("装备火焰面甲", "面甲是一张道具牌，使用后会进入装备区。它和伙伴一样拥有负载，可以消耗或透支来获得元素。", "点选手牌中的火焰面甲，再点高亮的装备位。", "equip", "mask", "equip", lessonCard("mask", fireCost(1)))
	l.scrollAttack("龙卷火：「你也要离我而去？」结束回合，准备迎击。")
	l.Move("法术防御", "烈焰反噬只有 4 威，挡不住 5 威的卷轴，需要使用烈焰护体进行强化。", "使用烈焰反噬防御，烈焰护体强化，透支烽蛇和面甲。", "defense", "counter", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["counter"]}, "boost_ids": []string{r["guard"]}, "overexert_ids": []string{r["snake"], r["mask"]}, "payment": fireCost(3)}
	})
	l.Read("法术防御", "防御成功，由于烈焰反噬的效果还会给对方人物叠加1点点燃，这样他在回合结束时会受到1点伤害", "opponent", "enemy")
	l.End(1)
	l.Chapter("最后一次反击")
	l.Move("发动绝技", "师父还剩下 5 生命，是时候使用你的绝技了。绝技每局只能用一次。本回合每命中一个火焰法术，梵天的负载永久增加 1 火。", "选择梵天的绝技并确认。", "hero", "hero", "use_ability", lessonAbility("hero"))
	l.Consume(0, "spark", "火焰精灵")
	l.explain("先消耗你的伙伴。等火球术命中后再消耗梵天，这样就能多拿 1 火。")
	l.Cast(0, "ball", "火球术", 1, 1, fireCost(1))
	l.explain("师父场上没有已学法术。先用火球术来进攻。")
	l.Pass(1)
	l.Consume(0, "hero", "梵天")
	l.explain("你的负载已经从 4 火变成 5 火。接下来由你决定如何打掉最后 4 生命。")
	l.Cast(0, "burn", "焚烧", 1, 1, fireCost(2))
	l.steps[len(l.steps)-1].alternative = 2
	l.Pass(1)
	l.Cast(0, "blast", "爆焰一击", 1, 1, fireCost(3))
	l.Pass(1)
	for _, i := range []int{len(l.steps) - 4, len(l.steps) - 2} {
		s := &l.steps[i]
		s.focus = "finish"
		s.title = "击败龙卷火"
		s.instruction = "自己选择主攻法术，点击师父。"
		s.text = "师父已无防御手段。看看还剩多少生命，再比较法术的攻击与使用费用。"
	}
}
