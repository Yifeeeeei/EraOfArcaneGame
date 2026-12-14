package game

import (
	"eraofarcane/model"
	"fmt"
)

func emitBatchEffect(ctx *EffectContext, effect string) {
	if ctx == nil || ctx.Engine == nil {
		return
	}
	ctx.Engine.emit(GameEvent{Type: "effect_trigger", Player: ctx.PlayerID, Data: map[string]any{
		"source": cardToInfo(ctx.Source),
		"effect": effect,
	}})
}

func selectedUnitFromCandidates(e *Engine, selected []string, candidates []map[string]any) *CardInstance {
	if e == nil || len(selected) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		if id, _ := candidate["instance_id"].(string); id != "" {
			allowed[id] = true
		}
	}
	for _, id := range selected {
		if allowed[id] {
			return e.findUnitByInstanceID(id)
		}
	}
	return nil
}

func healUnit(card *CardInstance, amount int) {
	if card == nil || amount <= 0 {
		return
	}
	if room := maxLife(card) - card.CurrentLife; room > 0 {
		card.CurrentLife += min(amount, room)
	}
}

type fullHealthHealBehavior interface {
	LifeGainOnFullHeal(*CardInstance) int
}

func (e *Engine) healUnit(card *CardInstance, amount int, source *CardInstance) int {
	if e == nil || card == nil || amount <= 0 {
		return 0
	}
	if e.adventure != nil {
		// Resolve the printed heal first, including effects for full-health units.
		defer e.pledgeHeal(card)
	}
	before := card.CurrentLife
	// Check the state before the heal. Healing up to full does not qualify.
	if limit := maxLife(card); limit > 0 && before >= limit {
		if b, ok := cardBehavior(card).(fullHealthHealBehavior); ok && !e.hasEffectiveStatus(card, StatusPetrify) {
			return e.gainLife(card, b.LifeGainOnFullHeal(card), source)
		}
		return 0
	}
	healUnit(card, amount)
	healed := card.CurrentLife - before
	if e.adventure != nil && card.OwnerID == 0 && card.Card.IsCompanion() && before > 0 &&
		healed > 0 && card.CurrentLife == maxLife(card) && e.useRelic("bell", "伙伴恢复至满血，抽一张牌") {
		e.drawCards(0, 1)
	}
	return healed
}

func (e *Engine) gainLife(card *CardInstance, amount int, source *CardInstance) int {
	if e == nil || card == nil || amount <= 0 {
		return 0
	}
	before := card.CurrentLife
	card.Statuses["max_life_bonus"] += amount
	card.CurrentLife += amount
	return e.notifyLifeGain(card, source, before)
}

func (e *Engine) notifyLifeGain(card *CardInstance, source *CardInstance, before int) int {
	if e == nil || card == nil || card.OwnerID < 0 || card.OwnerID >= len(e.State.Players) {
		return 0
	}
	gained := card.CurrentLife - before
	if gained <= 0 {
		return 0
	}
	if e.adventure != nil {
		// A printed life bonus also qualifies. spendPledge consumes the
		// once-per-turn trigger before it increases the target's life.
		defer e.pledgeHeal(card)
	}
	data := map[string]any{
		"life_gain_player": card.OwnerID,
		"life_gain_source": source,
		"life_gain_target": card,
		"amount":           gained,
	}
	e.triggerWithFields(TriggerOnLifeGain, card.OwnerID, card, card, data, data)
	return gained
}

func maxLife(card *CardInstance) int {
	if card == nil || card.Card == nil {
		return 0
	}
	return card.Card.Life + card.Statuses["max_life_bonus"]
}

func addGeneratedCardToHand(ctx *EffectContext, cardNumber string) {
	card := getCardDB()[cardNumber]
	if card == nil {
		return
	}
	ctx.Engine.addCardToHand(ctx.PlayerID, ctx.Engine.newCardInstance(card, ctx.PlayerID, ctx.Engine.State.TurnNumber))
	emitBatchEffect(ctx, "add_generated_card_to_hand")
}

func resetInstance(card *CardInstance) {
	if card == nil {
		return
	}
	card.IsHorizontal = false
	card.Statuses[StatusCooldown] = 0
	card.UsedThisTurn = 0
}

func reduceCost(cost map[string]int, elem string, amount int) {
	if amount <= 0 {
		return
	}
	if cost[elem] > 0 {
		cost[elem] -= amount
		if cost[elem] < 0 {
			cost[elem] = 0
		}
	}
}

func reduceGenericCost(cost map[string]int, preferredElem string, amount int) {
	if amount <= 0 {
		return
	}
	if preferredElem != "" && cost[preferredElem] > 0 {
		reduceCost(cost, preferredElem, amount)
		return
	}
	for _, elem := range model.AllElements {
		if cost[elem] > 0 {
			reduceCost(cost, elem, amount)
			return
		}
	}
}

