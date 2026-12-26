package game

import (
	"os"
	"strings"
	"testing"
)

// Buildless frontend sources now live beside the declarative template.
func readMatchSources() ([]byte, error) {
	html, err := os.ReadFile("../../web/game.html")
	if err != nil {
		return nil, err
	}
	js, err := os.ReadFile("../../web/js/game.js")
	if err != nil {
		return nil, err
	}
	return append(html, js...), nil
}

func TestGameHTMLFriendlyUnitImageCanSelectFriendlySpellTarget(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	want := `@click.stop="handleUnitImageClick(mySlot, col, row, getMyUnit(col, row), $event)"`
	if !strings.Contains(html, want) {
		t.Fatalf("friendly unit image should route through handleUnitImageClick so friendly spell targets work")
	}
	bad := `@click.stop="showCardDetail(getMyUnit(col, row))"`
	if strings.Contains(html, bad) {
		t.Fatalf("friendly unit image should not stop clicks by directly opening detail")
	}
}

func TestGameHTMLPendingActionCostUsesPaymentRequest(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	for _, want := range []string{
		"sendPaidAction('resolve_action', payload, cost",
		"paymentRequest.value = {",
		"const cost = pendingSelectionCost()",
		"paymentAvailable()",
		"sendAction(req.action, { ...req.data, payment: { ...paymentSelection.value } }, {",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("pending action costs should route through payment request, missing %q", want)
		}
	}
}

func TestGameHTMLRainbowAngelPaymentChoice(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	for _, want := range []string{
		"js/payment-choice.js",
		"ArcanePayments.analyze",
		"myState.value.light_cost_wildcard",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("Rainbow Angel should create explicit payment choices when light can substitute ambiguously, missing %q", want)
		}
	}
}

func TestGameHTMLDefenseWindowIncludesBoundSkills(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	for _, want := range []string{
		"return allMySkills.value.filter(canUseSkillAsDefense);",
		"...allMySkills.value,",
		"const choices = main.kind === 'skill' ? availableDefenseSkills.value : availableDefenseScrolls.value;",
		"const learnedBoosts = allMySkills.value.filter(s =>",
		"const scrollBoosts = myHand.value.filter(s =>",
		"canUseScrollAsDefenseBoost(s)",
		"function canUseScrollAsDefenseBoost(scroll)",
		"const availableDefenseBoostCandidates = computed(() =>",
		"function isDefenseBoostDisabled(skill)",
		"return allMySkills.value.find(s => s && s.instance_id === id)",
		"quoteDefense(defenseBoostSelected.value)",
		"const {skills, cards} = splitActionCostCards(ids);",
		"ArcaneBattlePresentation.defensePower(main, [...skills, ...cards]",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("defense window should include bound skills, missing %q", want)
		}
	}
	if strings.Contains(html, "for (const equipment of myEquipment.value.filter(Boolean))") {
		t.Fatalf("bound skills should not be collected from equipment twice")
	}
}

func TestGameHTMLDefenseWindowClickHandlersAreReturned(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"defenseStepCandidates", "defenseFallback", "defenseHandPages", "pickDefenseCard", "defenseKeydown", "locateDefenseCards", `@click.capture="guardInteraction"`, `data-defense-action="submit"`, `:disabled="!canSubmitDefense || !defensePaymentValid || actionBusy || (!ownsDefenseWindow && !defenseReactionCard)"`} {
		if !strings.Contains(string(content), want) {
			t.Fatalf("missing step defense control %q", want)
		}
	}
}

func TestGameHTMLInteractionWindowsUseUnifiedReadableCards(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	for _, want := range []string{
		"css/battle.css",
		"workspaceMode === 'defense'",
		"class=\"overlay-content interaction-panel defense-panel\"",
		"workspaceMode === 'pending'",
		"class=\"overlay-content interaction-panel pending-action-panel\"",
		"class=\"defense-skill-card interaction-card",
		"class=\"pending-card interaction-card",
		"class=\"interaction-detail-link\"",
		"class=\"overlay card-detail-overlay\"",
		"@mouseenter=\"candidate.number && previewCard(candidate)\"",
		"@contextmenu.prevent=\"showInteractionCardContextMenu($event)\"",
		"@contextmenu.prevent.stop=\"candidate.number && showCardContextMenu($event, candidate, 'interaction')\"",
		"showInteractionCardContextMenu,",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("interaction windows should share readable interaction UI, missing %q", want)
		}
	}
}

func TestGameCSSInteractionCardsKeepMetadataReadable(t *testing.T) {
	content, err := os.ReadFile("../../web/css/game.css")
	if err != nil {
		t.Fatalf("read game.css: %v", err)
	}
	css := string(content)
	for _, want := range []string{
		"-webkit-line-clamp: 2;",
		"grid-template-rows: minmax(32px, auto) auto;",
		".pending-card-side {",
		"z-index: 11950;",
		"z-index: 11940;",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("interaction cards should preserve metadata/readability, missing %q", want)
		}
	}
}

