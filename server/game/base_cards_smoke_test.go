package game

import (
	"fmt"
	"sort"
	"testing"

	"eraofarcane/cards"
	"eraofarcane/model"
)

func setupBaseCardSmokeSuite(t *testing.T) {
	t.Helper()
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatalf("load cards: %v", err)
		}
	}
	if cards.PlayableCardDB == nil {
		t.Fatal("playable card DB is nil")
	}

	previousDB := cardDBRef
	previousRegistry := globalRegistry
	SetCardDB(cards.PlayableCardDB)
	globalRegistry = NewEffectRegistry()
	RegisterAllCardEffects()

	t.Cleanup(func() {
		if previousDB != nil {
			SetCardDB(previousDB)
		} else {
			SetCardDB(cards.CardDB)
		}
		globalRegistry = previousRegistry
	})
}

func sortedSupportedCards(t *testing.T) []*model.Card {
	t.Helper()
	result := make([]*model.Card, 0, len(cards.PlayableCardDB))
	for _, card := range cards.PlayableCardDB {
		result = append(result, card)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Number < result[j].Number })
	return result
}

func smokeDevourCardRequirementFood(source *model.Card, requirement DevourCardRequirement, index int) *model.Card {
	cardType := model.CardTypeCompanion
	if !requirement.CompanionOnly && source != nil && source.Type != "" {
		cardType = source.Type
	}
	category := requirement.Category
	if category == "" && source != nil {
		category = source.Category
	}
	return &model.Card{
		Number:       fmt.Sprintf("%s_devour_card_food_%d", source.Number, index),
		Type:         cardType,
		Name:         "吞噬测试伙伴",
		Category:     category,
		ElementsCost: map[string]int{},
		ElementsGain: map[string]int{},
		Attack:       0,
		Life:         1,
		Duration:     -1,
		Power:        -1,
	}
}

func smokeDevourFoodSlot(index int) (int, int) {
	slots := [][2]int{
		{2, 0},
		{0, 2},
		{2, 1},
		{1, 0},
		{0, 1},
		{1, 2},
		{2, 2},
	}
	if index < len(slots) {
		return slots[index][0], slots[index][1]
	}
	return 2, 2
}

func baseSmokeEngine(t *testing.T) *Engine {
	t.Helper()
	hero := cards.PlayableCardDB["4311003"]
	if hero == nil {
		t.Fatal("missing base smoke hero 4311003")
	}

	engine := NewEngine("base-card-smoke", nil)
	engine.State.Phase = PhaseMain
	engine.State.CurrentTurn = 0
	engine.State.TurnNumber = 2
	engine.State.Winner = -1
	engine.State.HandLimit = 10

	for playerID := 0; playerID < 2; playerID++ {
		ps := &PlayerState{
			PlayerID:   playerID,
			PlayerName: fmt.Sprintf("P%d", playerID+1),
			Elements:   make(map[string]int),
			DeckDef:    &model.Deck{},
		}
		for _, elem := range model.AllElements {
			ps.Elements[elem] = 99
		}
		ps.Hero = NewCardInstance(hero, playerID, 1)
		ps.Hero.IsHorizontal = false
		ps.Hero.Position = &Position{Col: 1, Row: 1}
		ps.Units[1][1] = ps.Hero
		ps.Deck = baseDrawPile(playerID)
		engine.State.Players[playerID] = ps
	}

	return engine
}

func baseDrawPile(ownerID int) []*CardInstance {
	var ids []string
	for _, card := range cards.PlayableCardDB {
		if !card.IsHero() && !card.IsSkill() {
			ids = append(ids, card.Number)
		}
	}
	sort.Strings(ids)
	pile := make([]*CardInstance, 0, min(len(ids), 12))
	for _, id := range ids {
		pile = append(pile, NewCardInstance(cards.PlayableCardDB[id], ownerID, 0))
		if len(pile) >= 12 {
			break
		}
	}
	return pile
}

