package bot

import (
	"encoding/json"
	"eraofarcane/game"
	"eraofarcane/model"
	"testing"
)

func moonScenario(t *testing.T, turn int, skills ...string) (*game.Engine, *Policy) {
	t.Helper()
	e, policies := profileFixture(t, RedMoonProfileID, ProfileID, 36)
	e.State.Phase, e.State.CurrentTurn, e.State.TurnNumber, e.State.IsFirstTurn = game.PhaseMain, 0, turn, false
	for _, owner := range e.State.Players {
		owner.Hand, owner.SkillPool, owner.Deck = nil, nil, nil
		clear(owner.Elements)
	}
	owner := e.State.Players[0]
	for i, n := range skills {
		c := dawnTestCard(n, 0)
		c.IsHorizontal = false
		c.SlotIndex = i
		owner.Skills[i] = c
	}
	owner.Elements[model.ElementShadow] = 6
	return e, policies[0]
}

func TestRedMoonInvestsInPainBeforeRite(t *testing.T) {
	e, p := moonScenario(t, 2, moonRite, moonPledge, moonWill)
	owner := e.State.Players[0]
	soul := put(t, e, moonPain, 0, 0, 2)
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["instance_id"] != owner.Skills[1].InstanceID || d.Action.Data["target_owner"] != float64(0) || d.Action.Data["target_row"] != float64(2) {
		t.Fatalf("expected friendly Pledge: %+v", d)
	}
	if e.State.Phase == game.PhaseDefenseWindow {
		if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
			t.Fatal(err)
		}
	}
	if soul.CurrentLife != 1 || soul.UsedThisTurn != 1 || owner.Elements[model.ElementShadow] != 7 {
		t.Fatalf("damage and income did not resolve: %d life, %d uses, %v", soul.CurrentLife, soul.UsedThisTurn, owner.Elements)
	}
	if owner.Skills[0].IsHorizontal {
		t.Fatal("spent the rite on development")
	}
}

func TestRedMoonSparesWoundedEngineAndHero(t *testing.T) {
	e, p := moonScenario(t, 2, moonPledge, moonFeast)
	e.State.Players[0].Hero.CurrentLife = 2
	soul := put(t, e, moonPain, 0, 0, 2)
	soul.CurrentLife = 1
	put(t, e, moonFear, 1, 1, 0).CurrentLife = 1
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if owner, ok := d.Action.Data["target_owner"]; ok && number(owner) == 0 {
		t.Fatalf("would lose the engine or wound a vulnerable hero: %+v", d)
	}
}

func TestRedMoonSetsUpDoublePiercingHit(t *testing.T) {
	e, p := moonScenario(t, 4, moonRite, moonWill)
	own := e.State.Players[0]
	put(t, e, moonRobert, 0, 0, 2)
	put(t, e, moonWing, 0, 2, 2)
	put(t, e, moonSlave, 1, 0, 0)
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["instance_id"] != own.Skills[0].InstanceID {
		t.Fatalf("expected ready rite: %+v", d)
	}
	if e.State.Phase != game.PhaseWaitingAction {
		t.Fatalf("missing wing trigger: %s", e.State.Phase)
	}
	playDawnDecision(t, e, p, 0, "resolve_action")
	d = playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["instance_id"] != own.Skills[1].InstanceID || d.Action.Data["target_row"] != float64(1) || d.Action.Data["extra_target_row"] != float64(1) {
		t.Fatalf("expected both hits to pierce to the hero: %+v", d)
	}
}

func TestRedMoonCommitsAttackBeforeFurtherSetup(t *testing.T) {
	e, p := moonScenario(t, 3, moonRite, moonPledge, moonWill, moonFeast)
	own := e.State.Players[0]
	put(t, e, moonPain, 0, 0, 2)
	put(t, e, moonRobert, 0, 2, 2).IsHorizontal = true
	put(t, e, moonSlave, 0, 0, 0)
	put(t, e, moonSummoner, 0, 0, 1).IsHorizontal = true
	put(t, e, moonPriest, 0, 2, 1).IsHorizontal = true
	own.Hero.IsHorizontal = true
	own.Elements[model.ElementShadow] = 2
	own.Hand = []*game.CardInstance{dawnTestCard(moonBeast, 0)}
	block := put(t, e, moonWall, 1, 0, 0)
	block.PowerBonus = 10
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["instance_id"] != own.Skills[3].InstanceID {
		t.Fatalf("expected growth before committing: %+v", d)
	}
	if e.State.Phase == game.PhaseDefenseWindow {
		if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
			t.Fatal(err)
		}
	}
	playDawnDecision(t, e, p, 0, "resolve_action")
	d = playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["instance_id"] != own.Skills[0].InstanceID {
		t.Fatalf("expected a rite with followup: %+v", d)
	}
	d = playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["target_owner"] == float64(0) || d.Action.Data["target_type"] != "unit" {
		t.Fatalf("attack fee lost to further setup: %+v", d)
	}
}

