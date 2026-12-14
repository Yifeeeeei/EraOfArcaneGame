package adventure

import "encoding/json"

// BattleLog belongs only to Save, never to the public Run. Retain the original
// engine id for deterministic card instance ids across transport room changes.
type BattleLog struct {
	Version      int
	RulesVersion int
	GameID       string
	EnemyDeck    string
	Steps        []BattleStep
}

// BattleStep is durable before the engine may process its command. Both seats
// use WebSocket JSON values, including arrays, numbers and revision guards.
type BattleStep struct {
	Slot   int
	Action json.RawMessage
	Check  string
}
