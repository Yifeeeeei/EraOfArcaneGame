package game

type Card1521016SoloCityDefender struct{ AlwaysActive }

func (Card1521016SoloCityDefender) ID() string { return "1521016" }

func (Card1521016SoloCityDefender) Name() string { return "索洛城的坚守者" }

func (Card1521016SoloCityDefender) LifeGainOnFullHeal(*CardInstance) int { return 1 }
