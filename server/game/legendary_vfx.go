package game

// These presentation events carry only public battlefield IDs, seat numbers
// and counts. They are sent to both players and spectators.
func (e *Engine) emitLegendaryVFX(scene string, data map[string]any) {
	data["scene"] = scene
	e.emit(GameEvent{Type: "legendary_vfx", Player: -1, Data: data})
}
