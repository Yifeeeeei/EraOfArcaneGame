package game

import "fmt"

// Turns count enemy main phases, independent of who won the opening toss.
// The same schedule drives the public forecast and the actual effects. It
// contains no hand information and never reserves an AI action or a target.
type adventureEncounter struct {
	turns []int
	kind  string
	card  string
	title string
	text  string
}

var adventureEncounters = map[string][]adventureEncounter{
	"shoal": {
		{[]int{1}, "learn", "3221002", "灯下薄冰", "免费学会「冰锥术」，横置入场。"},
	},
	"bones": {
		{[]int{1}, "learn", "3621008", "亡者应召", "免费学会「亡者之怒」。每有伙伴死亡，此法术永久加 1 威。"},
		{[]int{2}, "middle", "1621011", "旧旗再举", "在敌方中列最靠前的空位召唤「白骨骑士」。它能复生一次。"},
	},
	"echo": {
		{[]int{1}, "learn", "3621105", "失声", "免费学会「恐吓」。我方每有一个法术带虚弱，恐吓加 1 威、1 攻，最多计两个。"},
		{[]int{2, 4}, "weaken", "", "涂去咒文", "我方技能区威力最高的竖置法术虚弱 1。没有竖置法术时选横置，同威取编号较小的技能槽。"},
	},
	"frost": {
		{[]int{1}, "front", "1221004", "镜中来客", "在敌方前排召唤「寒霜傀儡」。入场时冻结法力范围内的一个我方伙伴。"},
		{[]int{3, 5}, "freeze", "", "寒泉漫阶", "我方伙伴最多的一排，所有伙伴各冻结 1。数量相同时优先靠前的一排。"},
	},
	"pillars": {
		{[]int{1}, "learn", "3621003", "扫阵", "免费学会「死亡收割」，威胁我方整个前排。"},
		{[]int{2}, "back", "1621106", "收魂", "在敌方后排召唤「猎魂者」。每回合首次命中的敌方法术永久加 2 威。"},
	},
	"gate": {
		{[]int{1}, "learn", "3621010", "血祭", "免费学会「血魔爆」。献祭前排暗影伙伴，造成等同于其生命值的伤害。"},
		{[]int{2, 4}, "front", "1621008", "替死者", "在敌方前排召唤「南境奴隶」，可用于「血魔爆」的献祭。"},
	},
}

// The regular altar keeps its original three-blade duel. On the second
// difficulty only, enemy turns between the blades also carry threats.
var emberAltarEncounters = []adventureEncounter{
	{[]int{1}, "learn", "3621102", "旧伤", "免费学会「报应」。本回合和上回合，敌方人物每受 1 点伤害，此法术加 1 攻。"},
	{[]int{3}, "front", "1621107", "血色蔷薇", "在敌方前排召唤「蔷薇死神」，2 攻、3 血。"},
}

func (a *adventureBattle) nextBladePower() int {
	if a.Node == "bridge" {
		return 5
	}
	return 5 + 2*a.blade
}

func (a *adventureBattle) nextEncounter() (adventureEncounter, int) {
	schedule := adventureEncounters[a.Node]
	if a.Node == "altar" && a.Hard {
		schedule = emberAltarEncounters
	}
	for _, effect := range schedule {
		for _, turn := range effect.turns {
			if turn > a.encounterTurn {
				return effect, turn
			}
		}
	}
	return adventureEncounter{}, 0
}

func (e *Engine) adventureIntent() any {
	if e.State.Phase == PhaseGameOver || e.duelHasFallenHero() {
		return nil
	}
	a := e.adventure
	effect, turn := a.nextEncounter()
	targets := []string{}
	if a.hasNextBlade() && (turn == 0 || 2*(a.blade+1) < turn) {
		turn = 2 * (a.blade + 1)
		effect = adventureEncounter{title: "归剑", text: fmt.Sprintf("%d 威、2 攻，指向我方中列最靠前的可选单位。", a.nextBladePower())}
		if unit := e.adventureBladeTarget(e.State.CurrentTurn == 0 && e.State.Phase == PhaseMain); unit != nil {
			targets = append(targets, unit.InstanceID)
		}
	} else if turn == 0 {
		return nil
	} else {
		for _, card := range e.encounterTargets(effect.kind) {
			targets = append(targets, card.InstanceID)
		}
	}
	intent := map[string]any{"turn": turn, "title": effect.title, "text": effect.text, "targets": targets}
	if effect.card != "" {
		intent["card"] = effect.card
	}
	return intent
}

