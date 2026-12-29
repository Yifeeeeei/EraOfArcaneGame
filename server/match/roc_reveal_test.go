package match

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
)

func TestRocRevealsOnlyTopEightFacesToBothPlayersAndSpectators(t *testing.T) {
	if cards.CardDB == nil {
		if err := cards.LoadCards(); err != nil {
			t.Fatal(err)
		}
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	face := func(c *model.Card) map[string]any {
		return map[string]any{
			"number": c.Number, "name": c.Name, "category": c.Category,
			"type": c.Type, "tag": c.Tag, "output_path": c.OutputPath,
		}
	}
	// A one-card deck reveals a card even when the Roc draws nothing.
	for _, size := range []int{0, 1, 3, 9} {
		var seen [3]bool
		privateDraws := 0
		var want []byte
		record := func(seat int) func(game.GameEvent) {
			return func(event game.GameEvent) {
				switch event.Type {
				case "deck_reveal":
					// Compare the whole wire payload to exclude hidden IDs,
					// statuses, the ninth card, and post-shuffle ordering.
					got, err := json.Marshal(event)
					if err != nil || seen[seat] || !bytes.Equal(got, want) {
						t.Fatalf("size %d seat %d: unexpected disclosure %s (%v)", size, seat, got, err)
					}
					seen[seat] = true
				case "draw_card":
					if seat != 0 || !seen[seat] {
						t.Fatalf("size %d seat %d: private draws must follow the reveal", size, seat)
					}
					privateDraws++
				}
			}
		}
		room := &Room{
			IsStarted:  true,
			Players:    [4]*RoomPlayer{{SendFn: record(0)}, {SendFn: record(1)}},
			Spectators: map[string]*RoomSpectator{"watcher": {SendFn: record(2)}},
		}
		room.Engine = game.NewEngine("roc", room.sendGameEvent)
		s := room.Engine.State
		s.Phase, s.CurrentTurn, s.TurnNumber = game.PhaseMain, 0, 1
		p := game.NewPlayerState(0, "P1", &model.Deck{})
		s.Players[0], s.Players[1] = p, game.NewPlayerState(1, "P2", &model.Deck{})
		roc := game.NewCardInstance(cards.PlayableCardDB["1311001"], 0, 1)
		p.Hand = []*game.CardInstance{roc}
		p.Elements[model.ElementAir], p.Elements[model.ElementLight] = 5, 1
		var faces []map[string]any
		var drawn []*game.CardInstance
		for i, number := range []string{"1021013", "1021001", "1021004", "1121007", "1121004", "1121004", "1121008", "1121001", "1121002"}[:size] {
			card := game.NewCardInstance(cards.PlayableCardDB[number], 0, 1)
			p.Deck = append(p.Deck, card)
			if i < 8 {
				faces = append(faces, face(card.Card))
				if i == 1 || i == 2 || i == 7 {
					drawn = append(drawn, card)
				}
			}
		}
		want, _ = json.Marshal(game.GameEvent{Type: "deck_reveal", Player: -1, Data: map[string]any{
			"player": 0, "source": face(roc.Card), "cards": faces,
		}})
		if err := room.Engine.HandleAction(0, game.ActionMessage{Action: "summon", Data: map[string]any{
			"instance_id": roc.InstanceID, "col": float64(0), "row": float64(0),
		}}); err != nil {
			t.Fatal(err)
		}
		if seen != [3]bool{size > 0, size > 0, size > 0} || privateDraws != len(drawn) || !slices.Equal(p.Hand, drawn) || len(p.RevealedHand) != 0 || p.DrawCountThisTurn != len(drawn) {
			t.Fatalf("size %d: reveal=%v drawn=%d", size, seen, p.DrawCountThisTurn)
		}
	}
}
