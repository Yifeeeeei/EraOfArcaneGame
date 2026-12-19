package game

import (
	"fmt"
)

type Card2621107CurseBox struct{ AlwaysActive }

func (Card2621107CurseBox) ID() string { return "2621107" }

func (Card2621107CurseBox) Name() string { return "诅咒魔盒" }

func (Card2621107CurseBox) OnFriendlyDeath(ctx *EffectContext) error {
	return addCurseBoxMarker(ctx)
}

func (Card2621107CurseBox) OnEnemyDeath(ctx *EffectContext) error {
	return addCurseBoxMarker(ctx)
}

func (Card2621107CurseBox) OnPerTurn(ctx *EffectContext) error {
	if ctx == nil || ctx.Source == nil || ctx.Engine == nil {
		return nil
	}
	markers := ctx.Source.Statuses[curseBoxMarkerStatus]
	if markers <= 0 {
		return fmt.Errorf("诅咒魔盒没有标记物")
	}
	candidates := ctx.Engine.enemySkills(ctx.PlayerID, canInstanceBeWeakened)
	maxSelect := min(3, min(markers, len(candidates)))
	if maxSelect <= 0 {
		return fmt.Errorf("没有可虚弱的敌方法术")
	}
	ctx.Engine.SetPendingAction(ctx.PlayerID, "curse_box_weaken",
		"诅咒魔盒:移除最多3个标记物，使等量敌方法术虚弱1", candidates, 1, maxSelect,
		func(selected []string) {
			for _, id := range selected {
				if ctx.Source.Statuses[curseBoxMarkerStatus] <= 0 {
					break
				}
				if skill := ctx.Engine.findEnemySkill(ctx.PlayerID, id); canInstanceBeWeakened(skill) {
					ctx.Source.Statuses[curseBoxMarkerStatus]--
					ctx.Engine.addStatus(skill, StatusWeaken, 1)
				}
			}
			if ctx.Source.Statuses[curseBoxMarkerStatus] <= 0 {
				delete(ctx.Source.Statuses, curseBoxMarkerStatus)
			}
		})
	return nil
}

func addCurseBoxMarker(ctx *EffectContext) error {
	if ctx == nil || ctx.Source == nil {
		return nil
	}
	ctx.Source.Statuses[curseBoxMarkerStatus]++
	return nil
}
