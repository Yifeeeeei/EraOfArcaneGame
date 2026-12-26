package game

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
)

// EffectTrigger represents when an effect fires
type EffectTrigger int

const (
	TriggerOnEnter                EffectTrigger = iota // 入场: card enters the field
	TriggerOnGameStart                                 // 游戏开始时: after initial hero enter, before initial draw
	TriggerOnDeath                                     // 遗言: card dies / leaves field to graveyard
	TriggerOnTurnStart                                 // 回合开始: owner's turn starts
	TriggerOnTurnEnd                                   // 回合结束: owner's turn ends
	TriggerOnConsume                                   // 消耗时: card is consumed (横置)
	TriggerOnAttack                                    // 攻击时: unit declares attack
	TriggerOnAttacked                                  // 受攻击时: unit becomes the target of a direct attack
	TriggerOnHit                                       // 命中: attack hits (not defended)
	TriggerOnDamaged                                   // 受伤时: card takes damage
	TriggerOnSpellCast                                 // 施法时: spell is cast
	TriggerOnSpellHitCancellation                      // 即将命中时: cancel the hit before its other effects
	TriggerOnSpellHitBeforeDamage                      // 法术命中时: before hit damage is dealt
	TriggerOnSpellHit                                  // 法术命中后: spell hit after damage
	TriggerOnSpellMissOrCancelled                      // 法术未命中或被无效后
	TriggerOnDefend                                    // 防御时: spell is defended
	TriggerOnDraw                                      // 抽牌时: card is drawn
	TriggerOnDiscard                                   // 弃牌时: card is discarded from hand
	TriggerOnLoadGain                                  // 获得负载时: a friendly card gains load
	TriggerOnLoadLoss                                  // 失去负载时: a friendly card loses load
	TriggerOnLifeGain                                  // 获得生命时: a unit explicitly gains life
	TriggerOnStatusGain                                // 获得状态时: a card gains status stacks
	TriggerOnMastery                                   // 达到精通时: a friendly card reaches a mastery level
	TriggerOnSummon                                    // 召唤时: any friendly unit is summoned
	TriggerOnFriendlyDeath                             // 友方死亡: any friendly unit dies
	TriggerOnEnemyDeath                                // 敌方死亡: any enemy unit dies
	TriggerOnUnitEnter                                 // 任意入场: any unit enters field (for passive listeners)
	TriggerOnCardEnter                                 // 任意卡牌入场: any card enters a field zone
	TriggerPerTurn                                     // 回合技: active ability (per-turn)
	TriggerUltimate                                    // 绝技: one-time active ability
	TriggerOnEquip                                     // 装备时: item is equipped
	TriggerOnUseItem                                   // 使用消耗品道具时
	TriggerPassive                                     // 被动: always active while on field
	TriggerBeforeDamage                                // Replacement window before damage is committed
	TriggerBeforeDraw                                  // Owner turn before the normal draw
	TriggerOnTurnEndDeclaration                        // 宣言回合结束，早于弃牌与重置
	TriggerOnDirectLifeLoss                            // 效果直接扣除生命（含支付），伤害另走 TriggerOnDamaged
)

// EffectContext provides context for effect execution
type EffectContext struct {
	Engine          *Engine
	Source          *CardInstance  // the card triggering the effect
	Target          *CardInstance  // optional target
	TargetPos       *Position      // optional target position
	PlayerID        int            // source card's owner
	OpponentID      int            // opponent of source card's owner
	DamageAmount    int            // for damage-related triggers
	ExtraData       map[string]any // additional context data
	genericDiscount int            // Unspecified reduction applied after element-specific modifiers.
}

// EffectHandler is a function that implements a card effect
type EffectHandler func(ctx *EffectContext) error

// CardEffect represents a registered effect for a specific card
type CardEffect struct {
	enabled    func(*CardInstance) bool
	CardNumber string
	Trigger    EffectTrigger
	Handler    EffectHandler
	IsActive   bool // true if this is an activated ability (回合技/绝技), not auto-trigger
}

