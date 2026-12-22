package game

import (
	"crypto/sha256"
	"encoding/json"
	"maps"
	"slices"

	"eraofarcane/model"
)

// AdventureReplayDigest covers the deterministic rules at a command boundary,
// including hidden zone order. Keep this projection independent of player views,
// event text and local UI metadata. Its layout is part of the battle log format.
func (e *Engine) AdventureReplayDigest() ([sha256.Size]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.State
	players := make([]any, len(s.Players))
	for i, p := range s.Players {
		players[i] = replayPlayer(p, e.turnOrdinal())
	}
	queue := make([]any, len(s.PendingActionQueue))
	for i, p := range s.PendingActionQueue {
		queue[i] = replayDecision(p)
	}
	data, err := json.Marshal([]any{
		e.randomSeed, e.objectSequence, e.actionSequence, e.revision,
		e.decisionSequence, e.triggerSequence, e.manualOrder,
		e.mulliganBaseRevision, e.lastMulliganRevision,
		s.GameID, s.Mode, s.CurrentTurn, s.FirstPlayer, s.TurnNumber,
		s.Phase, s.ResumePhase, s.Winner, s.HandLimit, s.IsFirstTurn,
		s.CardEnteredGraveyardThisTurn, s.DrawOfferBy, s.MulliganDone,
		players, replayDecision(s.PendingAction), queue, replaySpell(s.PendingSpell),
		replayEncounter(e.adventure),
	})
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(data), nil
}

func replayEncounter(a *adventureBattle) any {
	if a == nil {
		return nil
	}
	return []any{
		a.AdventureConfig, a.used, a.enemyTurn, a.warning, a.blade, a.aided, a.aidEnabled,
		replaySpell(a.defended), a.journey, a.command, a.casts, a.invoked, a.summoned,
		a.learned, a.borrowedLast, a.temper, a.echo, a.firstMain, a.coalSpent,
	}
}

// Older duel and adventure checkpoints include the most recent round a card
// was drawn and the count since the player's own turn began. Preserve that
// projection for unaffected saves, without carrying it into live triggers.
type replayDrawHistory struct {
	rounds map[string]int
	count  int
}

func (p *PlayerState) archiveTurnDraws(ownTurn bool) {
	if p.priorDraws.rounds == nil {
		p.priorDraws.rounds = make(map[string]int)
	}
	maps.Copy(p.priorDraws.rounds, p.DrawnTurn)
	if ownTurn {
		p.priorDraws.count = 0
	} else {
		p.priorDraws.count += p.DrawCountThisTurn
	}
}

func replayPlayer(p *PlayerState, turn int) any {
	if p == nil {
		return nil
	}
	var units, terrain [3][]any
	for i := range p.Units {
		units[i] = replayCards(p.Units[i][:])
		terrain[i] = replayCards(p.Terrain[i][:])
	}
	modifiers := slices.Clone(p.TempModifiers)
	rounds := p.DrawnTurn
	if len(p.priorDraws.rounds) > 0 {
		rounds = maps.Clone(p.priorDraws.rounds)
		maps.Copy(rounds, p.DrawnTurn)
	}
	for i := range modifiers {
		modifiers[i].SourceName = ""
	}
	state := []any{
		p.PlayerID, p.IsBot, p.Defeated, p.TurnReady, replayCard(p.Hero), units, terrain,
		replayCards(p.Skills[:]), replayCards(p.Equipment[:]), replayCards(p.Hand),
		replayCards(p.Deck), replayCards(p.SkillPool), replayCards(p.Graveyard),
		replayCards(p.Exile), replayCards(p.ExtraDeck),
		p.Elements, p.StrictArcane, p.Shield, p.ShieldBrokenThisTurn, p.CannotGainShield,
		p.NextCompanionStealth, p.NextRedMoonDuration, p.NextRedMoonCooldown,
		p.SkipNextDraw, modifiers, p.SpellAttacksThisTurn, p.SpellsCastThisTurn,
		p.SpellsCastByNumberThisTurn, replayCard(p.LastLowCostWaterSpell),
		p.SpellHitsThisTurn, p.SpellHitsLastTurn, p.SpellHitTargetsThisTurn,
		p.SpellHitTargetsLastTurn, p.SpellDamageThisTurn, p.SpellDamageLastTurn,
		p.DiscardAtTurnEnd, p.LoadGainAtTurnEnd, p.RevealedHand, rounds,
		p.priorDraws.count + p.DrawCountThisTurn, p.DiscardedHandCountThisTurn, p.FriendlyUnitDamagedThisTurn,
		p.FriendlyUnitDamagedLastTurn, p.HeroDamageTakenThisTurn, p.HeroDamageTakenLastTurn,
		p.friendlyUnitDamageThisTurn, p.dreamWaterChallenge, p.mindSeaOpeningCastUsed, p.Charge,
	}
	// The legacy count cannot distinguish an off-turn draw or a first draw
	// after skipping the draw step from a regular start-of-turn draw.
	if p.DrawCountThisTurn > 0 && !p.drewAtTurnStart && len(p.priorDraws.rounds) > 0 {
		state = append(state, p.DrawCountThisTurn, p.DrawnTurn)
	}
	// Preserve old battle logs unless a learned 亡灵护壁 has an active bonus.
	if p.hasRecentFriendlyDeath(turn) && countCardInstancesByNumber(p.Skills[:], Card3621013UndeadWall{}.ID()) > 0 {
		state = append(state, p.lastFriendlyDeathTurn)
	}
	return state
}

