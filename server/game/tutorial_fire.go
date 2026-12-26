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
func (l *lessonPlan) explain(text string) { l.steps[len(l.steps)-1].text = text }

func windLesson(l *lessonPlan) {
	l.Chapter("二十多年前 · 演武场")
	l.Read("龙卷火", "「穆伶，为师只剩一点生命。接住我这最后一招，再用你的风赢我一次。」", "hero", "enemy")
	l.Move("你是穆伶", "下方是你的战场，敌方人物生命归零就获胜。消耗会将牌横置，把负载变成元素。这场演武已到第 4 回合，穆伶能提供 4 气。", "点击穆伶，消耗她的负载。", "hero", "hero", "consume", lessonCard("hero", nil))
	l.Summon(0, "sprite", "雷精灵", 0, 2, airCost(2))
	l.steps[len(l.steps)-1].freeSummon = true
	l.steps[len(l.steps)-1].alternative = 1
	l.steps[len(l.steps)-1].instruction = "点选任一雷精灵，再点击己方空格。"
	l.explain("手牌里有伙伴和道具。花 2 气召唤一只雷精灵，任选己方空格。留着它为下次反击供气。")
	l.Learn(0, "bolt", "雷击", airCost(2))
	l.explain("从技能池花 2 气学习雷击。它会留在技能区，以后每次施放只需 1 气。")
	l.scrollAttack("元素已经用完。结束回合时，横置的伙伴和法术会重置。留意师父手中的卷轴。")
	l.Chapter("接住这一击")
	l.Move("涡旋屏障 · 5 威", "龙卷火用掉了火流星卷轴。用已学的屏障迎击，防御威力相等就能挡住。透支只支付本次防御，不向元素池存入余量。", "主防选涡旋屏障，跳过强化，透支穆伶。", "defense", "wind", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["wind"]}, "overexert_ids": []string{r["hero"]}, "payment": airCost(2)}
	})
	l.End(1)
	l.Consume(0, "sprite", "雷精灵")
	l.explain("龙卷火：「不错。现在，轮到你了。」穆伶已透支，消耗雷精灵取得施法所需的气。")
	l.Cast(0, "bolt", "雷击", 1, 1, airCost(1))
	l.explain("师父已用掉卷轴，没有法术可以防御。雷击有 1 攻，正好打掉最后一点生命。")
	l.Pass(1)
}

func unionLesson(l *lessonPlan) {
	l.Chapter("多年后 · 地脉山门")
	l.Read("梵天", "「师尊，六枝还守在树人身后。」你是龙卷火。普通单体法术通常只能选最前一排的敌人。先攻破树人。", "opponent", "tree")
	l.Consume(0, "hero", "龙卷火")
	l.Cast(0, "ball", "火球术", 1, 0, fireCost(1))
	l.explain("先用最便宜的火球术试探。树人只剩 1 生命，六枝若要守住前排，就得交出岩石壁垒。")
	l.Op("六枝透支，以 6 威挡下火球术", "wall", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["wall"]}, "overexert_ids": []string{r["enemy"]}, "payment": map[string]int{"地": 2}}
	})
	l.Cast(0, "burn", "焚烧", 1, 0, fireCost(2))
	l.explain("岩石壁垒已经横置，六枝不能再用它。用焚烧清掉前排，人物就会进入法力范围。")
	l.Pass(1)
	l.Chapter("万火归一")
	l.Consume(0, "pure", "至纯之火")
	l.steps[len(l.steps)-1].alternative = 1
	l.explain("龙卷火：「梵天，把你的火给我。」主攻和强化合计需要 5 火。消耗精灵会点燃它，回合末才结算伤害。")
	l.steps[len(l.steps)-1].instruction = "消耗高亮伙伴。两名伙伴可按任意顺序消耗。"
	l.Consume(0, "spark", "火焰精灵")
	l.explain("再取 1 火。点燃要到回合末才结算。")
	l.Cast(0, "union", "万火合一术", 1, 1, fireCost(5), "blast")
	l.explain("威决定能否突破防御，攻决定伤害。万火合一术每 5 威多 1 攻。用爆焰一击强化到 12 威，主攻就有 3 攻。")
	l.Pass(1)
}

func nightLesson(l *lessonPlan) {
	l.Chapter("围山第九夜 · 掌门大殿")
	l.Read("梵天", "「师尊，穆伶说得对。我们赢了一座空山，却连王国的一支军队都挡不住。弟子不能再跟您走下去了。」", "hero", "hero")
	l.Consume(0, "spark", "火焰精灵")
	l.explain("你是梵天，只剩 1 生命。用精灵的火装备面甲，留下烽蛇和面甲为防御付款。")
	l.Move("装备火焰面甲", "面甲会进入装备区。它和伙伴一样，重置后可以透支。", "点选手牌中的火焰面甲，再点高亮的装备位。", "equip", "mask", "equip", lessonCard("mask", fireCost(1)))
	l.scrollAttack("龙卷火：「你也要离我而去？」让面甲重置，准备迎击。")
	l.Move("挡住师父的火", "烈焰反噬只有 4 威，挡不住 5 威的卷轴。用烈焰护体强化，主防成功还能点燃师父。", "透支烽蛇和面甲，保留梵天与精灵的负载用于反击。", "defense", "counter", "defend", func(e *Engine) map[string]any {
		r := e.tutorial.roles
		return map[string]any{"skill_ids": []string{r["counter"]}, "boost_ids": []string{r["guard"]}, "overexert_ids": []string{r["snake"], r["mask"]}, "payment": fireCost(3)}
	})
	l.End(1)
	l.Chapter("最后一次反击")
	l.Move("发动梵天的绝技", "师父被点燃，剩下 5 生命。绝技每局只能用一次。本回合每命中一道火焰法术，梵天的负载永久增加 1 火。", "选择梵天的绝技并确认。", "hero", "hero", "use_ability", func(e *Engine) map[string]any {
		return map[string]any{"instance_id": e.tutorial.roles["hero"], "ability_type": "ultimate"}
	})
	l.Consume(0, "spark", "火焰精灵")
	l.explain("先借精灵的火。等火球命中再消耗梵天，就能多拿 1 火。")
	l.Cast(0, "ball", "火球术", 1, 1, fireCost(1))
	l.explain("师父的卷轴用完了，场上没有已学法术。先用火球术触发绝技。")
	l.Pass(1)
	l.Consume(0, "hero", "梵天")
	l.explain("负载已经从 4 火变成 5 火。接下来由你决定如何打掉最后 4 生命。")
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
