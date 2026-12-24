package game

import (
	"testing"

	"eraofarcane/model"
)

func resolveSpeakerDiscard(t *testing.T, e *Engine, seat, count int) {
	t.Helper()
	p := e.State.Players[seat]
	a := e.State.PendingAction
	if a == nil || a.Type != "discard" || a.PlayerID != seat || a.MinSelect != count || a.MaxSelect != count ||
		len(a.Candidates) != len(p.Hand) || len(p.Hand)-e.handLimitForPlayer(p) != count {
		t.Fatalf("seat %d expected to discard %d of %d cards, pending=%+v", seat, count, len(p.Hand), a)
	}
	var ids []string
	for _, card := range p.Hand[:count] {
		ids = append(ids, card.InstanceID)
	}
	resolvePendingSelection(t, e, seat, ids...)
}

func TestCouncilSpeakerControlTransfer(t *testing.T) {
	for _, manual := range []bool{false, true} {
		e, _ := setupCouncilSpeaker(t, 5)
		e.SetManualTriggerOrder(0, manual)
		owner, previous := e.State.Players[0], e.State.Players[1]
		sage := placeUnit(baseCard(t, "1511001"), 0, 0, 0, e)
		speaker := placeUnit(baseCard(t, "1311103"), 1, 0, 0, e)
		// If control accidentally counts as entry, this opponent will petrify the speaker.
		placeUnit(baseCard(t, "1111002"), 1, 2, 0, e)
		owner.Elements[model.ElementAir] = 5
		if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
			"instance_id": sage.InstanceID, "ability_type": "ultimate",
		}}); err != nil {
			t.Fatal(err)
		}
		resolvePendingSelection(t, e, 0, speaker.InstanceID)
		resolvePendingSelection(t, e, 0, positionSelectionID(Position{Col: 1, Row: 0}))
		if a := e.State.PendingAction; a == nil || a.Type != "white_robe_sage_payment" || len(previous.Hand) != 5 {
			t.Fatalf("the old controller should keep the hand until payment, pending=%+v", a)
		}
		resolvePendingSelection(t, e, 0, speaker.InstanceID)
		if owner.Units[1][0] != speaker || previous.Units[0][0] != nil || speaker.OwnerID != 0 ||
			owner.Elements[model.ElementAir] != 0 || e.handLimitForPlayer(owner) != 5 {
			t.Fatal("control and payment should be committed before enforcing the new limit")
		}
		resolveSpeakerDiscard(t, e, 1, 1)
		if len(previous.Hand) != 4 || len(previous.Graveyard) != 1 || e.State.PendingAction != nil ||
			e.State.Phase != PhaseMain || e.State.CurrentTurn != 0 || speaker.Statuses[StatusPetrify] != 0 {
			t.Fatalf("manual=%t: control should neither retrigger entry nor repeat the discard", manual)
		}
	}
}

func TestCouncilSpeakerPetrifyExpiresBeforeTurnSwitch(t *testing.T) {
	e, _ := setupCouncilSpeaker(t, 5)
	speaker := placeUnit(baseCard(t, "1311103"), 0, 0, 0, e)
	speaker.Statuses[StatusPetrify] = 2
	e.processEndOfTurnStatuses(e.State.Players[0])
	if e.State.PendingAction != nil || speaker.Statuses[StatusPetrify] != 1 {
		t.Fatal("one remaining layer should still suppress the aura")
	}
	if err := e.HandleAction(0, ActionMessage{Action: "end_turn"}); err != nil {
		t.Fatal(err)
	}
	if e.State.CurrentTurn != 0 || speaker.Statuses[StatusPetrify] != 0 {
		t.Fatal("discard must pause mark settlement before the next turn")
	}
	resolveSpeakerDiscard(t, e, 1, 1)
	if e.State.CurrentTurn != 1 || len(e.State.Players[1].Graveyard) != 1 || e.State.PendingAction != nil {
		t.Fatal("turn should advance exactly once after discard")
	}
}

