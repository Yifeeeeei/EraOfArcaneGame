package game

import (
	"eraofarcane/model"
	"errors"
	"fmt"
	"slices"
)

var ErrUnknownLesson = errors.New("找不到这堂课，请从教程目录重新选择")

// A plan describes the opening decks and ordinary player actions. It is
// rebuilt per room, with card roles bound only after the initial deal.
type lessonPlan struct {
	id, chapter     string
	opening         func(*Engine) error
	human, opponent *model.Deck
	steps           []tutorialStep
	bindings        []lessonBinding
}
type lessonBinding struct {
	player      int
	role, skill string
	index       int
}

func makeLesson(id string) (*lessonPlan, error) {
	l := &lessonPlan{id: id}
	switch id {
	case TutorialLessonID, "fire-union", "fire-night":
		fireStory(l)
	case "dawn-duel":
		dawnLesson(l)
	case "first-duel-v1":
		l.human, l.opponent = legacyTutorialDecks()
		firstLesson(l)
	case "power-v1":
		l.Chapter("突破防线")
		powerLesson(l)
	case "lines-v1":
		l.Chapter("穿越前排")
		linesLesson(l)
	case "timing-v1":
		_, l.opponent = legacyTutorialDecks()
		l.Chapter("回合之间")
		timingLesson(l)
	default:
		return nil, ErrUnknownLesson
	}
	return l, nil
}

func LessonDecks(id string) (*model.Deck, *model.Deck, error) {
	l, err := makeLesson(id)
	if err != nil {
		return nil, nil, err
	}
	return l.human, l.opponent, nil
}
func (l *lessonPlan) Hand(player int, role string, index int) {
	l.bindings = append(l.bindings, lessonBinding{player: player, role: role, index: index})
}
func (l *lessonPlan) Skill(player int, role, number string) {
	l.bindings = append(l.bindings, lessonBinding{player: player, role: role, skill: number})
}
func (l *lessonPlan) bind(e *Engine) error {
	t := &tutorialSession{id: l.id, steps: l.steps, roles: map[string]string{"hero": e.State.Players[0].Hero.InstanceID, "enemy": e.State.Players[1].Hero.InstanceID}}
	for _, b := range l.bindings {
		ps := e.State.Players[b.player]
		if b.skill != "" {
			for _, skill := range ps.SkillPool {
				if skill.Card.Number == b.skill {
					t.roles[b.role] = skill.InstanceID
					if b.player == 0 {
						t.skillIDs = append(t.skillIDs, skill.InstanceID)
					}
					break
				}
			}
		} else {
			dealt := slices.Concat(ps.Hand, ps.Deck)
			if b.index >= 0 && b.index < len(dealt) {
				t.roles[b.role] = dealt[b.index].InstanceID
			}
		}
		if t.roles[b.role] == "" {
			return fmt.Errorf("%s: unbound tutorial card %s", l.id, b.role)
		}
	}
	e.tutorial = t
	if l.opening != nil {
		return l.opening(e)
	}
	return nil
}

func lessonData(d map[string]any) func(*Engine) map[string]any {
	return func(*Engine) map[string]any { return d }
}
func lessonAbility(role string) func(*Engine) map[string]any {
	return func(e *Engine) map[string]any {
		return map[string]any{"instance_id": e.tutorial.roles[role], "ability_type": "ultimate"}
	}
}
func lessonCard(role string, pay map[string]int) func(*Engine) map[string]any {
	return func(e *Engine) map[string]any {
		d := map[string]any{"instance_id": e.tutorial.roles[role]}
		if len(pay) > 0 {
			d["payment"] = pay
		}
		return d
	}
}

