package game

// Legal plays for look-ahead, each with the taps that pay for it.

import (
	"eraofarcane/cards"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// PlanningMove is one meaningful play, including the taps that pay for it.
type PlanningMove struct {
	Steps []ActionMessage `json:"steps"`
	Text  string          `json:"text"`
	Kind  string          `json:"kind"`
	Card  string          `json:"card,omitempty"`
}

func (m PlanningMove) Key() string {
	if len(m.Steps) == 0 {
		return ""
	}
	last := m.Steps[len(m.Steps)-1]
	return last.Action + fmt.Sprint(last.Data)
}

func planningAction(name string, kv ...any) ActionMessage {
	data := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		switch x := v.(type) { // normalize like decoded JSON
		case []string:
			list := make([]any, len(x))
			for j := range x {
				list[j] = x[j]
			}
			v = list
		case int:
			v = float64(x)
		case map[string]int:
			m := map[string]any{}
			for k, n := range x {
				m[k] = float64(n)
			}
			v = m
		}
		data[kv[i].(string)] = v
	}
	return ActionMessage{Action: name, Data: data}
}

func planningSpot(col, row int) string {
	return fmt.Sprintf("%d列%d排（%s%s）", col+1, row+1, []string{"前排", "中排", "后排"}[row], []string{"左", "中", "右"}[col])
}

// planningFoeSpot leaves out left and right: the page mirrors the other board.
func planningFoeSpot(col, row int) string {
	return fmt.Sprintf("%d列%d排（%s）", col+1, row+1, []string{"前排", "中排", "后排"}[row])
}

func planningSum(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += max(v, 0)
	}
	return n
}

func (e *Engine) planningCanAttack(ps *PlayerState, card *CardInstance) bool {
	if effectiveCurrentAttack(card) <= 0 || !e.canConsumeCard(card) || e.actionRestricted(RuleAttack, card) {
		return false
	}
	return isEquipmentCard(card.Card) || card.Position != nil && (card.Position.Row == ps.GetFrontRow() || cardCanAttackFromNonFront(card))
}

type planningSource struct {
	card    *CardInstance
	gain    map[string]int
	limited bool
	penalty float64
}

func (e *Engine) planningSources(ps *PlayerState, cost map[string]int, skip ...*CardInstance) []planningSource {
	var out []planningSource
	for _, card := range e.getAllFieldCards(ps) {
		if card.Card.IsSkill() || slices.Contains(skip, card) || !e.canConsumeCard(card) {
			continue
		}
		gain := e.effectiveElementsGain(card)
		if planningSum(gain) == 0 {
			continue
		}
		s := planningSource{card: card, gain: gain}
		if e.openingHeroConsumeLimited(ps.PlayerID, card) && planningSum(gain) > 1 {
			limit, chosen := (planningSum(gain)+1)/2, map[string]int{}
			for _, wanted := range []bool{true, false} {
				for elem, n := range gain {
					take := min(limit, n-chosen[elem])
					if wanted {
						take = min(take, cost[elem]-ps.Elements[elem])
					}
					if take > 0 {
						chosen[elem] += take
						limit -= take
					}
				}
			}
			s.gain, s.limited = chosen, true
		}
		if e.planningCanAttack(ps, card) {
			s.penalty += 20
		}
		if cardHasActivePerTurn(card) && abilityRequiresTap(card, TriggerPerTurn) && card.UsedThisTurn < perTurnLimit(card) {
			s.penalty += 4
		}
		out = append(out, s)
	}
	return out
}

func (e *Engine) planningPayable(ps *PlayerState, cost map[string]int, sources []planningSource) bool {
	available, strict := cloneElements(ps.Elements), ps.StrictArcane
	for _, s := range sources {
		for elem, n := range s.gain {
			if elem == "无" && providesStrictArcaneOnly(s.card) {
				strict += n
			} else {
				available[elem] += n
			}
		}
	}
	_, _, ok := e.calculatePaymentPlanFromAvailable(ps, available, strict, cost, e.playerHasLightWildcard(ps))
	return ok
}