func TestCouncilSpeakerPetrifyRemovedOrSuppressed(t *testing.T) {
	for _, by := range []string{"cleanse", "suppression"} {
		t.Run(by, func(t *testing.T) {
			e, _ := setupCouncilSpeaker(t, 6)
			p := e.State.Players[0]
			speaker := placeUnit(baseCard(t, "1311103"), 0, 0, 0, e)
			speaker.Statuses[StatusPetrify] = 2
			setAllElements(p, 10)
			if by == "cleanse" {
				envoy := placeUnit(baseCard(t, "1021109"), 0, 1, 0, e)
				if err := e.HandleAction(0, ActionMessage{Action: "use_ability", Data: map[string]any{
					"instance_id": envoy.InstanceID, "ability_type": "ultimate",
				}}); err != nil {
					t.Fatal(err)
				}
				resolvePendingSelection(t, e, 0, speaker.InstanceID)
			} else {
				p.Skills[0] = readySkill(baseCard(t, "3021105"), 0)
				if err := e.HandleAction(0, ActionMessage{Action: "cast_spell", Data: map[string]any{
					"instance_id": p.Skills[0].InstanceID, "target_type": "none",
				}}); err != nil {
					t.Fatal(err)
				}
				if speaker.Statuses[StatusPetrify] != 2 {
					t.Fatal("suppression should retain petrification stacks")
				}
			}
			resolveSpeakerDiscard(t, e, 1, 2)
			if len(e.State.Players[1].Hand) != 4 || e.State.PendingAction != nil || e.State.Phase != PhaseMain {
				t.Fatal("aura should take effect exactly once")
			}
		})
	}
}

func TestCouncilSpeakerTemporaryProtectionReactivatesAura(t *testing.T) {
	for _, by := range []string{"adjacent entry", "move", "swap", "shield", "equipment"} {
		t.Run(by, func(t *testing.T) {
			e, _ := setupCouncilSpeaker(t, 5)
			p := e.State.Players[0]
			speaker := placeUnit(baseCard(t, "1311103"), 0, 0, 0, e)
			speaker.Statuses[StatusPetrify] = 1
			switch by {
			case "adjacent entry":
				priest := e.newCardInstance(baseCard(t, "1421002"), 0, 1)
				e.commitCompanionEntry(0, priest, Position{Col: 1}, false, nil)
			case "move", "swap":
				placeUnit(baseCard(t, "1421002"), 0, 2, 0, e)
				if by == "move" {
					e.moveUnitToPosition(0, speaker.InstanceID, Position{Col: 1})
				} else {
					other := placeUnit(baseCard(t, "1021001"), 0, 1, 0, e)
					e.moveOrSwapUnitToPosition(0, other.InstanceID, Position{})
				}
			case "shield", "equipment":
				if by == "equipment" {
					e.gainPlayerShield(0, 1)
				}
				p.Equipment[0] = e.newCardInstance(baseCard(t, "2411101"), 0, 1)
				if by == "shield" {
					e.gainPlayerShield(0, 1)
				} else {
					e.triggerEffects(TriggerOnEnter, p.Equipment[0], nil, nil)
				}
			}
			if speaker.Statuses[StatusPetrify] != 1 || e.hasEffectiveStatus(speaker, StatusPetrify) {
				t.Fatal("protection should suppress petrification without removing it")
			}
			resolveSpeakerDiscard(t, e, 1, 1)
			if e.State.PendingAction != nil || len(e.State.Players[1].Hand) != 4 {
				t.Fatal("discard must run exactly once when protection starts")
			}
		})
	}
}

func TestCouncilSpeakerSimultaneousReactivationChecksLimitOnce(t *testing.T) {
	e, _ := setupCouncilSpeaker(t, 5)
	for _, col := range []int{0, 2} {
		placeUnit(baseCard(t, "1311103"), 0, col, 0, e).Statuses[StatusPetrify] = 2
	}
	priest := e.newCardInstance(baseCard(t, "1421002"), 0, 1)
	e.commitCompanionEntry(0, priest, Position{Col: 1}, false, nil)
	resolveSpeakerDiscard(t, e, 1, 2)
	if e.State.PendingAction != nil || len(e.State.Players[1].Hand) != 3 {
		t.Fatal("both auras should be applied through one discard prompt")
	}
	// A search may temporarily exceed the hand limit while a draw trigger runs.
	p := e.State.Players[1]
	p.Hand = append(p.Hand, e.newCardInstance(baseCard(t, "1021001"), 1, 1))
	unit := placeUnit(baseCard(t, "1021001"), 0, 2, 2, e)
	if !e.moveUnitToPosition(0, unit.InstanceID, Position{Col: 1, Row: 2}) || e.State.PendingAction != nil {
		t.Fatal("an unrelated move must not force an early discard")
	}
}
