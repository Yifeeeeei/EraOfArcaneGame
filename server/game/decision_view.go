package game

// Public turn ownership and decision ownership are separate. No queued frame,
// counter identity, candidate, or private prompt is exposed by this projection.
func (e *Engine) decisionPlayer() int {
	if e.State.Phase == PhaseGameOver || e.State.Phase == PhaseMulligan {
		return -1
	}
	if p := e.State.PendingAction; p != nil {
		return p.PlayerID
	}
	if e.State.Phase == PhaseDefenseWindow && e.State.PendingSpell != nil {
		s := e.State.PendingSpell
		return e.defenseSeat(s)
	}
	if e.isTeamGame() {
		for _, seat := range e.teamSeats(e.State.CurrentTurn) {
			if e.mayPlay(seat) {
				return seat
			}
		}
	}
	return e.State.CurrentTurn
}

// Explicit projection of legacy choice contracts. The frontend renders these
// primitives; it never matches card numbers, names or prompt text.
func pendingActionUI(p *PendingAction) map[string]any {
	ui := map[string]any{"kind": "selection"}
	// An instance ID lets the client show the effect's origin only if that
	// card is visible. Never project an opponent's hidden source.
	if source := p.effectSource.state(); source != nil && source.OwnerID == p.PlayerID && source.InstanceID != "" {
		ui["source_id"] = source.InstanceID
	}
	if p.activation != nil {
		ui["cancel_activation"] = true
		ui["source_id"] = p.activation.card.InstanceID
		ui["source_name"] = p.activation.card.Card.Name
	}
	if p.AllocationTotal > 0 {
		ui["kind"], ui["total"] = "allocation", p.AllocationTotal
		return ui
	}
	// Only free, mandatory single picks opt in. A pending activation still
	// needs its normal confirmation and a chance to cancel.
	if p.MinSelect == 1 && p.MaxSelect == 1 && p.activation == nil {
		switch p.Type {
		case "life_flower_buff", "holy_child_bonus", "life_amulet_buff", "blessing_staff",
			"lone_star_guardian_life", "heal_unit", "healing_warlock_prayer", "grace_heal_companion",
			"redemption_heal_companion", "rose_garden_gardener_heal", "panacea_heal", "panacea_p_heal",
			"lone_star_guardian_load", "natural_growth", "aged_franken_prayer_load",
			"blessed_girl_load", "gifted_youth_mastery_load", "whisper_elf_priest_load",
			"autumn_maple_lord_load", "blessing_of_light", "sturdy_scroll_target",
			"mist_potion_stealth", "mist_mage_stealth", "mist_dancer_stealth", "mist_weaver_stealth",
			"reset_card", "reset_skill", "panacea_reset", "regeneration_reset", "water_mage_reset_skill",
			"coral_wendy_reset_spell", "growth_potion_reset", "permanent_skill_buff_target",
			"permanent_skill_buff_mode", "divine_fire_rider_spell_bonus", "growing_treant_mastery_choice",
			"alice_boost_spell", "swordsmanship_teacher_buff", "goshawk_air_skill_buff", "elemental_enchant_weaken",
			"offering_torch_buff", "western_chart_pierce_target", "divine_fire_staff_empower_spell", "spell_power_bonus":
			ui["immediate"] = true
		}
	}
	// These labels describe a specific decision, not a new targeting rule.
	switch p.Type {
	case "life_flower_buff":
		ui["option_prompt"] = "使另一个友方单位生命 +1"
	case "holy_child_bonus":
		ui["option_prompt"] = "选择一项额外增益"
	case "phantom_lizard_split":
		ui["verb"] = "消耗并分裂"
	case "phantom_lizard_first_position":
		ui["verb"] = "放第 1 只"
	case "phantom_lizard_second_position":
		ui["verb"] = "放第 2 只"
	case "jade_faced_snow_fox_move":
		ui["verb"] = "移动"
		ui["swap"] = true
	case "illusion_scroll_position", "teleport_mage_position", "wind_cloak_position":
		ui["verb"] = "移动"
		ui["swap"] = true
	case "jade_faced_snow_fox_retarget", "illusion_scroll_retarget":
		ui["verb"] = "重选目标"
	case "natural_growth":
		ui["verb"] = "+1 地负载"
	case "blood_sand_array_payment":
		ui["verb"] = "支付"
		ui["life_payment"] = true
	case "blood_rose_contract_spell", "blood_rose_curse_spell":
		ui["verb"] = "绑定此法术"
	case "blood_rose_contract_host", "blood_rose_curse_host":
		ui["verb"] = "作为宿主"
	case "permanent_skill_buff_target":
		ui["verb"] = "永久强化"
	case "offering_torch_exile", "primal_divine_flame_exile":
		ui["verb"] = "移出游戏"
	case "offering_torch_buff":
		ui["verb"] = "接收威攻"
	case "demon_contract_sacrifice", "witch_priest_sacrifice", "sacrifice_unit":
		ui["verb"] = "献祭"
	case "leviathan_destroy", "demon_contract_destroy":
		ui["verb"] = "消灭"
	case "white_robe_sage_control":
		ui["verb"] = "控制"
	case "black_robe_executor_destroy":
		ui["verb"] = "消灭"
		ui["marker_cost_life"] = true
	case "static_barrier_stun":
		ui["verb"] = "晕眩 1"
	case "thunder_golem_discard", "discard":
		ui["verb"] = "弃置"
	case "lava_fort_hellhound_damage":
		ui["verb"] = "伤害 1"
	}
	switch p.Type {
	case "trigger_order":
		ui["kind"] = "trigger_order"
	case "water_divination_search", "okoru_observe", "foresight_orb_reorder", "council_guard_reorder", "rose_prophet_reorder":
		ui["kind"] = "reorder"
		if p.Type == "council_guard_reorder" {
			ui["top_only"] = true
		}
	case "natural_communion_distribute":
		ui["kind"] = "load_distribution"
	case "blood_sand_array_pay", "blood_sand_array_pay_opponent":
		ui["kind"] = "resource_distribution"
		ui["max_total"] = 3
		ui["choose_load_elements"] = true
	case "muling_return":
		ui["unique_by"] = "side"
	}
	return ui
}

// Existing legacy preparation requirements are projected at one boundary.
// New custom preparations should extend this contract, never inspect UI text.
func cardPreparationUI(card *CardInstance) string {
	switch card.Card.Number {
	case "2121105":
		return "fire_consume"
	case "2521111":
		return "companion_support"
	case "3121104":
		return "optional_fire_consume"
	case "3501101":
		return "rainbow"
	}
	return ""
}

// Allocation keeps distinct candidate selection separate from integer amounts.
// Older clients may omit amounts and retain the original first-target remainder.
func (e *Engine) SetAllocatedPendingAction(player int, kind, prompt string, candidates []map[string]any, minSelect, maxSelect, total int, callback func([]string)) {
	e.queuePendingAction(&PendingAction{
		PlayerID: player, Type: kind, Prompt: prompt, Candidates: candidates,
		MinSelect: minSelect, MaxSelect: maxSelect, AllocationTotal: total, Callback: callback,
	})
}
