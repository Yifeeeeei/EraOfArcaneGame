package game

type Card2601002Spellbook struct{ AlwaysActive }

func (Card2601002Spellbook) ID() string { return "2601002" }

func (Card2601002Spellbook) Name() string { return "咒言书" }

func (Card2601002Spellbook) OnEnter(ctx *EffectContext) error {
	for _, skill := range enemySpellInstancesIncludingBound(ctx.Engine, ctx.PlayerID) {
		ctx.Engine.addStatus(skill, StatusWeaken, 1)
	}
	return nil
}