func (e *Engine) encounterTargets(kind string) []*CardInstance {
	p := e.State.Players[0]
	switch kind {
	case "weaken":
		// Iterate in slot order and only replace on strictly better power.
		var best *CardInstance
		var power int
		for _, skill := range p.Skills {
			if !canInstanceBeWeakened(skill) || !isCombatSpellCard(skill.Card) {
				continue
			}
			current := e.currentSpellPower(skill)
			if best == nil || (best.IsHorizontal && !skill.IsHorizontal) ||
				(best.IsHorizontal == skill.IsHorizontal && current > power) {
				best, power = skill, current
			}
		}
		if best != nil {
			return []*CardInstance{best}
		}
	case "freeze":
		var largest []*CardInstance
		for row := range p.Units[0] {
			var companions []*CardInstance
			for col := range p.Units {
				unit := p.Units[col][row]
				if unit != nil && unit.CurrentLife > 0 && unit.Card.IsCompanion() {
					companions = append(companions, unit)
				}
			}
			if len(companions) > len(largest) {
				largest = companions
			}
		}
		return largest
	}
	return nil
}

func (e *Engine) encounterPosition(kind string) (Position, bool) {
	units := &e.State.Players[1].Units
	if kind == "middle" {
		for row, unit := range units[1] {
			if unit == nil {
				return Position{Col: 1, Row: row}, true
			}
		}
	} else {
		row := 0
		if kind == "back" {
			row = 2
		}
		for _, col := range []int{1, 0, 2} {
			if units[col][row] == nil {
				return Position{Col: col, Row: row}, true
			}
		}
	}
	return Position{}, false
}

func (e *Engine) resolveAdventureEncounter() {
	a := e.adventure
	effect, turn := a.nextEncounter()
	if turn == 0 || turn != a.enemyTurn {
		return
	}
	// Commit before entry triggers or a choice can suspend resolution.
	a.encounterTurn = turn
	log := func(message string) {
		e.emit(GameEvent{Type: "adventure", Player: -1, Data: map[string]any{
			"kind": "encounter", "turn": turn, "message": effect.title + " · " + message,
		}})
	}
	switch effect.kind {
	case "learn":
		for _, skill := range e.State.Players[1].SkillPool {
			if skill != nil && skill.Card.Number == effect.card && e.learnSkillFromPoolWithoutCost(1, skill.InstanceID, "") {
				log("敌方免费学会「" + skill.Card.Name + "」。")
				return
			}
		}
		log("敌方未能学会技能。")
	case "front", "middle", "back":
		pos, ok := e.encounterPosition(effect.kind)
		if !ok {
			log("没有空位，援军未能入场。")
			return
		}
		if unit := e.summonFreshCardAtPosition(1, effect.card, pos, true); unit != nil {
			log("敌方召唤「" + unit.Card.Name + "」。")
		} else {
			log("援军未能入场。")
		}
	case "weaken":
		targets := e.encounterTargets(effect.kind)
		if len(targets) == 0 {
			log("技能区没有可涂去的法术。")
			return
		}
		skill := targets[0]
		if e.addStatus(skill, StatusWeaken, 1) {
			log("「" + skill.Card.Name + "」受到虚弱 1。")
		} else {
			log("「" + skill.Card.Name + "」免疫虚弱。")
		}
	case "freeze":
		targets := e.encounterTargets(effect.kind)
		if len(targets) == 0 {
			log("寒潮退去，我方场上没有伙伴。")
			return
		}
		log(fmt.Sprintf("寒潮涌向我方第 %d 排，波及 %d 名伙伴。", targets[0].Position.Row+1, len(targets)))
		// Lock the row once. A relic or status trigger may open a choice
		// before the next companion, or remove a later target from play.
		var steps []func()
		for _, unit := range targets {
			visit := fieldVisit(unit)
			steps = append(steps, func() {
				if e.isBattlefieldInstance(unit) && unit.fieldLife == visit && unit.CurrentLife > 0 {
					e.addStatus(unit, StatusFreeze, 1)
				}
			})
		}
		e.runResolution("adventure frost", steps...)
	}
}