func replayCards(cards []*CardInstance) []any {
	out := make([]any, len(cards))
	for i, c := range cards {
		out[i] = replayCard(c)
	}
	return out
}

func replayDefinition(c *model.Card) any {
	if c == nil {
		return nil
	}
	return []any{c.Number, c.Type, c.Category, c.Tag, c.ElementsCost, c.ElementsGain,
		c.ElementsExpense, c.Attack, c.Life, c.Duration, c.Power, c.Spawns}
}

func replayCardID(c *CardInstance) string {
	if c == nil {
		return ""
	}
	return c.InstanceID
}

func replayCard(c *CardInstance) any {
	if c == nil {
		return nil
	}
	attached := attachedBehaviorsInfo(c)
	for i := range attached {
		attached[i].Name = ""
	}
	state := []any{
		c.InstanceID, c.OwnerID, replayDefinition(c.Card), replayDefinition(c.printedCard),
		replayCardID(c.copySource), c.learnPayment, c.usePayment, c.printedCooldownApplied,
		c.arcaneOnenessReveal, c.mindSeaRange, c.mindSeaRangeTurn, c.graveyardFromDeath,
		c.spellChoicePowerBonus, c.spellSacrificeAttack, c.spellSacrificePower,
		c.CurrentLife, c.CurrentAttack, c.DamageTakenThisTurn, c.IsHorizontal, c.Statuses,
		c.ElementsGainBonus, c.ElementsGainSet, c.PowerBonus, c.AttackBonus, c.TurnAttackBonus,
		c.IsSetCounter, c.Position, c.SlotIndex, c.EnterTurn, replayCards(c.BoundSkills),
		replayCards(c.UnderCards), attached, c.UsedThisTurn, c.UltimateUsed, c.UsesRemaining,
	}
	// Keep existing replay fingerprints for cards without a carried bonus.
	if c.nextTurnAttackBonus != 0 {
		state = append(state, c.nextTurnAttackBonus)
	}
	return state
}

func replaySpell(s *SpellCast) any {
	if s == nil {
		return nil
	}
	var defense any
	if d := s.defense; d != nil {
		defense = []any{d.id, d.battleID, d.target, d.responder}
	}
	targets := make([]any, 0, 1+len(s.ExtraTargets))
	for _, t := range append([]SpellTarget{s.Target}, s.ExtraTargets...) {
		targets = append(targets, []any{t.Area, t.ignoreRange, replayCardID(t.lockedUnit),
			t.AreaOrigin, t.Type, t.Position, t.OwnerID})
	}
	state := []any{s.AttackerID, replayCard(s.Skill), targets, s.TotalPower, replayCards(s.BoostSkills),
		defense, s.defensePower, s.attackPowerBonuses, s.defensePowerBonuses,
		s.priorSameNumberCasts, replayCards(s.usedDefenseSpells)}
	if s.usedAttackBoosts != nil {
		state = append(state, replayCards(s.usedAttackBoosts))
	}
	return state
}

// Candidates often contain an entire card tooltip. Only their selectable
// identities, order and constraints are meaningful to a replay.
func replayDecision(p *PendingAction) any {
	if p == nil {
		return nil
	}
	candidates := make([]any, len(p.Candidates))
	for i, c := range p.Candidates {
		candidates[i] = []any{c["instance_id"], c["number"], c["owner_id"], c["side"],
			c["zone"], c["position"], c["col"], c["row"], c["slot_index"], c["target_id"],
			c["element"], c["amount"]}
	}
	ctx := p.Context
	source, _ := ctx["source"].(map[string]any)
	return []any{p.DecisionID, p.Type, p.PlayerID, p.MinSelect, p.MaxSelect, p.AllocationTotal,
		p.Cost, p.CanOverexert, candidates, source["instance_id"], source["number"], ctx["target_id"],
		ctx["center"], ctx["devour_requirement"], ctx["entry_needs_position"],
		ctx["payment_available"], ctx["payment_strict_arcane"]}
}