func (l *lessonPlan) Chapter(name string)  { l.chapter = name }
func (l *lessonPlan) explain(text string)  { l.steps[len(l.steps)-1].text = text }
func (l *lessonPlan) instruct(text string) { l.steps[len(l.steps)-1].instruction = text }
func (l *lessonPlan) step(s tutorialStep) {
	s.id = fmt.Sprintf("%s-%03d", l.id, len(l.steps)+1)
	s.chapter = l.chapter
	l.steps = append(l.steps, s)
}
func (l *lessonPlan) Read(title, text, focus, role string) {
	l.step(tutorialStep{title: title, text: text, focus: focus, card: role})
}
func (l *lessonPlan) Move(title, text, instruction, focus, role, action string, data func(*Engine) map[string]any) {
	l.step(tutorialStep{title: title, text: text, instruction: instruction, focus: focus, card: role, action: action, data: data})
}
func (l *lessonPlan) Op(title, role, action string, data func(*Engine) map[string]any) {
	l.step(tutorialStep{player: 1, title: title, card: role, action: action, data: data})
}
func (l *lessonPlan) Open(text string) {
	l.openWithTitle("保留起手", text)
}
func (l *lessonPlan) openWithTitle(title, text string) {
	keep := lessonData(map[string]any{"keep": true})
	l.Move(title, text, "点击「保留手牌」。", "mulligan", "", "mulligan", keep)
	l.Op("对手保留手牌", "", "mulligan", keep)
}
func (l *lessonPlan) play(player int, title, hint, focus, role, action string, data func(*Engine) map[string]any) {
	if player == 1 {
		l.Op("对手"+title, role, action, data)
		return
	}
	l.Move(title, "", hint, focus, role, action, data)
}
func (l *lessonPlan) Consume(player int, role, name string) {
	l.play(player, "消耗"+name, "点击高亮卡牌以消耗。", "card", role, "consume", lessonCard(role, nil))
}
func (l *lessonPlan) Learn(player int, role, name string, pay map[string]int) {
	l.play(player, "学习"+name, "点选技能池中高亮的法术，牌上出现「学习」后再点一次。", "skills", role, "learn_skill", lessonCard(role, pay))
}
func (l *lessonPlan) Summon(player int, role, name string, col, row int, pay map[string]int) {
	l.play(player, "召唤"+name, "选择「召唤」，再点击高亮的空格。", "summon", role, "summon", func(e *Engine) map[string]any {
		d := lessonCard(role, pay)(e)
		d["col"], d["row"] = col, row
		return d
	})
}
func (l *lessonPlan) Cast(player int, role, name string, col, row int, pay map[string]int, boosts ...string) {
	hint := "施放高亮法术，选择标出的落点并确认。"
	if len(boosts) > 0 {
		hint = "先选主攻，再点高亮的「强化」，最后点击敌方落点。"
	}
	l.play(player, "施放"+name, hint, "cast", role, "cast_spell", func(e *Engine) map[string]any {
		d := lessonCard(role, pay)(e)
		d["target_type"], d["target_col"], d["target_row"], d["target_owner"] = "unit", col, row, 1-player
		if len(boosts) > 0 {
			ids := make([]string, len(boosts))
			for i, r := range boosts {
				ids[i] = e.tutorial.roles[r]
			}
			d["boost_ids"] = ids
		}
		return d
	})
}
func (l *lessonPlan) Pass(player int) {
	l.play(player, "不防御", "在右侧选择「不防御」。", "no_defend", "", "no_defend", lessonData(nil))
}
func (l *lessonPlan) End(player int) {
	l.play(player, "结束回合", "点击「结束回合」。", "end_turn", "", "end_turn", lessonData(nil))
}
func (l *lessonPlan) Discard(player int, role string) {
	l.play(player, "弃至手牌上限", "在右侧选中指定手牌，确认弃牌。", "pending", role, "resolve_action", func(e *Engine) map[string]any {
		return map[string]any{"selected": []string{e.tutorial.roles[role]}}
	})
}

// Questions are local practice. A correct choice unlocks the same continue
// control as a reading step and never changes the battle state.
func (l *lessonPlan) Ask(title, text, focus, role string, options []string, correct int, explanation string) {
	l.step(tutorialStep{title: title, text: text, focus: focus, card: role, question: &tutorialQuestion{Options: options, Correct: correct, Explanation: explanation}})
}
