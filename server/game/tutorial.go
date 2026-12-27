package game

import (
	"encoding/json"
	"eraofarcane/model"
	"fmt"
	"reflect"
	"slices"
)

const TutorialLessonID = "fire-wind"

type tutorialQuestion struct {
	Options     []string `json:"options"`
	Correct     int      `json:"correct"`
	Explanation string   `json:"explanation"`
}

// A defense is a single game action, but the player builds it in three stages.
type tutorialCue struct {
	Title       string `json:"title"`
	Text        string `json:"text"`
	Instruction string `json:"instruction"`
}

type tutorialStep struct {
	defenseCues                                        []tutorialCue
	alternative                                        int // forward offset to an interchangeable action
	freeSummon                                         bool
	groupConsume                                       bool
	createdRole, createdNumber                         string // bound after a card creates a new hand card
	question                                           *tutorialQuestion
	id, chapter, title, text, instruction, focus, card string
	player                                             int
	action                                             string
	data                                               func(*Engine) map[string]any
}

type tutorialSession struct {
	id       string
	skillIDs []string
	steps    []tutorialStep
	index    int
	roles    map[string]string
	failure  string
}

func lessonDeck(hero string, types, opening, skills []string) *model.Deck {
	remaining := map[string]int{}
	for _, number := range types {
		remaining[number] = 2
	}
	main := append([]string{}, opening...)
	for _, number := range opening {
		remaining[number]--
	}
	for _, number := range types {
		for range remaining[number] {
			main = append(main, number)
		}
	}
	return &model.Deck{HeroID: hero, MainDeck: main, SkillPool: skills}
}

// TutorialDecks returns fresh, legal decks. Its declared order is private to the
// authored scenario; it never changes normal-game shuffling or deck visibility.
func TutorialDecks() (*model.Deck, *model.Deck) {
	return storyDeck("4311003", "1321011 1321011 1321009 1321009 1321014"), teacherDeck()
}

// Keep published clients on their original scripts until they upgrade.
func legacyTutorialDecks() (*model.Deck, *model.Deck) {
	human := lessonDeck("4111003", []string{
		"1021001", "1021002", "1021003", "1021004", "1021005", "1021013", "1121005", "1121006", "1121007", "1121015", "1121105", "2021001", "2021008", "2121006", "2121103",
	}, []string{"1021001", "2121006", "1021001", "2121006", "2021001", "2021001", "1121006", "1121006", "1121007"}, []string{
		"3121009", "3121012", "3121001", "3221002", "3321002", "3321005", "3321106", "3521006", "3621001", "3621005",
	})
	opponent := lessonDeck("4211001", []string{
		"1021001", "1021002", "1021003", "1021004", "1021005", "1021013", "1221002", "1221003", "1221007", "1221009", "1221104", "1221113", "2021001", "2021008", "2221007",
	}, nil, []string{"3221002", "3121001", "3121009", "3321002", "3321005", "3321106", "3521006", "3621001", "3621005", "3121012"})
	return human, opponent
}

func arrangeScenarioDeck(ps *PlayerState) {
	queues := map[string][]*CardInstance{}
	for _, card := range ps.Deck {
		queues[card.Card.Number] = append(queues[card.Card.Number], card)
	}
	ordered := make([]*CardInstance, 0, len(ps.Deck))
	for _, number := range ps.DeckDef.MainDeck {
		ordered = append(ordered, queues[number][0])
		queues[number] = queues[number][1:]
	}
	ps.Deck = ordered
}

// SetupTutorialGame starts the first chapter at its authored opening.
func (e *Engine) SetupTutorialGame(name string) error {
	return e.SetupTutorialLesson(name, TutorialLessonID)
}

func (e *Engine) SetupTutorialLesson(name, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.tutorial != nil || e.State.Players[0] != nil {
		return fmt.Errorf("game already initialized")
	}
	l, err := makeLesson(id)
	if err != nil {
		return err
	}
	p1, p2 := l.human, l.opponent
	for _, deck := range []*model.Deck{p1, p2} {
		if err := deck.Validate(getCardDB()); err != nil {
			return err
		}
	}
	opponentName := TutorialOpponentName(id, getCardDB()[p2.HeroID].Name)
	if err := e.setupGameWithOrder(name, p1, opponentName, p2, 0, true); err != nil {
		return err
	}
	return l.bind(e)
}

func TutorialOpponentName(id, hero string) string {
	if id == "fire-union" {
		return "地脉掌门 六枝"
	}
	return "教学对手 · " + hero
}