// planningPick chooses few, cheap sources that cover cost.
func (e *Engine) planningPick(ps *PlayerState, cost map[string]int, sources []planningSource) ([]planningSource, bool) {
	if e.planningPayable(ps, cost, nil) {
		return nil, true
	}
	if !e.planningPayable(ps, cost, sources) {
		return nil, false
	}
	useful := func(s planningSource) int {
		n := 0
		for elem, v := range s.gain {
			if cost[elem] > 0 || elem == "无" {
				n += v
			}
		}
		return n
	}
	sort.SliceStable(sources, func(i, j int) bool {
		a, b := sources[i], sources[j]
		if a.penalty != b.penalty {
			return a.penalty < b.penalty
		}
		if x, y := useful(a), useful(b); (x > 0) != (y > 0) {
			return x > 0
		}
		return planningSum(a.gain) < planningSum(b.gain)
	})
	var chosen []planningSource
	for _, s := range sources {
		chosen = append(chosen, s)
		if e.planningPayable(ps, cost, chosen) {
			break
		}
	}
	for i := len(chosen) - 2; i >= 0; i-- {
		without := append(append([]planningSource{}, chosen[:i]...), chosen[i+1:]...)
		if e.planningPayable(ps, cost, without) {
			chosen = without
		}
	}
	return chosen, true
}

func (e *Engine) planningFund(ps *PlayerState, cost map[string]int, skip ...*CardInstance) ([]ActionMessage, bool) {
	picked, ok := e.planningPick(ps, cost, e.planningSources(ps, cost, skip...))
	if !ok {
		return nil, false
	}
	var steps []ActionMessage
	for _, s := range picked {
		if s.limited {
			steps = append(steps, planningAction("consume", "instance_id", s.card.InstanceID, "gain", s.gain))
		} else {
			steps = append(steps, planningAction("consume", "instance_id", s.card.InstanceID))
		}
	}
	return steps, true
}

// planningMaxDefense is the most defense power a player can publicly assemble,
// overexerting everything that is still upright.
func (e *Engine) planningMaxDefense(player int) int {
	ps := e.State.Players[player]
	var payers []*CardInstance
	for _, c := range e.getAllFieldCards(ps) {
		if e.canConsumeCard(c) && !c.Card.IsSkill() && !c.IsSetCounter {
			payers = append(payers, c)
		}
	}
	budget, strict := e.availableElementsWithOverexert(ps, payers), e.availableStrictArcaneWithOverexert(ps, payers)
	best := 0
	light := e.playerHasLightWildcard(ps)
	for _, option := range e.planningDefenses(player, nil) {
		if option.power > best {
			if _, _, ok := e.calculatePaymentPlanFromAvailable(ps, budget, strict, option.cost, light); ok {
				best = option.power
			}
		}
	}
	return best
}

type planningDefense struct {
	main   *CardInstance
	boosts []*CardInstance
	cost   map[string]int
	power  int
	spare  int // power of the weakest boosting skill: more than this above the need is a skill wasted
}

// cards names what a defence spends, whichever of it is the main one.
func (d planningDefense) cards() string {
	ids := append(planningIDs(d.boosts), d.main.InstanceID)
	sort.Strings(ids)
	return strings.Join(ids, " ")
}

// planningGuardEffect is above zero for a card that does something when it was
// the main defence and held; as a booster it does not.
var planningGuardEffect = map[string]int{
	"2121109": 3, // 唤灵术卷轴 烈焰犬
	"3121013": 2, // 烈焰反噬
	"3121101": 1, // 唤灵术 火蛇
	"3121102": 1, // 雄狮之守护
	"3201001": 1, // 百川归海
	"3221014": 1, // 坚冰领域
	"3221102": 1, // 唤灵术 蛟龙
	"3221103": 1, // 水镜壁
	"3321104": 1, // 收势
	"3621014": 1, // 业障
}