func TestGameHTMLDefenseWindowDoesNotReadRawPendingSpellPower(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	if strings.Contains(html, "gameState.pending_spell.power") {
		t.Fatalf("defense UI should use normalized pendingSpellView power, not raw pending_spell.power")
	}
	if strings.Contains(html, "gameState.value?.pending_spell?.power") {
		t.Fatalf("defense logging should use pendingAttackPower, not raw pending_spell.power")
	}
}

func TestGameHTMLIssue156SpellRangeAndScrollBoostControls(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	for _, want := range []string{
		"'pending-spell-center': isPendingSpellCenter(opponentBoardOwnerID(), col, row)",
		"'pending-spell-affected': isPendingSpellAffected(myBoardOwnerID(), col, row)",
		"affected_positions: Array.isArray(spell.affected_positions)",
		"function isPendingSpellCenter(ownerID, col, row)",
		"function isPendingSpellAffected(ownerID, col, row)",
		"myBoardOwnerID, opponentBoardOwnerID, isPendingSpellCenter, isPendingSpellAffected,",
		"selectedMainSpell && fanPreviewCard && canBoostWith(fanPreviewCard)",
		"toggleBoostSkill(fanPreviewCard)",
		"isSpellScrollItem(skill) || activeStatus(skill, '石化') || !skill.can_attack_boost",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("issue #156 frontend behavior missing %q", want)
		}
	}

	cssContent, err := os.ReadFile("../../web/css/game.css")
	if err != nil {
		t.Fatalf("read game.css: %v", err)
	}
	css := string(cssContent)
	for _, want := range []string{".unit-cell.pending-spell-affected", ".unit-cell.pending-spell-center", ".hand-card.boost-selected"} {
		if !strings.Contains(css, want) {
			t.Fatalf("issue #156 styling missing %q", want)
		}
	}
}

func TestGameHTMLCompositeCostsUseSequentialPlannerAndActionAcknowledgement(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	commands, err := os.ReadFile("../../web/js/board-actions.js")
	if err != nil {
		t.Fatal(err)
	}
	html := string(append(content, commands...))
	for _, want := range []string{
		"/* ACTION_COST_PLAN_START */",
		"function attackActionCost(mainSkill, boostIDs, targetKey)",
		"myState.value.attack_target_costs?.[mainSkill.instance_id]?.[targetKey]",
		"function defenseActionCost()",
		"ArcaneActionCostPlan.planActionCost(entries, myState.value.temp_modifiers || [])",
		"castCost:attackActionCost",
		"ctx.missingCostText(ctx.castCost(card,[]))",
		"!canPayAttackAction(skill, [])",
		"function reactionActionCost(skill)",
		"defensePaymentCost(entry.card, entry.kind)",
		"attackActionCost, reactionActionCost, canLearnSkill",
		"const session = new ArcaneDecisions.DecisionSession();",
		"expected_revision:draft.revision",
		"else if (msg.type === 'action_result')",
		"sendAction('defend', {...data,payment:{...defensePaymentPlan.value}},null,true)",
		"onSuccess: () => {",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("composite actions should use sequential pricing and wait for acknowledgement, missing %q", want)
		}
	}
	if strings.Contains(html, "mergedDefenseCost(") {
		t.Fatalf("frontend should not merge independently discounted card costs")
	}
	if strings.Contains(html, "missingCostText(skillUseCost(") {
		t.Fatalf("skill affordability hints should use the same action cost planner as button availability")
	}
}

func TestGameHTMLRoom5543TargetingRegressions(t *testing.T) {
	content, err := readMatchSources()
	if err != nil {
		t.Fatalf("read game.html: %v", err)
	}
	html := string(content)
	// board-view.test.js covers front-row geometry and friendly targeting.
	// Check that every board and both casting paths use those rules.
	for _, want := range []string{
		"target_owner: targetOwner",
		"hasActiveTargeting, activeTargetSpell,",
		"js/board-view.js",
		"return ArcaneBoardView.spellTarget(board, col, row, spell,",
		"return boardSpellTarget(opponent.value, opponentBoardOwnerID(), col, row);",
		"return boardSpellTarget(myState.value, myBoardOwnerID(), col, row);",
		"return boardSpellTarget(board, owner, col, row);",
		"selectedSkill.value && isFriendlySpellTarget(col, row)",
		"selectedItemSpellScroll.value && isFriendlySpellTarget(col, row)",
		"if (card.unavailable_reason) return false;",
		"if (card.unavailable_reason) return card.unavailable_reason;",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("room 5543 frontend targeting fix missing %q", want)
		}
	}
}
