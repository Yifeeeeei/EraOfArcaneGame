// Package content provides shared campaign data to the run manager, engine,
// bot and map. Only the public part of each volume goes to the browser.
package content

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed *.json
var files embed.FS

type Node struct {
	Name, Enemy, Element, Gift, Art, Description  string
	HP, Blades, Load                              int
	Hazard, HazardText, Ember, EmberText, Support string
	Gifts                                         []string
	Every, From                                   int
}
type Pack struct {
	Name, Text, Art   string
	Cards, Guaranteed []string
}
type Relic struct{ Name, Text string }
type Foe struct {
	Hero, Pairs, Skills, Strategy, Threat string
	Cards                                 []string
}
type Journey struct {
	ID, Title, HeroName, Starter, Tide, Variant string
	Districts, Detours                          []string
	Path, PackGroups, RelicGroups               [][]string
}
type Catalogue struct {
	Journey Journey
	Nodes   map[string]Node
	Packs   map[string]Pack
	Relics  map[string]Relic
	Foes    map[string]Foe
	public  []byte
}

var (
	Book    = Catalogue{Nodes: map[string]Node{}, Packs: map[string]Pack{}, Relics: map[string]Relic{}}
	Volumes = map[string]*Catalogue{}
	byNode  = map[string]*Catalogue{}
)

func ByNode(id string) *Catalogue { return byNode[id] }
func Volume(id string) *Catalogue {
	if id == "" {
		id = "river"
	}
	return Volumes[id]
}
func (v *Catalogue) Public() []byte { return v.public }

func decode(file string, dst any) []byte {
	b, err := files.ReadFile(file)
	if err != nil {
		panic(err)
	}
	if err = json.Unmarshal(b, dst); err != nil {
		panic(fmt.Sprintf("%s: %v", file, err))
	}
	return b
}
func init() {
	decode("foes.json", &Book.Foes)
	for _, file := range []string{"book.json", "crown.json", "moon.json"} {
		v := &Catalogue{}
		raw := decode(file, v)
		// Preserve authored map coordinates and prose without maintaining a second
		// set of Go fields for presentation. Publish only the featured enemy cards.
		var page map[string]any
		if err := json.Unmarshal(raw, &page); err != nil {
			panic(err)
		}
		nodes := page["nodes"].(map[string]any)
		for id, n := range v.Nodes {
			if byNode[id] != nil {
				panic("duplicate location " + id)
			}
			byNode[id] = v
			Book.Nodes[id] = n
			obj := nodes[id].(map[string]any)
			obj["cards"] = Book.Foes[id].Cards
			obj["threat"] = Book.Foes[id].Threat
		}
		for id, p := range v.Packs {
			Book.Packs[id] = p
		}
		for id, r := range v.Relics {
			Book.Relics[id] = r
		}
		b, err := json.Marshal(page)
		if err != nil {
			panic(err)
		}
		v.public = b
		Volumes[v.Journey.ID] = v
	}
}