func copyTutorialData(data map[string]any) map[string]any {
	if data == nil {
		return map[string]any{}
	}
	raw, _ := json.Marshal(data)
	result := map[string]any{}
	_ = json.Unmarshal(raw, &result)
	return result
}

// Remove only empty optional protocol fields. Zero coordinates remain material.
func normalizedTutorialData(data map[string]any) map[string]any {
	result := copyTutorialData(data)
	for k, v := range result {
		// Players may choose the highlighted tap sources in any order. Only
		// compare sets here, retaining the submitted order for the game action.
		if k == "overexert_ids" {
			if ids, ok := v.([]any); ok {
				ordered := make([]string, len(ids))
				for i, id := range ids {
					ordered[i], _ = id.(string)
				}
				slices.Sort(ordered)
				result[k] = ordered
			}
		}
		if k == "payment" {
			if elements, ok := v.(map[string]any); ok {
				for element, amount := range elements {
					if amount == float64(0) {
						delete(elements, element)
					}
				}
			}
		}
		empty := v == nil
		switch value := v.(type) {
		case string:
			empty = value == ""
		case bool:
			empty = !value
		case []any:
			empty = len(value) == 0
		case map[string]any:
			empty = len(value) == 0
		}
		if empty {
			delete(result, k)
		}
	}
	return result
}

func (e *Engine) tutorialStepAction(step tutorialStep) ActionMessage {
	data := map[string]any{}
	if step.data != nil {
		data = copyTutorialData(step.data(e))
	}
	if step.action == "resolve_action" && e.State.PendingAction != nil {
		data["decision_id"] = e.State.PendingAction.DecisionID
	}
	action := step.action
	if action == "" {
		action = "tutorial_continue"
	}
	revision := e.revision
	return ActionMessage{Action: action, Data: data, ExpectedRevision: &revision}
}

// Only consecutive, explicitly grouped sources can be consumed in any order.
// Each request still pays for exactly one normal consume action.
func (t *tutorialSession) consumeGroup() []tutorialStep {
	end := t.index
	for end < len(t.steps) && t.steps[end].groupConsume {
		end++
	}
	return t.steps[t.index:end]
}

func (t *tutorialSession) alternativeOffset(step tutorialStep, action ActionMessage) int {
	if step.groupConsume && action.Action == "consume" {
		for i, candidate := range t.consumeGroup() {
			if action.Data["instance_id"] == t.roles[candidate.card] {
				return i
			}
		}
	}
	if step.alternative > 0 {
		alt := t.steps[t.index+step.alternative]
		if action.Action == alt.action && action.Data["instance_id"] == t.roles[alt.card] {
			return step.alternative
		}
	}
	return 0
}

func (e *Engine) validateTutorialAction(player int, action *ActionMessage) error {
	t := e.tutorial
	if t == nil {
		return nil
	}
	if action.ExpectedRevision == nil {
		return fmt.Errorf("教学战场已更新，请同步后重试")
	}
	if player == 0 && action.Action == "surrender" {
		return nil
	}
	if t.failure != "" {
		return fmt.Errorf("教学暂停，请重新开始：%s", t.failure)
	}
	if t.index >= len(t.steps) || e.State.Phase == PhaseGameOver {
		return fmt.Errorf("教学已结束")
	}
	step := t.steps[t.index]
	expected := e.tutorialStepAction(t.steps[t.index+t.alternativeOffset(step, *action)])
	if player != step.player || action.Action != expected.Action {
		return fmt.Errorf("请按当前教学提示操作：%s", step.title)
	}
	// A unique-cost client may omit payment; pin that omission to the authored
	// payment rather than allowing the engine to pick a different resource.
	data := copyTutorialData(action.Data)
	if payment, ok := expected.Data["payment"]; ok && data["payment"] == nil {
		data["payment"] = payment
	}
	if decisionID, ok := expected.Data["decision_id"]; ok && data["decision_id"] == nil {
		data["decision_id"] = decisionID // Existing UI binds pending choices by revision.
	}
	if step.freeSummon && action.Action == "summon" {
		id, _ := data["instance_id"].(string)
		card, _ := e.State.Players[0].FindHandCard(id)
		original, _ := e.State.Players[0].FindHandCard(t.roles[step.card])
		if card != nil && original != nil && card.Card.Number == original.Card.Number {
			// The ordinary summon handler checks bounds, vacancy and payment.
			for _, k := range []string{"instance_id", "col", "row"} {
				expected.Data[k] = data[k]
			}
		}
	}
	if !reflect.DeepEqual(normalizedTutorialData(data), normalizedTutorialData(expected.Data)) {
		return fmt.Errorf("本步已限定卡牌、目标和支付方案，请按提示选择")
	}
	action.Data = data
	return nil
}

