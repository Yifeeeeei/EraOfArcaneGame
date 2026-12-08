package game

func (e *Engine) decisionMindSeaAreas(ps *PlayerState, opponent int) map[string][]DecisionTarget {
	areas := make(map[string][]DecisionTarget)
	for _, skill := range ps.Skills {
		if _, ok := cardBehavior(skill).(Card3211101MindSeaMaze); !ok {
			continue
		}
		for _, area := range []SpellArea{SpellAreaFrontRow, SpellAreaColumn, SpellAreaSquare, SpellAreaSplashCross} {
			projection := *skill
			projection.mindSeaRange = area
			projection.mindSeaRangeTurn = e.turnOrdinal()
			areas[string(area)] = e.decisionSpellTargets(ps, &projection, opponent, nil, false)
		}
		break
	}
	return areas
}