// CardAbilityWithPrecondition 包含前提条件的卡牌能力
type CardAbilityWithPrecondition struct {
	Preconditions []Precondition // 前提条件列表
	Effect        EffectHandler  // 实际效果
	Trigger       EffectTrigger  // 触发时机
	IsActive      bool           // 是否为主动能力
}

// EffectRegistry holds all registered card effects
type lazyCardBehavior struct {
	factory func() CardBehavior
	once    sync.Once
	value   CardBehavior
}

type EffectRegistry struct {
	registrationOnce     sync.Once // built-in factories are installed once per registry
	mu                   sync.RWMutex
	frozen               atomic.Pointer[behaviorTable]             // set by Freeze
	effects              map[string][]*CardEffect                  // cardNumber -> effects list
	conditionalAbilities map[string][]*CardAbilityWithPrecondition // cardNumber -> conditional abilities
	behaviorFactories    map[string]*lazyCardBehavior              // immutable factory entries, constructed once
	spellDamage          map[string]func(*EffectContext) int       // cardNumber -> spell damage override
}

// Global effect registry
var globalRegistry *EffectRegistry

func init() {
	globalRegistry = NewEffectRegistry()
}

// GetEffectRegistry returns the global effect registry
func GetEffectRegistry() *EffectRegistry {
	return globalRegistry
}

// NewEffectRegistry creates a new effect registry
func NewEffectRegistry() *EffectRegistry {
	return &EffectRegistry{
		effects:              make(map[string][]*CardEffect),
		conditionalAbilities: make(map[string][]*CardAbilityWithPrecondition),
		behaviorFactories:    make(map[string]*lazyCardBehavior),
		spellDamage:          make(map[string]func(*EffectContext) int),
	}
}

// RegisterBehaviorFactory records how to construct a card behavior without
// allocating it at server startup. The behavior is materialized only when that
// card number is queried by the engine.
func (r *EffectRegistry) RegisterBehaviorFactory(cardNumber string, factory func() CardBehavior) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frozen.Store(nil)
	r.behaviorFactories[cardNumber] = &lazyCardBehavior{factory: factory}
}

func (r *EffectRegistry) ensureBehaviorLoaded(cardNumber string) CardBehavior {
	if t := r.frozen.Load(); t != nil {
		return t.lookup(cardNumber)
	}
	r.mu.RLock()
	entry := r.behaviorFactories[cardNumber]
	r.mu.RUnlock()
	if entry == nil {
		return nil
	}
	entry.once.Do(func() {
		// Build the complete adapter privately. Readers never observe half of a
		// card's registered triggers, and unrelated factories can load concurrently.
		behavior := entry.factory()
		local := NewEffectRegistry()
		registerBehavior(local, behavior)
		r.mu.Lock()
		defer r.mu.Unlock()
		for id, effects := range local.effects {
			r.effects[id] = append(r.effects[id], effects...)
		}
		for id, abilities := range local.conditionalAbilities {
			r.conditionalAbilities[id] = append(r.conditionalAbilities[id], abilities...)
		}
		for id, damage := range local.spellDamage {
			r.spellDamage[id] = damage
		}
		entry.value = behavior
	})
	return entry.value
}

func (r *EffectRegistry) GetBehavior(cardNumber string) CardBehavior {
	return r.ensureBehaviorLoaded(cardNumber)
}

// Register adds an effect for a card
func (r *EffectRegistry) Register(cardNumber string, trigger EffectTrigger, handler EffectHandler) {
	r.registerPassive(cardNumber, trigger, nil, handler)
}