func setAllElements(ps *PlayerState, amount int) {
	for _, elem := range model.AllElements {
		ps.Elements[elem] = amount
	}
}

func attachSourceForEffect(engine *Engine, source *CardInstance) {
	ps := engine.State.Players[source.OwnerID]
	source.IsHorizontal = false
	switch {
	case source.Card.IsHero() || source.Card.IsCompanion():
		if source.Card.IsHero() {
			ps.Units[1][1] = source
			ps.Hero = source
			source.Position = &Position{Col: 1, Row: 1}
			return
		}
		ps.Units[0][1] = source
		source.Position = &Position{Col: 0, Row: 1}
	case source.Card.IsSkill():
		ps.Skills[0] = source
		source.SlotIndex = 0
	case source.Card.IsItem():
		if cards.IsTerrain(source.Card.Number) {
			ps.Terrain[0][1] = source
			source.Position = &Position{Col: 0, Row: 1}
		} else {
			ps.Equipment[0] = source
			source.SlotIndex = 0
		}
	}
}

func prepareRedeemerEveSmokeState(engine *Engine, eve *CardInstance) string {
	if engine == nil || eve == nil {
		return ""
	}
	ps := engine.State.Players[0]
	opponent := engine.State.Players[1]
	ps.Hero = eve
	eve.Position = &Position{Col: 1, Row: 1}
	ps.Units[1][1] = eve
	eve.CurrentLife = maxLife(eve) - 1
	ally := NewCardInstance(cards.PlayableCardDB["1521001"], 0, engine.State.TurnNumber)
	ally.Position = &Position{Col: 0, Row: 1}
	ally.CurrentLife = maxLife(ally) - 1
	ps.Units[0][1] = ally
	for i, pos := range []Position{{Col: 0, Row: 0}, {Col: 1, Row: 0}} {
		enemy := NewCardInstance(cards.PlayableCardDB[fmt.Sprintf("102100%d", i+1)], 1, engine.State.TurnNumber)
		enemy.Position = &Position{Col: pos.Col, Row: pos.Row}
		opponent.Units[pos.Col][pos.Row] = enemy
	}
	ps.Elements[model.ElementLight] = 2
	return ally.InstanceID
}

func isConsumableItem(card *model.Card) bool {
	return cards.IsConsumable(card.Number)
}

func TestSupportedCardPoolRejectsUnsupportedVersions(t *testing.T) {
	setupBaseCardSmokeSuite(t)

	for id, card := range cards.CardDB {
		if cards.IsSupportedVersion(card.VersionName) {
			continue
		}
		if _, ok := cards.PlayableCardDB[id]; ok {
			t.Fatalf("unsupported card %s (%s/%s) is present in playable DB", id, card.VersionName, card.Name)
		}
	}
}