// planningDefenses enumerates main+boost combinations. extra may add hand scrolls.
func (e *Engine) planningDefenses(player int, extra []*CardInstance) []planningDefense {
	ps := e.State.Players[player]
	var mains, boosts []*CardInstance
	valid := func(card *CardInstance, purpose skillPurpose, scroll bool) bool {
		if scroll {
			return e.validateHandSpellScrollForPurpose(card, purpose) == nil
		}
		return e.validateSkillForPurpose(card, purpose) == nil
	}
	scan := func(card *CardInstance, scroll bool) {
		if card == nil || card.Card == nil || !isCombatSpellCard(card.Card) || scroll && !isSpellScrollCard(card.Card) {
			return
		}
		if valid(card, skillPurposeDefend, scroll) {
			mains = append(mains, card)
		}
		if valid(card, skillPurposeDefenseBoost, scroll) {
			boosts = append(boosts, card)
		}
	}
	for _, card := range e.ruleSources(ps) {
		if card.Card.IsSkill() {
			scan(card, false)
		}
	}
	for _, card := range extra {
		scan(card, true)
	}
	costOf := func(card *CardInstance, purpose skillPurpose) map[string]int {
		if isSpellScrollCard(card.Card) {
			return e.effectiveCardPlayCost(ps, card)
		}
		return e.effectiveSkillUseCostForPurpose(ps, card, purpose)
	}
	powerOf := func(card, main *CardInstance, purpose skillPurpose) int {
		return e.effectiveSkillPowerForPurposeWithData(player, card, main, purpose, map[string]any{"stat": "power"})
	}
	var out []planningDefense
	for _, main := range mains {
		type boost struct {
			card  *CardInstance
			cost  map[string]int
			power int
		}
		var usable []boost
		for _, b := range boosts {
			if b != main && canBoostMainSpells(b.Card, skillPurposeDefenseBoost, []*CardInstance{main}) {
				usable = append(usable, boost{b, costOf(b, skillPurposeDefenseBoost), powerOf(b, main, skillPurposeDefenseBoost)})
			}
		}
		sort.SliceStable(usable, func(i, j int) bool { return usable[i].power > usable[j].power })
		usable = usable[:min(len(usable), 6)]
		baseCost, basePower := costOf(main, skillPurposeDefend), powerOf(main, main, skillPurposeDefend)
		for mask := 0; mask < 1<<len(usable); mask++ {
			d := planningDefense{main: main, cost: baseCost, power: basePower}
			for i, b := range usable {
				if mask&(1<<i) != 0 {
					d.boosts = append(d.boosts, b.card)
					d.cost = mergeElementCosts(d.cost, b.cost)
					d.power += b.power
					if !isSpellScrollCard(b.card.Card) && (d.spare == 0 || b.power < d.spare) {
						d.spare = b.power
					}
				}
			}
			out = append(out, d)
		}
	}
	return out
}

func planningNames(list []*CardInstance) string {
	names := make([]string, len(list))
	for i, c := range list {
		names[i] = "【" + c.Card.Name + "】"
	}
	return strings.Join(names, "")
}

func planningIDs(list []*CardInstance) []string {
	ids := make([]string, len(list))
	for i, c := range list {
		ids[i] = c.InstanceID
	}
	return ids
}

func (e *Engine) planningDefendMoves(player, limit int) []PlanningMove {
	ps, spell := e.State.Players[player], e.State.PendingSpell
	out := []PlanningMove{{Steps: []ActionMessage{planningAction("no_defend")}, Text: "不防御，硬吃这次攻击", Kind: "no_defend"}}
	if spell == nil {
		return out
	}
	required := e.requiredDefensePowerForSpell(spell.Skill, spell.TotalPower)
	type option struct {
		move  PlanningMove
		price int
	}
	var options []option
	all := e.planningDefenses(player, ps.Hand)
	front := map[string]int{} // the best effect a main defence has with these cards
	for _, d := range all {
		if d.power >= required {
			front[d.cards()] = max(front[d.cards()], planningGuardEffect[d.main.Card.Number])
		}
	}
	for _, d := range all {
		if d.power < required || d.spare > 0 && d.power-d.spare >= required || planningGuardEffect[d.main.Card.Number] < front[d.cards()] {
			continue
		}
		var sources []planningSource
		for _, card := range e.getAllFieldCards(ps) {
			if !card.Card.IsSkill() && !card.IsSetCounter && e.canConsumeCard(card) && planningSum(e.effectiveElementsGain(card)) > 0 {
				s := planningSource{card: card, gain: e.effectiveElementsGain(card)}
				if effectiveCurrentAttack(card) > 0 {
					s.penalty = 1
				}
				sources = append(sources, s)
			}
		}
		picked, ok := e.planningPick(ps, d.cost, sources)
		if !ok {
			continue
		}
		var payers []*CardInstance
		price := 2 + 3*len(d.boosts)
		for _, s := range picked {
			payers = append(payers, s.card)
			price += 2 * planningSum(s.gain)
		}
		skills, scrolls := []string{d.main.InstanceID}, []string{}
		if isSpellScrollCard(d.main.Card) {
			skills, scrolls = scrolls, skills
			price += 3
		}
		text := fmt.Sprintf("用【%s】防御", d.main.Card.Name)
		if len(d.boosts) > 0 {
			text += "，加" + planningNames(d.boosts) + "强化"
		}
		text += fmt.Sprintf("（防御威力 %d ≥ %d）", d.power, required)
		if len(payers) > 0 {
			text += "，透支" + planningNames(payers) + "付费"
		}
		options = append(options, option{PlanningMove{Steps: []ActionMessage{planningAction("defend", "skill_ids", skills, "scroll_ids", scrolls,
			"boost_ids", planningIDs(d.boosts), "overexert_ids", planningIDs(payers))}, Text: text, Kind: "defend", Card: d.main.InstanceID}, price})
	}
	sort.SliceStable(options, func(i, j int) bool { return options[i].price < options[j].price })
	for _, o := range options[:min(limit, len(options))] {
		out = append(out, o.move)
	}
	if !spellSuppressesOpponentResponses(spell.Skill) {
		for _, card := range e.ruleSources(ps) {
			if cardHasActiveSpellReaction(card) && e.validateSkillForPurpose(card, skillPurposeReaction) == nil {
				out = append(out, PlanningMove{Steps: []ActionMessage{planningAction("react_spell", "instance_id", card.InstanceID, "overexert_ids", []string{})},
					Text: fmt.Sprintf("用【%s】反制", card.Card.Name), Kind: "react", Card: card.InstanceID})
			}
		}
	}
	return out
}

