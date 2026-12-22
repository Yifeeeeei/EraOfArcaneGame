package game

import "fmt"

type Card3611102ClawOfErebos struct{ AlwaysActive }

func (Card3611102ClawOfErebos) ID() string   { return "3611102" }
func (Card3611102ClawOfErebos) Name() string { return "厄瑞波斯之爪" }

func (Card3611102ClawOfErebos) ValidateSkillLearn(ctx *EffectContext, _ *CardInstance) error {
	if ctx == nil || ctx.Engine == nil || enemyWeakenedSpellCount(ctx.Engine, ctx.PlayerID) >= 3 {
		return nil
	}
	return fmt.Errorf("敌方需要有三个及以上虚弱法术才能学习厄瑞波斯之爪")
}

func (Card3611102ClawOfErebos) ModifyIntrinsicSpellStats(ctx *EffectContext, stats *SpellStats) {
	e := ctx.Engine
	for _, skill := range enemySpellInstancesIncludingBound(e, ctx.PlayerID) {
		if e.hasEffectiveStatus(skill, StatusWeaken) {
			stats.PowerBonus += skill.Statuses[StatusWeaken]
		}
	}
}

func (Card3611102ClawOfErebos) OnSkillUseFinished(ctx *EffectContext) {
	e, playerID := ctx.Engine, ctx.PlayerID
	candidates := e.enemySkills(playerID, canInstanceBeWeakened)
	if len(candidates) == 0 {
		return
	}
	e.SetPendingAction(playerID, "claw_of_erebos_weaken",
		"厄瑞波斯之爪:使最多3个不同的敌方法术虚弱1", candidates, 0, min(3, len(candidates)),
		func(selected []string) {
			var targets []string
			for _, id := range selected {
				if skill := e.findEnemySkill(playerID, id); canInstanceBeWeakened(skill) && e.addStatus(skill, StatusWeaken, 1) {
					targets = append(targets, skill.InstanceID)
				}
			}
			if len(targets) > 0 {
				e.emitLegendaryVFX("erebos_weaken", map[string]any{"target_ids": targets})
			}
		})
}

func enemyWeakenedSpellCount(e *Engine, playerID int) int {
	count := 0
	for _, skill := range enemySpellInstancesIncludingBound(e, playerID) {
		if e.hasEffectiveStatus(skill, StatusWeaken) {
			count++
		}
	}
	return count
}

var _ SkillLearnPermissionModifier = Card3611102ClawOfErebos{}
var _ IntrinsicSpellStatModifier = Card3611102ClawOfErebos{}
var _ SkillUseFinishedBehavior = Card3611102ClawOfErebos{}
