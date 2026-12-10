package game

import "fmt"

type Card1011102ConductorLos struct{ AlwaysActive }

func (Card1011102ConductorLos) ID() string   { return "1011102" }
func (Card1011102ConductorLos) Name() string { return `"指挥家" 洛斯` }

func (Card1011102ConductorLos) ValidateMainSpellDefense(attack, defense *CardInstance) error {
	if skillFamily(attack) != skillFamily(defense) {
		return fmt.Errorf("指挥家洛斯:主防御法术必须与攻击法术同类型")
	}
	return nil
}

type MainSpellDefenseRestriction interface {
	ValidateMainSpellDefense(attack, defense *CardInstance) error
}

func (e *Engine) validateMainSpellDefense(attack, defense *CardInstance) error {
	for _, seat := range e.livingSeats() {
		for _, source := range e.ruleSources(e.State.Players[seat]) {
			if restriction, ok := cardBehavior(source).(MainSpellDefenseRestriction); ok && !e.hasEffectiveStatus(source, StatusPetrify) {
				if err := restriction.ValidateMainSpellDefense(attack, defense); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