func (e *Engine) planningPositions(ps *PlayerState, card *CardInstance) []Position {
	var free [3][]Position
	for _, col := range []int{1, 0, 2} {
		for row := 0; row < 3; row++ {
			if ps.Units[col][row] == nil {
				free[row] = append(free[row], Position{Col: col, Row: row})
			}
		}
	}
	order := []int{2, 1, 0}
	if card.Card.Attack > 0 || cardHasTaunt(card) {
		order = []int{0, 2, 1}
	}
	var out []Position
	for _, row := range order {
		if len(free[row]) > 0 {
			out = append(out, free[row][0])
		}
	}
	return out
}

// PlanningMoves lists plays for the player who currently has to decide.
func (e *Engine) PlanningMoves(player int) []PlanningMove {
	switch e.State.Phase {
	case PhaseDefenseWindow:
		return e.planningDefendMoves(player, 8)
	case PhaseWaitingAction:
		return e.planningChoices(player)
	case PhaseMain:
		return e.planningMainMoves(player)
	}
	return nil
}

func (e *Engine) planningMainMoves(player int) []PlanningMove {
	targets, spots := 5, 3
	ps, enemyID := e.State.Players[player], e.opponentID(player)
	enemy := e.State.Players[enemyID]
	var out []PlanningMove
	add := func(card *CardInstance, kind, text string, cost map[string]int, action ActionMessage, skip ...*CardInstance) {
		if fund, ok := e.planningFund(ps, cost, skip...); ok {
			out = append(out, PlanningMove{Steps: append(fund, action), Text: text, Kind: kind, Card: card.InstanceID})
		}
	}
	defense := -1
	enemyDefense := func() int {
		if defense < 0 {
			defense = e.planningMaxDefense(enemyID)
		}
		return defense
	}
	for _, card := range e.getAllFieldCards(ps) {
		if e.planningCanAttack(ps, card) {
			cost, equip := e.effectiveAttackCost(ps, card), isEquipmentCard(card.Card)
			for row := 0; row < 3; row++ {
				for col := 0; col < 3; col++ {
					if target := enemy.Units[col][row]; target != nil && e.isInDirectAttackRangeOn(player, enemyID, card, equip, col, row) {
						add(card, "attack", fmt.Sprintf("【%s】直接攻击%s的【%s】（%d 伤害）", card.Card.Name, planningFoeSpot(col, row), target.Card.Name, effectiveCurrentAttack(card)),
							cost, planningAction("attack", "attacker_id", card.InstanceID, "target_col", col, "target_row", row), card)
					}
				}
			}
		}
	}
	for _, card := range e.ruleSources(ps) {
		if e.hasEffectiveStatus(card, StatusPetrify) {
			continue
		}
		for _, kind := range []struct {
			name, label string
			trigger     EffectTrigger
			ready       bool
		}{
			{"per_turn", "回合技", TriggerPerTurn, cardHasActivePerTurn(card) && (cardHasRepeatableActiveAbility(card) || card.UsedThisTurn < perTurnLimit(card))},
			{"ultimate", "绝技", TriggerUltimate, cardHasActiveUltimate(card) && !card.UltimateUsed},
		} {
			if !kind.ready || e.validateAbility(card, kind.trigger) != nil {
				continue
			}
			var cost map[string]int
			if b, ok := cardBehavior(card).(AbilityElementCostBehavior); ok {
				cost = b.AbilityElementCost(kind.trigger)
			}
			var skip []*CardInstance
			if abilityRequiresTap(card, kind.trigger) {
				skip = append(skip, card)
			}
			add(card, "ability", fmt.Sprintf("发动【%s】的%s", card.Card.Name, kind.label), cost,
				planningAction("use_ability", "instance_id", card.InstanceID, "ability_type", kind.name), skip...)
		}
	}
	// Spells, from skill slots, bound skills and scrolls in hand.
	var boosters []*CardInstance
	for _, card := range e.ruleSources(ps) {
		if card.Card.IsSkill() && isCombatSpellCard(card.Card) && e.validateSkillForPurpose(card, skillPurposeAttackBoost) == nil {
			boosters = append(boosters, card)
		}
	}
	cast := func(card *CardInstance, cost map[string]int) {
		name := "释放"
		if !skillNeedsTargetInstance(card) {
			add(card, "spell", fmt.Sprintf("%s【%s】", name, card.Card.Name), cost, planningAction("cast_spell", "instance_id", card.InstanceID, "target_type", "none"))
			return
		}
		type choice struct {
			t     DecisionTarget
			owner int
			value float64
		}
		var choices []choice
		collect := func(owner int, sign float64) {
			for _, t := range e.decisionSpellTargets(ps, card, owner, cost, false) {
				value := 0.0
				for _, hit := range t.Impacts {
					unit := e.findFieldCardByInstance(e.State.Players[owner], hit.InstanceID)
					if unit == nil {
						continue
					}
					v := float64(min(hit.Damage+hit.EffectDamage, max(unit.CurrentLife, 1)))*2 + float64(hit.Burn+hit.Stun+hit.Freeze+hit.Petrify)*1.5
					if hit.Damage >= unit.CurrentLife {
						v += 4 + float64(planningSum(e.effectiveElementsGain(unit)))*2
					}
					if unit.Card.IsHero() {
						v = v*1.6 + 1
						if hit.Damage >= unit.CurrentLife {
							v += 1000
						}
					}
					value += v
				}
				choices = append(choices, choice{t, owner, sign * value})
			}
		}
		collect(enemyID, 1)
		if b, ok := behaviorForNumber(card.Card.Number).(FriendlySpellTargetBehavior); ok && b.HasActiveFriendlySpellTarget(card) && b.AllowsFriendlySpellTarget() {
			collect(player, 0)
		}
		sort.SliceStable(choices, func(i, j int) bool { return choices[i].value > choices[j].value })
		for _, c := range choices[:min(targets, len(choices))] {
			t := c.t
			spot := func(col, row int) string {
				where := planningFoeSpot(col, row)
				if c.owner == player {
					where = "己方" + planningSpot(col, row)
				}
				if unit := e.State.Players[c.owner].Units[col][row]; unit != nil {
					where += "的【" + unit.Card.Name + "】"
				}
				return where
			}
			where := spot(t.Position.Col, t.Position.Row)
			if t.ExtraTarget != nil {
				where += "和" + spot(t.ExtraTarget.Col, t.ExtraTarget.Row)
			}
			build := func(boosts []*CardInstance, cost map[string]int, power int) {
				kv := []any{"instance_id", card.InstanceID, "target_type", "unit", "target_col", t.Position.Col, "target_row", t.Position.Row, "boost_ids", planningIDs(boosts)}
				if c.owner == player {
					kv = append(kv, "target_owner", player)
				}
				if t.Area != "" {
					kv = append(kv, "area", string(t.Area))
				}
				if t.AreaOrigin != nil {
					kv = append(kv, "area_col", t.AreaOrigin.Col, "area_row", t.AreaOrigin.Row)
				}
				if t.ExtraTarget != nil {
					kv = append(kv, "extra_target_col", t.ExtraTarget.Col, "extra_target_row", t.ExtraTarget.Row)
				}
				soak := ""
				if shield := e.State.Players[1-player].Shield; c.owner != player && len(e.State.Players) == 2 && shield > 0 && t.Damage > 0 {
					soak = fmt.Sprintf("，护盾吸收 %d", min(shield, t.Damage))
				}
				text := fmt.Sprintf("用【%s】打%s（%d 伤害%s，威力 %d", card.Card.Name, where, t.Damage, soak, power)
				if len(boosts) > 0 {
					text += "，含" + planningNames(boosts) + "强化"
				}
				add(card, "spell", text+"）", cost, planningAction("cast_spell", kv...))
			}
			build(nil, t.Cost, t.Power)
			if c.owner == player || !isCombatSpellCard(card.Card) || t.Power > enemyDefense() {
				continue
			}
			type boost struct {
				card  *CardInstance
				power int
				cost  map[string]int
			}
			var usable []boost
			for _, b := range boosters {
				if b != card && canBoostMainSpells(b.Card, skillPurposeAttackBoost, []*CardInstance{card}) {
					usable = append(usable, boost{b, e.effectiveSkillPowerForPurposeWithData(player, b, card, skillPurposeAttackBoost, map[string]any{"stat": "power"}),
						e.effectiveSkillUseCostForPurpose(ps, b, skillPurposeAttackBoost)})
				}
			}
			sort.SliceStable(usable, func(i, j int) bool {
				return float64(usable[i].power)/float64(1+planningSum(usable[i].cost)) > float64(usable[j].power)/float64(1+planningSum(usable[j].cost))
			})
			power, total := t.Power, t.Cost
			var chosen []*CardInstance
			sources := e.planningSources(ps, total)
			for _, b := range usable {
				next := mergeElementCosts(total, b.cost)
				if b.power <= 0 || !e.planningPayable(ps, next, sources) {
					continue
				}
				chosen, power, total = append(chosen, b.card), power+b.power, next
				if power > enemyDefense() {
					break
				}
			}
			if len(chosen) > 0 {
				build(chosen, total, power)
			}
		}
	}
	for _, card := range e.ruleSources(ps) {
		if card.Card.IsSkill() && e.validateSkillForPurpose(card, skillPurposeAttack) == nil {
			cast(card, e.effectiveSkillUseCostForPurpose(ps, card, skillPurposeAttack))
		}
	}
	seen := map[string]bool{}
	for _, card := range ps.Hand {
		key := card.Card.Number + fmt.Sprint(card.CurrentLife, card.AttackBonus, card.Statuses)
		if seen[key] {
			continue
		}
		seen[key] = true
		cost := e.effectiveCardPlayCost(ps, card)
		if !e.planningPayable(ps, cost, e.planningSources(ps, cost)) {
			continue
		}
		switch {
		case card.Card.IsCompanion():
			if e.actionRestricted(RuleSummon, nil) {
				continue
			}
			var devour []*CardInstance
			requirement, cardsNeeded := summonDevourRequirement(card), summonDevourCardRequirement(card)
			if len(requirement) > 0 || cardsNeeded.Count > 0 {
				devour = e.planningDevour(ps, card, requirement, cardsNeeded)
				if devour == nil {
					continue
				}
			}
			positions := e.planningPositions(ps, card)
			for _, pos := range positions[:min(spots, len(positions))] {
				kv := []any{"instance_id", card.InstanceID, "col", pos.Col, "row", pos.Row}
				text := fmt.Sprintf("召唤【%s】到%s", card.Card.Name, planningSpot(pos.Col, pos.Row))
				if len(devour) > 0 {
					kv = append(kv, "devour_ids", planningIDs(devour))
					text = "吞噬" + planningNames(devour) + "，" + text
					if ps.Units[pos.Col][pos.Row] != nil {
						text += "，放在它腾出的位置"
					}
				}
				add(card, "summon", text, cost, planningAction("summon", kv...))
			}
		case isSpellScrollCard(card.Card) && spellScrollUsesGenericCast(card.Card):
			if e.validateSpellSupport(player, card) == nil && !e.actionRestricted(RuleUseItem, nil) {
				cast(card, cost)
			}
		case cards.IsTerrain(card.Card.Number):
			for i, pos := range e.terrainPlacementPositions(ps) {
				if i < 4 {
					add(card, "terrain", fmt.Sprintf("在%s放置地形【%s】", planningSpot(pos.Col, pos.Row), card.Card.Name), cost,
						planningAction("place_terrain", "instance_id", card.InstanceID, "col", pos.Col, "row", pos.Row))
				}
			}
		case isEquipmentCard(card.Card) || isCounterTrapCard(card.Card.Number):
			action, verb := "equip", "装备"
			if isCounterTrapCard(card.Card.Number) {
				action, verb = "use_item", "盖放"
			}
			if _, _, err := prepareEquipmentPlacement(ps, card, ""); err == nil {
				add(card, "equip", verb+"【"+card.Card.Name+"】", cost, planningAction(action, "instance_id", card.InstanceID))
			} else {
				for _, old := range ps.Equipment {
					if old == nil {
						continue
					}
					if _, _, err := prepareEquipmentPlacement(ps, card, old.InstanceID); err == nil {
						add(card, "equip", fmt.Sprintf("%s【%s】，替换【%s】", verb, card.Card.Name, old.Card.Name), cost,
							planningAction(action, "instance_id", card.InstanceID, "replace_id", old.InstanceID))
					}
				}
			}
		case card.Card.IsItem():
			if !e.actionRestricted(RuleUseItem, nil) && e.validateConsumableItemUse(player, card) == nil {
				add(card, "item", "使用道具【"+card.Card.Name+"】", cost, planningAction("use_item", "instance_id", card.InstanceID))
			}
		}
	}
	for _, card := range ps.SkillPool {
		if e.validateSkillLearnPermissionModifiers(player, card) != nil {
			continue
		}
		costs, _ := e.prepareSkillLearnCost(ps, card)
		if len(costs) == 0 {
			continue
		}
		cost := costs.choose(e, ps, card, paymentPurposeLearn, ActionMessage{})
		if !e.planningPayable(ps, cost, e.planningSources(ps, cost)) {
			continue
		}
		free := false
		var worst *CardInstance
		for i := 0; i < skillSlotCapacity(ps); i++ {
			if !skillAllowedInSlot(ps, card, i) {
				continue
			}
			if old := ps.Skills[i]; old == nil {
				free = true
			} else if cardCanBeReplaced(old) && (worst == nil || planningSkillValue(old.Card.Power, old.Card.Attack, planningSum(old.Card.ElementsCost)) < planningSkillValue(worst.Card.Power, worst.Card.Attack, planningSum(worst.Card.ElementsCost))) {
				worst = old
			}
		}
		if free {
			add(card, "learn", "学习技能【"+card.Card.Name+"】", cost, planningAction("learn_skill", "instance_id", card.InstanceID))
		} else if worst != nil {
			add(card, "learn", fmt.Sprintf("学习技能【%s】，替换【%s】", card.Card.Name, worst.Card.Name), cost,
				planningAction("learn_skill", "instance_id", card.InstanceID, "replace_id", worst.InstanceID))
		}
	}
	return append(out, PlanningMove{Steps: []ActionMessage{planningAction("end_turn")}, Text: "结束回合", Kind: "end_turn"})
}