func summonHandCompanionFree(ctx *EffectContext, predicate func(*CardInstance) bool) *CardInstance {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	pos := ps.FindEmptyPosition()
	if pos == nil {
		return nil
	}
	for _, card := range ps.Hand {
		if card == nil || !card.Card.IsCompanion() || (predicate != nil && !predicate(card)) || !ctx.Engine.canEffectEntry(ctx.PlayerID, card, nil, nil) {
			continue
		}
		return summonCardFreeFromHandOrDeckAtPosition(ctx, card.InstanceID, *pos)
	}
	return nil
}

func (e *Engine) totalFieldLoad(ps *PlayerState) int {
	total := 0
	for _, card := range ps.Units {
		for _, unit := range card {
			total += e.totalLoad(unit)
		}
	}
	for _, card := range ps.Equipment {
		total += e.totalLoad(card)
	}
	return total
}

const leviathanCooldownStatus = "leviathan_cooldown"

func inheritLifeSeedBonuses(e *Engine, source *CardInstance, target *CardInstance, playerID int) {
	if source == nil || target == nil {
		return
	}
	if bonusLife := source.CurrentLife - source.Card.Life; bonusLife > 0 {
		target.Statuses["max_life_bonus"] += bonusLife
		target.CurrentLife += bonusLife
	}
	target.CurrentAttack += max(source.CurrentAttack-source.Card.Attack, 0)
	target.PowerBonus += source.PowerBonus
	target.AttackBonus += source.AttackBonus
	for elem, amount := range source.ElementsGainBonus {
		if amount != 0 {
			e.addElementsGainBonus(target, playerID, elem, amount, source)
		}
	}
	if len(source.ElementsGainSet) > 0 {
		target.ElementsGainSet = copyElementCost(source.ElementsGainSet)
	}
	for status, amount := range source.Statuses {
		if amount <= 0 || status == StatusMastery || status == "max_life_bonus" {
			continue
		}
		target.Statuses[status] += amount
	}
}

func summonGreatDruidLifeSeedAtPosition(ctx *EffectContext, pos Position) {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	seedCard := getCardDB()["1401001"]
	if !pos.Valid() || ps.Units[pos.Col][pos.Row] != nil || seedCard == nil || ctx.Target == nil {
		return
	}
	seed := ctx.Engine.newCardInstance(seedCard, ctx.PlayerID, ctx.Engine.State.TurnNumber)
	if bonusLife := ctx.Target.CurrentLife - ctx.Target.Card.Life; bonusLife > 0 {
		seed.Statuses["max_life_bonus"] += bonusLife
		seed.CurrentLife += bonusLife
	}
	for elem, amount := range ctx.Target.ElementsGainBonus {
		ctx.Engine.addElementsGainBonus(seed, ctx.PlayerID, elem, amount, ctx.Source)
	}
	if len(ctx.Target.ElementsGainSet) > 0 {
		seed.ElementsGainSet = copyElementCost(ctx.Target.ElementsGainSet)
	}
	ctx.Engine.commitCompanionEntry(ctx.PlayerID, seed, pos, true, nil)
}

func resolveWhiteRobeSageControl(ctx *EffectContext, target *CardInstance, pos Position, cost map[string]int, data map[string]any) error {
	ps := ctx.Engine.State.Players[ctx.PlayerID]
	if target == nil || target.Position == nil || !target.Position.Valid() || !target.Card.IsCompanion() ||
		!ctx.Engine.isEnemy(ctx.PlayerID, target.OwnerID) || !ctx.Engine.liveSeat(target.OwnerID) {
		return fmt.Errorf("invalid control target")
	}
	op := ctx.Engine.State.Players[target.OwnerID]
	if op.Units[target.Position.Col][target.Position.Row] != target {
		return fmt.Errorf("control target is no longer on the battlefield")
	}
	if !ctx.Engine.isInSpellRangeOn(ctx.PlayerID, target.OwnerID, target.Position.Col, target.Position.Row, cardHasPierce(ctx.Source)) {
		return fmt.Errorf("target out of range")
	}
	if !pos.Valid() || ps.Units[pos.Col][pos.Row] != nil {
		return fmt.Errorf("no empty position")
	}
	if !ctx.Engine.payCostForAction(ps, cost, ActionMessage{Data: data}) {
		return fmt.Errorf("invalid payment")
	}
	op.Units[target.Position.Col][target.Position.Row] = nil
	ctx.Engine.transferCardControl(target, ctx.PlayerID)
	target.Position = &Position{Col: pos.Col, Row: pos.Row}
	ps.Units[pos.Col][pos.Row] = target
	return nil
}

const archmageStaffStoredSkillStatus = "archmage_staff_stored_skill"

const nurEyeFireMark = "nur_eye_fire_mark"

const winterBowWaterMark = "winter_bow_water_mark"

func thunderDrumMarks(source *CardInstance) int {
	if source == nil {
		return 0
	}
	return source.Statuses["雷鼓标记"]
}

func spendThunderDrumMarks(source *CardInstance, amount int) {
	if source == nil || amount <= 0 {
		return
	}
	spend := min(source.Statuses["雷鼓标记"], amount)
	source.Statuses["雷鼓标记"] -= spend
}

const (
	windbreathCompassTemporaryAirStatus = "风息罗盘临时气负载"
)