func TestRedMoonProtectsCounterattackBudgetExceptAgainstLethal(t *testing.T) {
	// A strong but nonlethal area attack hits both the count and his last
	// junior. The only legal block would turn every income source sideways.
	for _, life := range []int{10, 1} {
		p, _ := NewForProfile(RedMoonProfileID)
		var s state
		s.You = player{Hero: &card{Type: "人物", ID: "hero", Life: life, Gain: map[string]int{"暗": 4}}}
		s.You.Units[1][1] = s.You.Hero
		s.You.Units[0][1] = &card{Type: "伙伴", ID: "junior", Life: 1, Gain: map[string]int{"无": 1}}
		s.You.Equipment = []*card{{ID: "cloak", Gain: map[string]int{"暗": 1}}}
		s.You.Skills = []*card{{ID: "rite", Number: moonRite}, {ID: "will", Number: moonWill}, {ID: "devour", Number: moonDevour, DefensePower: 7}}
		if err := json.Unmarshal([]byte(`{"pending_spell":{"power":7}}`), &s); err != nil {
			t.Fatal(err)
		}
		opts := map[string]game.DecisionCard{
			"hero":   {CanOverexert: true, Incoming: &game.DecisionImpact{Damage: 1, Freeze: 1}},
			"junior": {CanOverexert: true, Incoming: &game.DecisionImpact{Damage: 1, Freeze: 1}},
			"cloak":  {CanOverexert: true},
			"devour": {CanDefend: true, DefenseCost: map[string]int{"暗": 3}},
		}
		d := p.redMoonDefend(s, opts)
		if life == 10 && d.Action.Action != "no_defend" || life == 1 && d.Action.Action != "defend" {
			t.Fatalf("hero life %d: %+v", life, d)
		}
	}
}

func TestRedMoonAvoidsEmptyActivation(t *testing.T) {
	e, p := moonScenario(t, 4, moonRite, moonWill)
	own := e.State.Players[0]
	own.Elements[model.ElementShadow] = 2
	own.Hero.IsHorizontal = true
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["instance_id"] != own.Skills[1].InstanceID {
		t.Fatalf("only two shadow available, wasted the attack on rite: %+v", d)
	}
}

func TestRedMoonScreensAnExposedHero(t *testing.T) {
	e, p := moonScenario(t, 2)
	own := e.State.Players[0]
	own.Hero.CurrentLife = 4
	own.Hand = []*game.CardInstance{dawnTestCard(moonPain, 0), dawnTestCard(moonSlave, 0)}
	put(t, e, moonPunish, 1, 0, 0)
	e.State.Players[1].Elements[model.ElementShadow] = 3
	d := playDawnDecision(t, e, p, 0, "summon")
	if d.Action.Data["row"] != float64(0) || number(d.Action.Data["col"]) != 1 || own.Units[1][0].Card.Number != moonSlave {
		t.Fatalf("exposed count should screen behind a disposable body: %+v", d)
	}
}

func TestRedMoonDevoursLowValueBlocker(t *testing.T) {
	e, p := moonScenario(t, 3)
	own := e.State.Players[0]
	slave := put(t, e, moonSlave, 0, 1, 0)
	put(t, e, moonSummoner, 0, 0, 2)
	own.Hand = []*game.CardInstance{dawnTestCard(moonFear, 0)}
	d := playDawnDecision(t, e, p, 0, "summon")
	ids, _ := d.Action.Data["devour_ids"].([]any)
	if len(ids) != 1 || ids[0] != slave.InstanceID || d.Action.Data["row"] != float64(0) {
		t.Fatalf("expected slave devour and front line placement: %+v", d)
	}
}

func TestRedMoonDevelopsBoardBeforeReadyRite(t *testing.T) {
	e, p := moonScenario(t, 3, moonRite, moonWill)
	own := e.State.Players[0]
	own.Deck = []*game.CardInstance{dawnTestCard(moonChild, 0)}
	own.Hand = []*game.CardInstance{dawnTestCard(moonSummoner, 0), dawnTestCard(moonPigeon, 0)}
	put(t, e, moonPain, 0, 0, 2)
	put(t, e, moonKnight, 0, 1, 0)
	summoner := own.Hand[0]
	d := playDawnDecision(t, e, p, 0, "summon")
	if d.Action.Data["instance_id"] != summoner.InstanceID || p.growth.committed {
		t.Fatalf("expected setup before the rite: %+v", d)
	}
}

