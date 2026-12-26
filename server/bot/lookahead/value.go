package lookahead

import (
	_ "embed"
	"encoding/json"
	"eraofarcane/game"
	"math"
)

//go:embed value.json
var valueJSON []byte

// valueNet is a small network fitted to results of policy games. It turns the
// public balance of a board into a chance to win.
type valueNet struct {
	Mean []float32     `json:"mean"`
	Std  []float32     `json:"std"`
	W    [][][]float32 `json:"w"`
	B    [][]float32   `json:"b"`
}

var valueModel = func() *valueNet {
	n := &valueNet{}
	if json.Unmarshal(valueJSON, n) != nil || len(n.Mean) != game.PlanningFeatureCount {
		return nil
	}
	return n
}()

func (n *valueNet) chance(x []float32) float64 {
	for i := range x {
		x[i] = (x[i] - n.Mean[i]) / n.Std[i]
	}
	for l, layer := range n.W {
		next := make([]float32, len(layer))
		for i, row := range layer {
			sum := n.B[l][i]
			for j, w := range row {
				sum += w * x[j]
			}
			if l < len(n.W)-1 && sum < 0 {
				sum = 0
			}
			next[i] = sum
		}
		x = next
	}
	return 1 / (1 + math.Exp(-float64(x[0])))
}

// deckValue also knows which of one deck's own cards are in play, learned or
// in hand.
type deckValue struct {
	IDs []string `json:"ids"`
	valueNet
}

func newDeckValue(raw []byte) *deckValue {
	v := &deckValue{}
	if json.Unmarshal(raw, v) != nil || len(v.IDs) == 0 || len(v.Mean) != game.PlanningFeatureCount+2*len(v.IDs) {
		return nil
	}
	return v
}

func (v *deckValue) chance(e *game.Engine, me int) float64 {
	return v.valueNet.chance(append(e.PlanningFeatures(me), e.PlanningCards(me, v.IDs)...))
}
