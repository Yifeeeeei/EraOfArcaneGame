package game

import (
	"eraofarcane/model"
	"fmt"
)

type Card3411102BloodSandArray struct{ AlwaysActive }

func (Card3411102BloodSandArray) ID() string   { return "3411102" }
func (Card3411102BloodSandArray) Name() string { return "蔽天阵 血沙" }

func (Card3411102BloodSandArray) ModifySelfCardPlayCost(ctx *EffectContext, cost map[string]int) {
	if ctx.Engine.State.Players[ctx.PlayerID].botEnhancement == BotCorrosion {
		reduceCost(cost, model.ElementEarth, 1)
		reduceCost(cost, model.ElementShadow, 1)
	}
}

const bloodSandArrayMarkerStatus = "蔽天阵 血沙标记物"

type bloodSandPayment struct {
	card    *CardInstance
	element string
}

func bloodSandPayments(e *Engine, playerID int) []bloodSandPayment {
	var payments []bloodSandPayment
	for _, card := range e.getAllFieldCards(e.State.Players[playerID]) {
		if card.IsSetCounter {
			continue
		}
		for _, element := range model.AllElements {
			if reducibleElementLoad(card, element) > 0 {
				payments = append(payments, bloodSandPayment{card, element})
			}
		}
		if card.Position != nil && card.CurrentLife > 0 {
			payments = append(payments, bloodSandPayment{card, ""})
		}
	}
	return payments
}

func (Card3411102BloodSandArray) MatchesTurnStartFor(ctx *EffectContext, playerID int) bool {
	return len(bloodSandPayments(ctx.Engine, playerID)) != 0
}

func (Card3411102BloodSandArray) OnTurnStartFor(ctx *EffectContext, playerID int) {
	e := ctx.Engine
	var candidates []map[string]any
	payments := make(map[string]bloodSandPayment)
	for _, payment := range bloodSandPayments(e, playerID) {
		card := payment.card
		zone := "unit"
		if card.Position == nil {
			zone = "equipment"
			if card.Card.IsSkill() {
				zone = "skill"
			}
		}
		label := "支付1点生命"
		if payment.element != "" {
			label = "支付1点" + payment.element + "负载"
		}
		id := fmt.Sprintf("%s:%s", card.InstanceID, payment.element)
		candidate := candidateInfo(card, zone, "own")
		candidate["instance_id"] = id
		candidate["source_instance_id"] = card.InstanceID
		candidate["load_element"] = payment.element
		candidate["name"] = fmt.Sprintf("%s：%s", card.Card.Name, label)
		candidates = append(candidates, candidate)
		payments[id] = payment
	}
	if len(candidates) == 0 {
		return
	}
	e.SetPendingActionWithError(playerID, "blood_sand_array_payment", "蔽天阵 血沙:支付场上的1点负载或生命", candidates, 1, 1, nil, false,
		func(selected []string, _ map[string]any) error {
			p := payments[firstSelected(selected)]
			if p.card == nil || !e.cardStillOnField(p.card) {
				return fmt.Errorf("选择的支付卡牌已离场")
			}
			if p.element != "" {
				if e.reduceCardElementLoadWithTriggers(playerID, p.card, p.element, 1, ctx.Source) != 1 {
					return fmt.Errorf("选择的负载已不可用")
				}
			} else {
				if p.card.CurrentLife <= 0 {
					return fmt.Errorf("选择的卡牌没有可支付的生命")
				}
				e.loseLifeFromEffect(p.card, 1)
				if p.card.CurrentLife == 0 {
					e.queueDeathWithData(p.card, playerID, map[string]any{"death_cause": "life_payment"})
				}
			}
			e.runResolution("blood sand payment", e.settleTurnDeaths)
			return nil
		})
}

func (Card3411102BloodSandArray) OnLoadLoss(ctx *EffectContext) error {
	// The field observer receives the affected card as its target. The
	// affected card also receives its own trigger, with the effect as target.
	if affected, _ := ctx.ExtraData["load_loss_target"].(*CardInstance); affected != nil && (ctx.Target == affected || ctx.Source == affected) {
		ctx.Source.Statuses[bloodSandArrayMarkerStatus] += intFromData(ctx.ExtraData, "amount", 0)
	}
	return nil
}

func (Card3411102BloodSandArray) OnDirectLifeLoss(ctx *EffectContext, lost int) error {
	ctx.Source.Statuses[bloodSandArrayMarkerStatus] += lost
	return nil
}

func (Card3411102BloodSandArray) MatchesDamage(_ *EffectContext, event DamageEvent) bool {
	return event.LifeLost > 0 && event.IsEffect()
}

func (Card3411102BloodSandArray) DamageScope() DamageScope { return DamageAny }

func (array Card3411102BloodSandArray) OnDamaged(ctx *EffectContext, event DamageEvent) error {
	if array.MatchesDamage(ctx, event) {
		ctx.Source.Statuses[bloodSandArrayMarkerStatus] += event.LifeLost
	}
	return nil
}

func (Card3411102BloodSandArray) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	stats.PowerBonus += ctx.Source.Statuses[bloodSandArrayMarkerStatus]
}

// A declared Blood Sand gains power if its marks change while cast observers
// resolve (e.g. the Devotion Contract payment damages the caster). Preserve
// other contributions and the original allocation of one-use power bonuses.
func (e *Engine) refreshBloodSandCastPower(spell *SpellCast, marks map[*CardInstance]int) bool {
	changed := make(map[string]bool)
	for _, card := range append([]*CardInstance{spell.Skill}, spell.BoostSkills...) {
		if before, ok := marks[card]; ok && card.Statuses[bloodSandArrayMarkerStatus] != before && !spell.dissolvedPower[card.InstanceID] {
			changed[card.InstanceID] = true
		}
	}
	if len(changed) == 0 {
		return false
	}
	targets := append([]SpellTarget{spell.Target}, spell.ExtraTargets...)
	_, revised := e.attackSpellPower(spell.AttackerID, spell.Skill, spell.BoostSkills, spell.attackPowerBonuses, targets...)
	// PowerSources is shared with the earlier declaration event.
	spell.PowerSources = append([]SpellPowerSource(nil), spell.PowerSources...)
	for i, old := range spell.PowerSources {
		if !changed[old.InstanceID] {
			continue
		}
		for _, next := range revised {
			if next.InstanceID == old.InstanceID {
				spell.TotalPower += next.Power - old.Power
				spell.PowerSources[i] = next
				break
			}
		}
	}
	return true
}