func TestRedMoonBloodsuckFarmsLifeAndLoad(t *testing.T) {
	for _, kind := range []string{"hero", "spirit"} {
		t.Run(kind, func(t *testing.T) {
			e, p := moonScenario(t, 2, moonSuck)
			target := e.State.Players[0].Hero
			if kind == "spirit" {
				target = put(t, e, moonPain, 0, 0, 2)
			}
			before := target.CurrentLife
			d := playDawnDecision(t, e, p, 0, "cast_spell")
			if d.Action.Data["target_owner"] != float64(0) || number(d.Action.Data["target_row"]) != target.Position.Row || number(d.Action.Data["target_col"]) != target.Position.Col {
				t.Fatalf("wrong friendly target: %+v", d)
			}
			if e.State.Phase == game.PhaseDefenseWindow {
				if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
					t.Fatal(err)
				}
			}
			playDawnDecision(t, e, p, 0, "resolve_action")
			if target.CurrentLife != before+1 || target.Statuses["max_life_bonus"] != 2 || kind == "spirit" && target.UsedThisTurn != 1 {
				t.Fatalf("expected net +1 life and partner growth: life %d, statuses %v, uses %d", target.CurrentLife, target.Statuses, target.UsedThisTurn)
			}
		})
	}
}

func TestRedMoonGrowsBoardByDevouringAndReviving(t *testing.T) {
	for _, n := range []string{moonKnight, moonThorn} {
		t.Run(n, func(t *testing.T) {
			e, p := moonScenario(t, 2)
			own := e.State.Players[0]
			food := put(t, e, n, 0, 1, 0)
			food.IsHorizontal = true
			child := dawnTestCard(moonChild, 0)
			own.Hand = []*game.CardInstance{child}
			if n == moonThorn {
				own.Elements[model.ElementShadow] = child.Card.ElementsCost[model.ElementShadow]
				playDawnDecision(t, e, p, 0, "consume")
			}
			playDawnDecision(t, e, p, 0, "summon")
			playDawnDecision(t, e, p, 0, "resolve_action")
			playDawnDecision(t, e, p, 0, "resolve_action")
			var revived *game.CardInstance
			for _, col := range own.Units {
				for _, c := range col {
					if c != nil && c.InstanceID == food.InstanceID {
						revived = c
					}
				}
			}
			if revived == nil || child.Position == nil || own.Units[child.Position.Col][child.Position.Row] != child {
				t.Fatal("expected both a revived partner and the new summon")
			}
			if n == moonKnight && revived.Statuses["失去遗言"] != 1 {
				t.Fatal("knight did not revive")
			}
		})
	}
}

func TestRedMoonPriestCashesInDeathrattle(t *testing.T) {
	e, p := moonScenario(t, 2)
	own := e.State.Players[0]
	own.Deck = []*game.CardInstance{dawnTestCard(moonChild, 0), dawnTestCard(moonThorn, 0), dawnTestCard(moonBeast, 0)}
	put(t, e, moonPriest, 0, 0, 2)
	put(t, e, moonPigeon, 0, 1, 0).IsHorizontal = true
	playDawnDecision(t, e, p, 0, "use_ability")
	playDawnDecision(t, e, p, 0, "resolve_action")
	if len(own.Hand) != 3 || own.Units[1][0] != nil {
		t.Fatalf("expected two draws and pigeon deathrattle, got %d cards", len(own.Hand))
	}
}

func TestRedMoonBanksWitchIncomeForTwoSpells(t *testing.T) {
	e, p := moonScenario(t, 4, moonRite, moonWill, moonPledge)
	own := e.State.Players[0]
	own.Elements[model.ElementShadow] = 2
	own.Hero.IsHorizontal = true
	witch := put(t, e, moonWitch, 0, 0, 2)
	own.Hand = []*game.CardInstance{dawnTestCard(moonWing, 0)}
	d := playDawnDecision(t, e, p, 0, "consume")
	if d.Action.Data["instance_id"] != witch.InstanceID {
		t.Fatalf("expected to bank the witch's load: %+v", d)
	}
	d = playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["instance_id"] != own.Skills[0].InstanceID || witch.Card.Number != moonBody {
		t.Fatal("expected rite and transformation")
	}
	for i := 0; i < 2; i++ {
		d = playDawnDecision(t, e, p, 0, "cast_spell")
		if d.Action.Data["target_owner"] == float64(0) || d.Action.Data["target_type"] != "unit" {
			t.Fatalf("expected attack %d: %+v", i+1, d)
		}
		if e.State.Phase == game.PhaseDefenseWindow {
			if err := e.HandleAction(1, action("no_defend", nil)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestRedMoonDoubleHitDespiteStrongDefense(t *testing.T) {
	e, p := moonScenario(t, 4, moonWill)
	wall := put(t, e, moonWall, 1, 0, 0)
	wall.PowerBonus = 15
	d := playDawnDecision(t, e, p, 0, "cast_spell")
	if d.Action.Data["extra_target_row"] != float64(1) {
		t.Fatalf("giving up a free hit because the enemy might defend: %+v", d)
	}
}

func TestRedMoonSavesAttacksDuringDevelopment(t *testing.T) {
	e, p := moonScenario(t, 2, moonWill)
	put(t, e, moonFear, 0, 1, 0)
	playDawnDecision(t, e, p, 0, "end_turn")
}