func (e *Engine) completeTutorialStep(player int, action ActionMessage) {
	t := e.tutorial
	if t == nil || t.index >= len(t.steps) || action.Action == "surrender" {
		return
	}
	step := t.steps[t.index]
	if player == step.player {
		if step.freeSummon && action.Action == "summon" {
			t.roles[step.card] = action.Data["instance_id"].(string)
		}
		if step.createdRole != "" {
			// Entry effects append to the hand. Prefer the fresh copy over
			// any identical token that was already held.
			for _, c := range slices.Backward(e.State.Players[player].Hand) {
				if c.Card.Number == step.createdNumber {
					t.roles[step.createdRole] = c.InstanceID
					break
				}
			}
			if t.roles[step.createdRole] == "" {
				t.failure = "未找到本步产生的衍生牌"
			}
		}
		if offset := t.alternativeOffset(step, action); offset > 0 {
			// Defer the original action only after a successful alternative.
			// Preserve its bindings and hints, but keep progress IDs monotonic.
			next := &t.steps[t.index+offset]
			step.id, step.alternative = next.id, 0
			*next = step
		}
		t.index++
	}
	if e.State.Phase == PhaseGameOver && (e.State.Winner != 0 || t.index != len(t.steps)) {
		t.failure = "对局结果与教学流程不一致"
	}
}

// NextTutorialOpponentAction returns only one detached scripted action. Human
// pauses are never auto-acknowledged. ExpectedRevision closes the query/act gap.
func (e *Engine) NextTutorialOpponentAction() *ActionMessage {
	e.mu.Lock()
	defer e.mu.Unlock()
	t := e.tutorial
	if t == nil || t.failure != "" || t.index >= len(t.steps) || e.State.Phase == PhaseGameOver || t.steps[t.index].player != 1 {
		return nil
	}
	action := e.tutorialStepAction(t.steps[t.index])
	return &action
}

func (e *Engine) PauseTutorial(reason string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.tutorial != nil {
		e.tutorial.failure = reason
	}
}

func (e *Engine) tutorialInfo(player int) any {
	t := e.tutorial
	if t == nil || player != 0 {
		return nil
	}
	info := map[string]any{"lesson_id": t.id, "index": t.index, "total": len(t.steps), "failure": t.failure,
		"completed": e.State.Phase == PhaseGameOver && e.State.Winner == 0 && t.index == len(t.steps)}
	if t.index >= len(t.steps) {
		return info
	}
	step := t.steps[t.index]
	if q := step.question; q != nil {
		info["question"] = tutorialQuestion{Options: append([]string{}, q.Options...), Correct: q.Correct, Explanation: q.Explanation}
	}
	info["id"] = step.id
	info["chapter"] = step.chapter
	info["title"] = step.title
	info["text"] = step.text
	info["instruction"] = step.instruction
	info["focus"] = step.focus
	info["waiting"] = step.player != 0
	info["reading"] = step.action == "" && step.player == 0
	info["lesson_skill_ids"] = append([]string{}, t.skillIDs...)
	if step.player == 0 {
		info["card_id"] = t.roles[step.card]
		info["allowed"] = e.tutorialStepAction(step)
		if len(step.defenseCues) > 0 {
			first := tutorialCue{Title: step.title, Text: step.text, Instruction: step.instruction}
			info["defense_cues"] = append([]tutorialCue{first}, step.defenseCues...)
		}
		if step.groupConsume {
			var ids []string
			for _, s := range t.consumeGroup() {
				ids = append(ids, t.roles[s.card])
			}
			info["consume_ids"] = ids
		}
		if step.freeSummon {
			var ids []string
			ps := e.State.Players[0]
			base, _ := ps.FindHandCard(t.roles[step.card])
			for _, c := range ps.Hand {
				if base != nil && c.Card.Number == base.Card.Number {
					ids = append(ids, c.InstanceID)
				}
			}
			info["summon_ids"] = ids
		}
		if step.alternative > 0 {
			info["alternative"] = e.tutorialStepAction(t.steps[t.index+step.alternative])
		}
		if step.focus == "finish" {
			info["card_id"] = ""
		}
	}
	return info
}