// Expose the same activation predicate at collection and resolution. An
// inactive ability must never be offered as a simultaneous trigger.
func (r *EffectRegistry) registerPassive(cardNumber string, trigger EffectTrigger, enabled func(*CardInstance) bool, handler EffectHandler) {
	if enabled != nil {
		run := handler
		handler = func(ctx *EffectContext) error {
			if !enabled(ctx.Source) {
				return nil
			}
			return run(ctx)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.effects[cardNumber] = append(r.effects[cardNumber], &CardEffect{
		enabled:    enabled,
		CardNumber: cardNumber,
		Trigger:    trigger,
		Handler:    handler,
	})
}

// RegisterActive adds an activated ability for a card
func (r *EffectRegistry) RegisterActive(cardNumber string, trigger EffectTrigger, handler EffectHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.effects[cardNumber] = append(r.effects[cardNumber], &CardEffect{
		CardNumber: cardNumber,
		Trigger:    trigger,
		Handler:    handler,
		IsActive:   true,
	})
}

func (r *EffectRegistry) RegisterSpellDamage(cardNumber string, handler func(*EffectContext) int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.spellDamage[cardNumber] = handler
}

func (r *EffectRegistry) SpellDamage(cardNumber string, ctx *EffectContext) (int, bool) {
	r.ensureBehaviorLoaded(cardNumber)
	r.mu.RLock()
	handler, ok := r.spellDamage[cardNumber]
	r.mu.RUnlock()
	if !ok {
		return 0, false
	}
	return handler(ctx), true
}

// RegisterWithPrecondition 注册带前提条件的能力
func (r *EffectRegistry) RegisterWithPrecondition(
	cardNumber string,
	trigger EffectTrigger,
	preconditions []Precondition,
	handler EffectHandler,
	isActive bool,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.conditionalAbilities[cardNumber] = append(r.conditionalAbilities[cardNumber], &CardAbilityWithPrecondition{
		Preconditions: preconditions,
		Effect:        handler,
		Trigger:       trigger,
		IsActive:      isActive,
	})
}

// CheckPreconditions 检查卡牌的所有前提条件
func (r *EffectRegistry) CheckPreconditions(
	cardNumber string,
	trigger EffectTrigger,
	ctx *ConditionContext,
) (bool, string) {
	abilities := r.GetConditionalAbilities(cardNumber)
	if len(abilities) == 0 {
		return true, "" // 没有条件要求，默认通过
	}

	for _, ability := range abilities {
		if ability.Trigger != trigger {
			continue
		}

		// 检查所有前提条件
		for _, precond := range ability.Preconditions {
			result := precond.Check(ctx)
			if !result.Passed {
				return false, result.Reason
			}
		}
	}

	return true, ""
}

// GetConditionalAbilities 获取卡牌的所有条件能力
func (r *EffectRegistry) GetConditionalAbilities(cardNumber string) []*CardAbilityWithPrecondition {
	r.ensureBehaviorLoaded(cardNumber)
	if r.frozen.Load() == nil {
		r.mu.RLock()
		defer r.mu.RUnlock()
	}
	return append([]*CardAbilityWithPrecondition(nil), r.conditionalAbilities[cardNumber]...)
}

// GetEffects returns all effects for a card number and trigger type
func (r *EffectRegistry) GetEffects(cardNumber string, trigger EffectTrigger) []*CardEffect {
	r.ensureBehaviorLoaded(cardNumber)
	if r.frozen.Load() == nil {
		r.mu.RLock()
		defer r.mu.RUnlock()
	}
	var result []*CardEffect
	for _, eff := range r.effects[cardNumber] {
		if eff.Trigger == trigger {
			result = append(result, eff)
		}
	}
	return result
}

// HasEffect checks if a card has any registered effect for a trigger
func (r *EffectRegistry) HasEffect(cardNumber string, trigger EffectTrigger) bool {
	r.ensureBehaviorLoaded(cardNumber)
	if r.frozen.Load() == nil {
		r.mu.RLock()
		defer r.mu.RUnlock()
	}
	for _, eff := range r.effects[cardNumber] {
		if eff.Trigger == trigger {
			return true
		}
	}
	return false
}

// GetAllEffects returns all effects for a card number
func (r *EffectRegistry) GetAllEffects(cardNumber string) []*CardEffect {
	r.ensureBehaviorLoaded(cardNumber)
	if r.frozen.Load() == nil {
		r.mu.RLock()
		defer r.mu.RUnlock()
	}
	return append([]*CardEffect(nil), r.effects[cardNumber]...)
}

// ---------- Engine integration methods ----------

// triggerEffects fires all effects for a card at a specific trigger point
func (e *Engine) triggerEffects(trigger EffectTrigger, source *CardInstance, target *CardInstance, extraData map[string]any) {
	if source == nil || source.Card == nil {
		return
	}

	// Check for petrify - petrified cards have no effects
	if e.hasEffectiveStatus(source, StatusPetrify) {
		return
	}
	previousSource := e.effectSource
	e.effectSource = fieldVisit(source)
	defer func() { e.effectSource = previousSource }()

	ctx := &EffectContext{
		Engine:     e,
		Source:     source,
		Target:     target,
		PlayerID:   source.OwnerID,
		OpponentID: e.eventOpponent(source.OwnerID, target, extraData),
		ExtraData:  extraData,
	}

	effects := globalRegistry.GetEffects(source.Card.Number, trigger)
	for _, eff := range effects {
		if eff.IsActive {
			continue // active abilities are triggered by player action, not auto
		}
		if err := eff.Handler(ctx); err != nil {
			log.Printf("[Effect] Error executing %s effect for %s: %v",
				triggerName(trigger), source.Card.Name, err)
		}
	}

	if trigger == TriggerOnDeath {
		for _, deathrattle := range attachedDeathrattles(source) {
			if err := deathrattle.OnDeath(ctx); err != nil {
				log.Printf("[Effect] Error executing attached deathrattle %s for %s: %v",
					deathrattle.AttachedID(), source.Card.Name, err)
			}
		}
	}
}

// triggerFieldEffects fires effects for all cards on a player's field
func (e *Engine) triggerFieldEffects(trigger EffectTrigger, playerID int, eventSource *CardInstance) bool {
	return e.triggerFieldEffectsWithData(trigger, playerID, eventSource, nil)
}

func (e *Engine) triggerFieldEffectsWithData(trigger EffectTrigger, playerID int, eventSource *CardInstance, extraData map[string]any) bool {
	if e.manualTriggerOrder() {
		e.runTriggerGroup(triggerLabel(trigger), e.fieldTriggers(trigger, playerID, eventSource, extraData))
		return e.State.PendingAction != nil
	}
	ps := e.State.Players[playerID]
	allCards := e.ruleSources(ps)
	counterCandidates := []*CardInstance{}
	skipCounters := false
	if extraData != nil {
		skipCounters, _ = extraData["skip_counter_traps"].(bool)
	}
	for _, card := range allCards {
		if card == eventSource || (eventSource != nil && card == eventSource.masterySource) {
			continue // skip the source itself to avoid loops
		}
		if card.IsSetCounter {
			if !skipCounters && counterTrapHasTrigger(card.Card.Number, trigger) && e.counterTrapConditionMet(card, trigger, eventSource, extraData) {
				counterCandidates = append(counterCandidates, card)
			}
			continue
		}
		if trigger == TriggerOnDefend && isSpellLikeCard(card.Card) {
			observer, ok := cardBehavior(card).(SpellBattleObserverBehavior)
			if !ok || !observer.ObservesSpellBattles() || cardInstanceInSlice(spellInstancesFromData(extraData, "defense_skills"), card) {
				continue
			}
		}
		e.triggerEffects(trigger, card, eventSource, extraData)
	}
	return e.promptCounterTrapQueue(counterCandidates, trigger, eventSource, extraData, nil)
}

func (e *Engine) notifyCardEntered(playerID int, card *CardInstance, extraData map[string]any, own ...EffectTrigger) {
	if card == nil || playerID < 0 || playerID >= len(e.State.Players) {
		return
	}
	if !e.manualTriggerOrder() {
		for _, t := range own {
			e.triggerEffects(t, card, nil, nil)
		}
	}
	if boolFromData(extraData, "learned_skill") && card != nil && isCombatSpellCard(card.Card) {
		for _, modifier := range append([]TemporaryModifier(nil), e.State.Players[playerID].TempModifiers...) {
			if modifier.Type == TempModFutureLearnedSpellPower && (modifier.Element == "" || modifier.Element == card.Card.Category) {
				e.addTemporaryModifier(playerID, TemporaryModifier{Type: TempModGameSkillPowerBonus, SourceCardNumber: modifier.SourceCardNumber, SourceName: modifier.SourceName, TargetInstanceID: card.InstanceID, Amount: modifier.Amount})
			}
		}
	}

	data := cloneExtraData(extraData)
	data["entered_player"] = playerID
	data["entered_card"] = card
	if e.manualTriggerOrder() {
		var group []orderedTrigger
		for _, t := range own {
			group = append(group, e.cardTriggers(t, card, nil, nil)...)
		}
		group = append(group, e.allFieldTriggers(TriggerOnCardEnter, playerID, card, data)...)
		e.runTriggerGroup("卡牌入场", group)
		return
	}
	e.triggerAllFields(TriggerOnCardEnter, playerID, card, data)
}

func (e *Engine) notifyItemCommitted(ps *PlayerState, item *CardInstance) {
	if item == nil || item.Card == nil || !item.Card.IsItem() {
		return
	}
	for _, source := range e.ruleSources(ps) {
		if b, ok := cardBehavior(source).(ItemCommittedBehavior); ok && !e.hasEffectiveStatus(source, StatusPetrify) {
			ctx := e.skillContext(ps.PlayerID, source)
			ctx.Target = item
			b.OnItemCommitted(ctx)
		}
	}
}

func triggerName(t EffectTrigger) string {
	switch t {
	case TriggerOnEnter:
		return "on_enter"
	case TriggerOnDeath:
		return "on_death"
	case TriggerOnTurnStart:
		return "on_turn_start"
	case TriggerOnTurnEnd:
		return "on_turn_end"
	case TriggerOnTurnEndDeclaration:
		return "on_turn_end_declaration"
	case TriggerOnConsume:
		return "on_consume"
	case TriggerOnAttack:
		return "on_attack"
	case TriggerOnAttacked:
		return "on_attacked"
	case TriggerOnHit:
		return "on_hit"
	case TriggerBeforeDraw:
		return "before_draw"
	case TriggerBeforeDamage:
		return "before_damage"
	case TriggerOnDamaged:
		return "on_damaged"
	case TriggerOnSpellCast:
		return "on_spell_cast"
	case TriggerOnSpellHitCancellation:
		return "on_spell_hit_cancellation"
	case TriggerOnSpellHitBeforeDamage:
		return "on_spell_hit_before_damage"
	case TriggerOnSpellHit:
		return "on_spell_hit"
	case TriggerOnSpellMissOrCancelled:
		return "on_spell_miss_or_cancelled"
	case TriggerOnDefend:
		return "on_defend"
	case TriggerOnDraw:
		return "on_draw"
	case TriggerOnDiscard:
		return "on_discard"
	case TriggerOnLoadGain:
		return "on_load_gain"
	case TriggerOnLoadLoss:
		return "on_load_loss"
	case TriggerOnLifeGain:
		return "on_life_gain"
	case TriggerOnDirectLifeLoss:
		return "on_direct_life_loss"
	case TriggerOnStatusGain:
		return "on_status_gain"
	case TriggerOnMastery:
		return "on_mastery"
	case TriggerOnCardEnter:
		return "on_card_enter"
	case TriggerPerTurn:
		return "per_turn"
	case TriggerUltimate:
		return "ultimate"
	case TriggerOnUseItem:
		return "on_use_item"
	default:
		return fmt.Sprintf("trigger_%d", t)
	}
}
