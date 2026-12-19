package main

import (
	"bytes"
	"testing"

	"eraofarcane/model"
)

func TestTerrainMarkersUseExactItemTags(t *testing.T) {
	for _, tc := range []struct {
		kind, tag string
		terrain   bool
	}{
		{model.CardTypeItem, "地形", true},
		{model.CardTypeItem, "传奇-地形", true},
		{model.CardTypeItem, "衍生-地形", true},
		{model.CardTypeItem, "地形-炼金", true},
		{model.CardTypeItem, "非地形", false},
		{model.CardTypeItem, "消耗品", false},
		{model.CardTypeCompanion, "地形", false},
	} {
		t.Run(tc.kind+"/"+tc.tag, func(t *testing.T) {
			card := model.Card{Number: "2000000", Type: tc.kind, Tag: tc.tag, Description: "地形"}
			markers := generateMarkers([]model.Card{card})
			if card.IsTerrain() != tc.terrain || bytes.Contains(markers, []byte("isTerrainCard()")) != tc.terrain {
				t.Fatalf("IsTerrain = %t, want %t, generated markers:\n%s", card.IsTerrain(), tc.terrain, markers)
			}
		})
	}
}