func (e *Engine) planningDevour(ps *PlayerState, card *CardInstance, requirement map[string]int, needed DevourCardRequirement) []*CardInstance {
	var candidates []*CardInstance
	for _, c := range e.getAllFieldCards(ps) {
		if _, ok := e.devourContribution(c, card, requirement, needed); ok && !c.Card.IsHero() {
			candidates = append(candidates, c)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return e.planningUnitValue(candidates[i]) < e.planningUnitValue(candidates[j]) })
	for n := 1; n <= len(candidates); n++ {
		if _, err := e.prepareSummonDevour(ps.PlayerID, card, planningAction("summon", "devour_ids", planningIDs(candidates[:n]))); err == nil {
			return candidates[:n]
		}
	}
	return nil
}

// planningChoices offers a bounded set of answers to an open effect choice.
func (e *Engine) planningChoices(player int) []PlanningMove {
	pa := e.State.PendingAction
	if pa == nil || pa.PlayerID != player {
		return nil
	}
	var ids []string
	names := map[string]string{}
	seen := map[string]bool{}
	for _, c := range pa.Candidates {
		id, _ := c["instance_id"].(string)
		if id == "" || c["can_select"] == false {
			continue
		}
		name, _ := c["name"].(string)
		if name == "" {
			name, _ = c["label"].(string)
		}
		if name == "" {
			name = id
		}
		names[id] = name
		key := fmt.Sprint(name, c["side"], c["zone"], c["position"], c["number"], c["current_life"])
		if pa.MaxSelect <= 1 && seen[key] {
			continue
		}
		seen[key] = true
		ids = append(ids, id)
	}
	ui, _ := pendingActionUI(pa)["kind"].(string)
	var out []PlanningMove
	offer := func(selected []string) {
		kv := []any{"selected", selected, "decision_id", int(pa.DecisionID)}
		switch ui {
		case "reorder":
			kv = append(kv, "top_order", selected, "bottom_order", []string{})
		case "allocation":
			if len(selected) > 0 {
				amounts, left := map[string]int{}, pa.AllocationTotal
				for i, id := range selected {
					n := 1
					if i == len(selected)-1 {
						n = left
					}
					amounts[id], left = n, left-n
				}
				kv = append(kv, "allocations", amounts)
			}
		}
		if len(selected) > 0 && planningSum(pa.Cost) > 0 {
			ps := e.State.Players[player]
			if !e.canPayCost(ps, pa.Cost) {
				if !pa.CanOverexert {
					return
				}
				picked, ok := e.planningPick(ps, pa.Cost, e.planningSources(ps, pa.Cost))
				if !ok {
					return
				}
				var payers []*CardInstance
				for _, s := range picked {
					payers = append(payers, s.card)
				}
				kv = append(kv, "overexert_ids", planningIDs(payers))
			}
		}
		text := "选择："
		if len(selected) == 0 {
			text = "不选择 / 放弃这个效果"
		}
		for i, id := range selected {
			if i > 0 {
				text += "、"
			}
			text += names[id]
		}
		out = append(out, PlanningMove{Steps: []ActionMessage{planningAction("resolve_action", kv...)}, Text: text, Kind: "choice"})
	}
	if pa.Type == "trigger_order" || ui == "reorder" && pa.MinSelect == 0 {
		if pa.Type == "trigger_order" {
			offer(ids)
			return out
		}
		data := planningAction("resolve_action", "selected", []string{}, "top_order", ids, "bottom_order", []string{}, "decision_id", int(pa.DecisionID))
		return []PlanningMove{{Steps: []ActionMessage{data}, Text: "保持原顺序", Kind: "choice"}}
	}
	if pa.MinSelect == 0 {
		offer([]string{})
	}
	if pa.MinSelect <= 1 && pa.MaxSelect >= 1 {
		for _, id := range ids[:min(len(ids), 9)] {
			offer([]string{id})
		}
	}
	if pa.MaxSelect > 1 {
		for _, n := range []int{pa.MinSelect, pa.MaxSelect} {
			n = min(n, len(ids))
			if n < 2 {
				continue
			}
			for start := 0; start < min(len(ids), 6); start++ {
				group := make([]string, 0, n)
				for i := 0; i < n; i++ {
					group = append(group, ids[(start+i)%len(ids)])
				}
				offer(group)
				if n == len(ids) {
					break
				}
			}
		}
	}
	return out
}

func planningSkillValue(power, attack, cost int) float64 {
	return 2 + 1.1*float64(max(power, 0)) + 1.8*float64(max(attack, 0)) + 0.9*float64(cost)
}

func (e *Engine) planningUnitValue(c *CardInstance) float64 {
	v := 2 + 3.2*float64(planningSum(e.effectiveElementsGain(c))) + 0.9*float64(min(max(c.CurrentLife, 0), 6)) + 1.8*float64(effectiveCurrentAttack(c))
	if cardHasActivePerTurn(c) || cardHasActivePrayer(c) {
		v += 2
	}
	if cardHasActiveUltimate(c) && !c.UltimateUsed {
		v++
	}
	for _, s := range []string{StatusFreeze, StatusStun, StatusPetrify} {
		if c.Statuses[s] > 0 && e.hasEffectiveStatus(c, s) {
			v *= 0.7
		}
	}
	return v - 1.2*float64(min(c.Statuses[StatusBurn], max(c.CurrentLife, 0)))
}
