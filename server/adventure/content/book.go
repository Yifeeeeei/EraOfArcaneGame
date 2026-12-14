// Package content provides the same read-only campaign data to the map,
// match engine and AI. Loading it does not initialize the playable card DB.
package content

import (
	_ "embed"
	"encoding/json"
)

//go:embed book.json
var BookJSON []byte

type Node struct {
	Style, Rule, HardRule                        string
	Name, Enemy, Element, Gift, Art, Description string
	HP, Blades                                   int
}

type Pack struct {
	Name, Text string
	Cards, Out []string
}

type Catalogue struct {
	Oaths map[string]struct {
		Name, Ally    string
		Levels, Packs []string
	}
	Nodes  map[string]Node
	Packs  map[string]Pack
	Relics map[string]struct{ Name, Text string }
}

var Book Catalogue

func init() {
	if err := json.Unmarshal(BookJSON, &Book); err != nil {
		panic(err)
	}
}