func TestEverySupportedCardHasRunnablePrimaryAction(t *testing.T) {
	setupBaseCardSmokeSuite(t)

	for _, card := range sortedSupportedCards(t) {
		card := card
		t.Run(card.Number+"_"+card.Name, func(t *testing.T) {
			engine := baseSmokeEngine(t)
			ps := engine.State.Players[0]
			setAllElements(ps, 99)

			switch {
			case card.IsHero():
				hero := NewCardInstance(card, 0, engine.State.TurnNumber)
				hero.IsHorizontal = false
				hero.Position = &Position{Col: 1, Row: 1}
				ps.Hero = hero
				ps.Units[1][1] = hero
				if len(card.ElementsGain) > 0 {
					if err := engine.HandleAction(0, ActionMessage{
						Action: "consume",
						Data:   map[string]any{"instance_id": hero.InstanceID},
					}); err != nil {
						t.Fatalf("consume hero load failed: %v", err)
					}
				}
				for _, trigger := range []struct {
					name string
					typ  EffectTrigger
				}{
					{name: "per_turn", typ: TriggerPerTurn},
					{name: "ultimate", typ: TriggerUltimate},
				} {
					if !globalRegistry.HasEffect(card.Number, trigger.typ) {
						continue
					}
					if trigger.typ == TriggerPerTurn && !cardHasActivePerTurn(hero) {
						continue
					}
					if trigger.typ == TriggerUltimate && !cardHasActiveUltimate(hero) {
						continue
					}
					hero.IsHorizontal = false
					if card.Number == "4211001" && trigger.typ == TriggerUltimate {
						ps.Hand = append(ps.Hand,
							NewCardInstance(cards.PlayableCardDB["1021002"], 0, engine.State.TurnNumber),
						)
					}
					if card.Number == "4311001" && trigger.typ == TriggerUltimate {
						ps.Hand = append(ps.Hand,
							NewCardInstance(cards.PlayableCardDB["3321005"], 0, engine.State.TurnNumber),
							NewCardInstance(cards.PlayableCardDB["3321006"], 0, engine.State.TurnNumber),
						)
					}
					switch card.Number {
					case "4011001":
						ps.Hand = append(ps.Hand, NewCardInstance(cards.PlayableCardDB["1021002"], 0, 1))
					case "4111101":
						placeUnit(cards.PlayableCardDB["1121001"], 0, 0, 0, engine)
					case "4211102":
						engine.State.Players[1].Hero.Statuses[StatusFreeze] = 1
					}
					targetID := engine.State.Players[1].Hero.InstanceID
					if card.Number == "4311003" && trigger.typ == TriggerUltimate {
						placeUnit(cards.PlayableCardDB["1021001"], 0, 0, 0, engine)
						placeUnit(cards.PlayableCardDB["1021001"], 1, 0, 0, engine)
					}
					if card.Number == "4611002" && trigger.typ == TriggerUltimate {
						target := NewCardInstance(cards.PlayableCardDB["1011002"], 0, engine.State.TurnNumber)
						target.IsHorizontal = false
						target.Position = &Position{Col: 1, Row: 0}
						ps.Units[1][0] = target
						targetID = target.InstanceID
					}
					if card.Number == "4511102" && trigger.typ == TriggerUltimate {
						targetID = prepareRedeemerEveSmokeState(engine, hero)
					}
					if err := engine.HandleAction(0, ActionMessage{
						Action: "use_ability",
						Data: map[string]any{
							"instance_id":  hero.InstanceID,
							"ability_type": trigger.name,
							"target_id":    targetID,
						},
					}); err != nil {
						t.Fatalf("%s ability failed: %v", trigger.name, err)
					}
				}

			case card.IsCompanion():
				instance := NewCardInstance(card, 0, engine.State.TurnNumber)
				ps.Hand = append(ps.Hand, instance)
				data := map[string]any{
					"instance_id": instance.InstanceID,
					"col":         float64(0),
					"row":         float64(0),
				}
				devourIDs := []any{}
				devourFoodCount := 0
				if requirement := summonDevourRequirement(instance); len(requirement) > 0 {
					foodCard := *card
					foodCard.Number = card.Number + "_devour_food"
					foodCard.Name = "吞噬测试负载"
					foodCard.ElementsGain = requirement
					food := placeUnit(&foodCard, 0, 2, 0, engine)
					devourIDs = append(devourIDs, food.InstanceID)
					devourFoodCount++
				}
				if requirement := summonDevourCardRequirement(instance); requirement.Count > 0 {
					satisfied := 0
					for _, id := range devourIDs {
						unit := engine.findUnitOnGrid(ps, fmt.Sprint(id))
						if cardSatisfiesDevourCardRequirement(unit, requirement) {
							satisfied++
						}
					}
					for satisfied < requirement.Count {
						foodCard := smokeDevourCardRequirementFood(card, requirement, devourFoodCount)
						slotCol, slotRow := smokeDevourFoodSlot(devourFoodCount)
						food := placeUnit(foodCard, 0, slotCol, slotRow, engine)
						devourIDs = append(devourIDs, food.InstanceID)
						devourFoodCount++
						satisfied++
					}
				}
				if len(devourIDs) > 0 {
					data["devour_ids"] = devourIDs
				}
				if err := engine.HandleAction(0, ActionMessage{
					Action: "summon",
					Data:   data,
				}); err != nil {
					t.Fatalf("summon failed: %v", err)
				}
				if ps.Units[0][0] == nil || ps.Units[0][0].InstanceID != instance.InstanceID {
					t.Fatalf("summon did not place card on board")
				}

			case card.IsSkill():
				instance := NewCardInstance(card, 0, engine.State.TurnNumber)
				ps.SkillPool = append(ps.SkillPool, instance)
				if card.Number == "3611102" {
					enemy := engine.State.Players[1]
					enemy.Skills[0] = readySkill(cards.PlayableCardDB["3121001"], 1)
					enemy.Skills[1] = readySkill(cards.PlayableCardDB["3221003"], 1)
					enemy.Skills[0].Statuses[StatusWeaken] = 2
					enemy.Skills[1].Statuses[StatusWeaken] = 1
					enemy.Skills[2] = readySkill(cards.PlayableCardDB["3321005"], 1)
					enemy.Skills[2].Statuses[StatusWeaken] = 1
				}
				if err := engine.HandleAction(0, ActionMessage{
					Action: "learn_skill",
					Data:   map[string]any{"instance_id": instance.InstanceID},
				}); err != nil {
					t.Fatalf("learn skill failed: %v", err)
				}
				if ps.Skills[0] == nil || ps.Skills[0].InstanceID != instance.InstanceID {
					t.Fatalf("learn skill did not place card in skill slot")
				}
				if card.Number == "3521104" && engine.State.PendingAction != nil {
					if err := engine.HandleAction(0, ActionMessage{
						Action: "resolve_action",
						Data:   map[string]any{"selected": []any{"巫师"}},
					}); err != nil {
						t.Fatalf("resolve sin companion kind failed: %v", err)
					}
				}
				if card.Number == "3621104" && engine.State.PendingAction != nil {
					resolvePendingSelection(t, engine, 0, engine.State.Players[1].Hero.InstanceID)
				}
				if canUseSkillForPurpose(card, skillPurposeAttack) {
					ps.Skills[0].IsHorizontal = false
					if card.Number == "3311101" {
						ps.Skills[1] = readySkill(cards.PlayableCardDB["3321002"], 0)
					}
					if card.Number == "3511010" {
						ps.Skills[0].PowerBonus = 8
					}
					if card.Number == "3201002" {
						bow := NewCardInstance(cards.PlayableCardDB["2211002"], 0, engine.State.TurnNumber)
						bow.Statuses[winterBowWaterMark] = 5
						ps.Equipment[0] = bow
					}
					if card.Number == "3021108" {
						engine.State.Players[1].Skills[0] = readySkill(cards.PlayableCardDB["3021005"], 1)
					}
					if card.Number == "3511102" {
						placeUnit(cards.PlayableCardDB["1021001"], 1, 0, 0, engine)
						placeUnit(cards.PlayableCardDB["1021002"], 1, 1, 0, engine)
					}
					targetRow := float64(1)
					if card.Number == "3601101" {
						placeUnit(cards.PlayableCardDB["1021001"], 0, 1, 0, engine)
						targetRow = 0
					}
					if skillTargetsOnlyCompanions(instance) {
						placeUnit(cards.PlayableCardDB["1021001"], 1, 1, 0, engine)
						targetRow = 0
					}
					if card.Number == "3621111" {
						fuel := placeUnit(cards.PlayableCardDB["1621101"], 0, 0, 0, engine)
						setElementsGain(fuel, map[string]int{})
					}
					if card.Number == "3621010" {
						placeUnit(cards.PlayableCardDB["1621016"], 0, 0, 0, engine)
					}
					setAllElements(ps, 99)
					err := engine.HandleAction(0, ActionMessage{
						Action: "cast_spell",
						Data: map[string]any{
							"instance_id": instance.InstanceID,
							"target_type": "unit",
							"target_col":  float64(1),
							"target_row":  targetRow,
						},
					})
					if err != nil {
						t.Fatalf("cast skill failed: %v", err)
					}
					if card.Number == "3621111" {
						resolvePendingSelection(t, engine, 0, engine.State.PendingAction.Candidates[0]["instance_id"].(string))
						if pending := engine.State.PendingAction; pending != nil {
							resolvePendingSelection(t, engine, 0, pending.Candidates[0]["instance_id"].(string))
						}
					}
					if engine.State.Phase == PhaseDefenseWindow {
						if err := engine.HandleAction(1, ActionMessage{Action: "no_defend", Data: map[string]any{}}); err != nil {
							t.Fatalf("resolve spell without defense failed: %v", err)
						}
					}
				}

			case card.Number == "2501001":
				// Shackle has an on-draw effect, with no active use in hand.
				shackle := NewCardInstance(card, 0, engine.State.TurnNumber)
				next := ps.Deck[0]
				ps.Deck = append([]*CardInstance{shackle}, ps.Deck...)
				engine.drawCards(0, 1)
				if a := engine.State.PendingAction; a == nil || a.Type != "shackle_draw" || !cardInstanceInSlice(ps.Graveyard, shackle) {
					t.Fatal("drawing Shackle must discard it and offer a redraw")
				}
				resolvePendingSelection(t, engine, 0, "draw")
				if !cardInstanceInSlice(ps.Hand, next) || engine.State.PendingAction != nil {
					t.Fatal("accepting the replacement should draw the next card")
				}
			case card.IsItem():
				if isSpellScrollCard(card) && isDefenseOnlySkill(card) {
					scroll := NewCardInstance(card, 0, engine.State.TurnNumber)
					ps.Hand = append(ps.Hand, scroll)
					engine.State.CurrentTurn = 1
					engine.State.Phase = PhaseDefenseWindow
					engine.State.PendingSpell = &SpellCast{
						AttackerID: 1, Skill: readySkill(cards.PlayableCardDB["3121001"], 1),
						Target: SpellTarget{Type: "unit", Position: Position{Col: 1, Row: 1}}, TotalPower: 3,
					}
					if err := engine.HandleAction(0, ActionMessage{Action: "defend", Data: map[string]any{
						"scroll_ids": []any{scroll.InstanceID},
					}}); err != nil || !cardInstanceInSlice(ps.Graveyard, scroll) || engine.State.PendingSpell != nil {
						t.Fatalf("defense scroll did not resolve: %v", err)
					}
					return
				}
				instance := NewCardInstance(card, 0, engine.State.TurnNumber)
				ps.Hand = append(ps.Hand, instance)
				action := "use_item"
				data := map[string]any{"instance_id": instance.InstanceID}
				if card.Number == "2021012" {
					ps.Skills[0] = readySkill(cards.PlayableCardDB["3121002"], 0)
				}
				if cards.IsTerrain(card.Number) {
					action = "place_terrain"
					data["col"] = float64(0)
					data["row"] = float64(0)
				} else if isEquipmentCard(card) {
					action = "equip"
				} else if isConsumableItem(card) {
					action = "use_item"
					if card.Number == "2021010" {
						for i := 0; i < 4; i++ {
							engine.State.Players[1].Skills[i] = readySkill(cards.PlayableCardDB["3021005"], 1)
						}
					}
					if card.Number == "2221101" {
						ps.Skills[0] = readySkill(cards.PlayableCardDB["3221103"], 0)
					}
					if card.Number == "2221105" {
						ps.Deck = append(ps.Deck, NewCardInstance(cards.PlayableCardDB["1221101"], 0, engine.State.TurnNumber))
					}
					if card.Number == "2121108" {
						target := NewCardInstance(cards.PlayableCardDB["1121101"], 0, engine.State.TurnNumber)
						target.Position = &Position{Col: 0, Row: 0}
						target.IsHorizontal = false
						ps.Units[0][0] = target
					}
					if card.Number == "2121101" {
						ps.SkillPool = append(ps.SkillPool, readySkill(cards.PlayableCardDB["3121001"], 0))
						ps.Deck = append(ps.Deck, NewCardInstance(cards.PlayableCardDB["1121114"], 0, engine.State.TurnNumber))
					}
					if card.Number == "2121110" {
						ps.Skills[0] = readySkill(cards.PlayableCardDB["3121001"], 0)
						ps.Skills[1] = readySkill(cards.PlayableCardDB["3121002"], 0)
					}
					if card.Number == "2521005" {
						engine.addToGraveyard(0, NewCardInstance(cards.PlayableCardDB["1521005"], 0, engine.State.TurnNumber))
					}
					if card.Number == "2521102" {
						counter := NewCardInstance(cards.PlayableCardDB["2021113"], 1, engine.State.TurnNumber)
						counter.IsSetCounter = true
						engine.State.Players[1].Equipment[0] = counter
					}
					if card.Number == "2611002" {
						sacrifice := NewCardInstance(cards.PlayableCardDB["1021001"], 0, engine.State.TurnNumber)
						sacrifice.Position = &Position{Col: 0, Row: 0}
						ps.Units[0][0] = sacrifice
						target := NewCardInstance(cards.PlayableCardDB["1021002"], 1, engine.State.TurnNumber)
						target.Position = &Position{Col: 1, Row: 0}
						engine.State.Players[1].Units[1][0] = target
					}
					if card.Number == "2621111" {
						for i := 0; i < 5; i++ {
							ps.Graveyard = append(ps.Graveyard, NewCardInstance(cards.PlayableCardDB["1621103"], 0, engine.State.TurnNumber))
						}
					}
					if card.Number == "2621109" {
						ps.Deck = append(ps.Deck, NewCardInstance(cards.PlayableCardDB["1621112"], 0, engine.State.TurnNumber))
					}
					if card.Number == "2121105" {
						sacrifice := NewCardInstance(cards.PlayableCardDB["1121102"], 0, engine.State.TurnNumber)
						sacrifice.Position = &Position{Col: 0, Row: 0}
						sacrifice.IsHorizontal = false
						ps.Units[0][0] = sacrifice
						data["sacrifice_id"] = sacrifice.InstanceID
					}
					if card.Number == "2421105" {
						placeUnit(cards.PlayableCardDB["1401101"], 0, 0, 0, engine)
						placeUnit(cards.PlayableCardDB["1421001"], 0, 2, 0, engine)
					}
					if card.Number == "2521111" {
						support := NewCardInstance(cards.PlayableCardDB["1021001"], 0, engine.State.TurnNumber)
						support.Position = &Position{Col: 0, Row: 0}
						setElementsGain(support, map[string]int{model.ElementArcane: 6})
						ps.Units[0][0] = support
						data["support_id"] = support.InstanceID
					}
					if card.Number == "2221104" {
						previous := readySkill(cards.PlayableCardDB["3221001"], 0)
						ps.LastLowCostWaterSpell = engine.cloneVirtualSpell(previous, 0, engine.State.TurnNumber)
						enemy := NewCardInstance(cards.PlayableCardDB["1021001"], 1, engine.State.TurnNumber)
						enemy.Position = &Position{Col: 1, Row: 0}
						engine.State.Players[1].Units[1][0] = enemy
					}
					if isSpellScrollCard(card) && skillNeedsTargetCard(card) {
						data["target_type"] = "unit"
						data["target_col"] = float64(1)
						data["target_row"] = float64(1)
					}
				}
				if err := engine.HandleAction(0, ActionMessage{Action: action, Data: data}); err != nil {
					t.Fatalf("%s item failed: %v", action, err)
				}
				if engine.State.Phase == PhaseDefenseWindow {
					if err := engine.HandleAction(1, ActionMessage{Action: "no_defend", Data: map[string]any{}}); err != nil {
						t.Fatalf("resolve spell scroll without defense failed: %v", err)
					}
				}
			}
		})
	}
}

