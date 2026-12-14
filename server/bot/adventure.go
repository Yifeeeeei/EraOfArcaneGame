package bot

import (
	"fmt"
	"strings"

	"eraofarcane/adventure/content"
	"eraofarcane/model"
)

// Each entry is a complete encounter. The ordinary duel profile whitelist
// deliberately knows nothing about these decks. SetupAdventureGame replaces
// the legal deck hero before its normal abilities would be registered.
type encounter struct {
	hero   string
	pairs  string // two copies of each companion or equipment
	skills string // priority order, independent of the shuffled deck
}

var riverEncounters = map[string]encounter{
	"shoal": {
		hero:   "4211002",
		pairs:  "1221014 1221006 1221002 1221003 1221007 1221012 1221109 1021001 1021006 1021009 1021004 2021001 2021008 2221007 2221012",
		skills: "3221002 3221003 3221106 3221004 3221001 3221009 3221012 3221103 3221111 3221005",
	},
	"bones": {
		hero:   "4611001",
		pairs:  "1621011 1621006 1621001 1621002 1621015 1621101 1621113 1621007 1021004 1021011 1021013 1021006 1021001 2021001 2621006",
		skills: "3621008 3621001 3621004 3621013 3621007 3621003 3621005 3621006 3621014 3621109",
	},
	"echo": {
		hero:   "4611001",
		pairs:  "1621005 1621013 1621001 1621002 1621007 1621015 1621101 1621113 1021001 1021014 1021006 1021016 2021001 2621013 2621007",
		skills: "3621105 3621009 3621108 3621006 3621001 3621014 3621004 3621007 3621013 3621109",
	},
	"bridge": {
		hero:   "4611001",
		pairs:  "1621005 1621011 1621006 1621001 1621002 1621007 1621014 1621015 1621112 1021006 1021011 1021014 2021001 2621006 2621007",
		skills: "3621007 3621004 3621001 3621008 3621005 3621013 3621003 3621014 3621006 3621109",
	},
	"frost": {
		hero:   "4211002",
		pairs:  "1221004 1221008 1221007 1221014 1221003 1221103 1221012 1221009 1221106 1221109 1021006 2221004 2221007 2021001 2221108",
		skills: "3221005 3221011 3221003 3221106 3221012 3221103 3221002 3221009 3221001 3221014",
	},
	"pillars": {
		hero:   "4611001",
		pairs:  "1621015 1621101 1621106 1621001 1621002 1621007 1621011 1621014 1621112 1021011 1021014 1021006 2021004 2621007 2021013",
		skills: "3621003 3621004 3621007 3621005 3621001 3621013 3621008 3621014 3621006 3621109",
	},
	"gate": {
		hero:   "4611001",
		pairs:  "1621008 1621001 1621011 1621014 1621112 1621113 1621006 1621015 1621002 1621101 1621007 1621107 1021014 2621006 2621007",
		skills: "3621010 3621008 3621004 3621003 3621013 3621001 3621005 3621014 3621007 3621109",
	},
	"altar": {
		hero:   "4611001",
		pairs:  "1621107 1621007 1621005 1021001 1621002 1621015 1021005 1621106 1621014 1621112 1021006 1021014 2021013 2021004 2621007",
		skills: "3621005 3621011 3621004 3621007 3621109 3621001 3621008 3621014 3621006 3621013",
	},
}

func AdventureProfile(node string) (Profile, error) {
	enc, ok := riverEncounters[node]
	if !ok {
		return Profile{}, fmt.Errorf("unknown adventure encounter %q", node)
	}
	pairs := strings.Fields(enc.pairs)
	deck := model.Deck{HeroID: enc.hero, MainDeck: append(pairs, pairs...), SkillPool: strings.Fields(enc.skills)}
	return Profile{ID: "adventure-" + node, Name: content.Book.Nodes[node].Enemy, DeckCode: deck.ToDeckCode(), DeckRevision: "underground-river-v1.1"}, nil
}

func NewAdventurePolicy(node string) (*Policy, error) {
	if _, ok := riverEncounters[node]; !ok {
		return nil, fmt.Errorf("unknown adventure encounter %q", node)
	}
	p := New()
	p.encounter = node
	return p, nil
}
