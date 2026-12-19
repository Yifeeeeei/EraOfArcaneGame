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
func AdventureProfile(node string) (Profile, error) {
	enc, ok := content.Book.Foes[node]
	volume := content.ByNode(node)
	if !ok || volume == nil {
		return Profile{}, fmt.Errorf("unknown adventure encounter %q", node)
	}
	pairs := strings.Fields(enc.Pairs)
	deck := model.Deck{HeroID: enc.Hero, MainDeck: append(pairs, pairs...), SkillPool: strings.Fields(enc.Skills)}
	revision := volume.Journey.ID + "-v1"
	if volume.Journey.ID == "river" {
		revision = "underground-river-v1.1"
	}
	return Profile{ID: "adventure-" + node, Name: content.Book.Nodes[node].Enemy, DeckCode: deck.ToDeckCode(), DeckRevision: revision}, nil
}

func NewAdventurePolicy(node string) (*Policy, error) {
	enc, ok := content.Book.Foes[node]
	if !ok || content.ByNode(node) == nil {
		return nil, fmt.Errorf("unknown adventure encounter %q", node)
	}
	p := New()
	p.encounter = node
	pairs := strings.Fields(enc.Pairs)
	p.opening = pairs[:min(3, len(pairs))]
	p.learnOrder = strings.Fields(enc.Skills)
	return p, nil
}