func TestEveryRegisteredCardEffectHandlerRuns(t *testing.T) {
	setupBaseCardSmokeSuite(t)

	for _, card := range sortedSupportedCards(t) {
		effects := globalRegistry.GetAllEffects(card.Number)
		if len(effects) == 0 {
			continue
		}
		card := card
		t.Run(card.Number+"_"+card.Name, func(t *testing.T) {
			for i, effect := range effects {
				effect := effect
				t.Run(fmt.Sprintf("%s_%d", triggerName(effect.Trigger), i), func(t *testing.T) {
					engine := baseSmokeEngine(t)
					source := NewCardInstance(card, 0, engine.State.TurnNumber)
					attachSourceForEffect(engine, source)
					if card.Number == "1211002" && effect.Trigger == TriggerPerTurn {
						enemy := NewCardInstance(cards.PlayableCardDB["1021001"], 1, engine.State.TurnNumber)
						enemy.Position = &Position{Col: 1, Row: 0}
						engine.State.Players[1].Units[1][0] = enemy
					}
					if card.Number == "1121003" && effect.Trigger == TriggerPerTurn {
						engine.State.Players[0].Skills[0] = readySkill(cards.PlayableCardDB["3321005"], 0)
					}
					if card.Number == "2621107" && effect.Trigger == TriggerPerTurn {
						source.Statuses[curseBoxMarkerStatus] = 1
						engine.State.Players[1].Skills[0] = readySkill(cards.PlayableCardDB["3321005"], 1)
					}
					if card.Number == "2621103" && effect.Trigger == TriggerPerTurn {
						source.Statuses[bloodGuMarkerStatus] = 2
					}
					if effect.Trigger == TriggerPerTurn {
						prepareMarkerEquipmentSmokeState(source)
					}
					target := engine.State.Players[1].Hero
					if card.Number == "4611002" && effect.Trigger == TriggerUltimate {
						target = NewCardInstance(cards.PlayableCardDB["1011002"], 0, engine.State.TurnNumber)
						target.IsHorizontal = false
						target.Position = &Position{Col: 1, Row: 0}
						engine.State.Players[0].Units[1][0] = target
					}
					if card.Number == "4511102" && effect.Trigger == TriggerUltimate {
						targetID := prepareRedeemerEveSmokeState(engine, source)
						if preparedTarget, _ := engine.findFriendlyCandidate(0, targetID); preparedTarget != nil {
							target = preparedTarget
						}
					}
					ctx := &EffectContext{
						Engine:       engine,
						Source:       source,
						Target:       target,
						TargetPos:    target.Position,
						PlayerID:     0,
						OpponentID:   1,
						DamageAmount: 1,
						ExtraData: map[string]any{
							"damage": 1,
							"target": SpellTarget{Type: "unit", Position: *target.Position},
							"gained": map[string]int{model.ElementAir: 1},
						},
					}
					defer func() {
						if r := recover(); r != nil {
							t.Fatalf("effect panicked: %v", r)
						}
					}()
					if err := effect.Handler(ctx); err != nil {
						t.Fatalf("effect returned error: %v", err)
					}
				})
			}
		})
	}
}

func prepareMarkerEquipmentSmokeState(source *CardInstance) {
	if source == nil || source.Card == nil {
		return
	}
	switch source.Card.Number {
	case "2021023":
		source.Statuses[arcaneCylinderCounter] = 1
	case "2121014":
		source.Statuses[fireBoxCounter] = 1
	case "2221014":
		source.Statuses[waterAriaCounter] = 1
	case "2321014":
		source.Statuses[windQuillCounter] = 1
	case "2421014":
		source.Statuses[forestStorageCounter] = 1
	case "2521014":
		source.Statuses[blessingStaffCounter] = 1
	case "2621014":
		source.Statuses[burierCounter] = 1
	}
}
