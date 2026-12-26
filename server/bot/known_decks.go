package bot

import (
	_ "embed"
	"encoding/json"
	"eraofarcane/model"
)

// KnownDeck is a published deck. Look-ahead guesses hidden cards from these
// and lets Policy answer for an opponent who plays one.
type KnownDeck struct {
	Name   string   `json:"name"`
	Code   string   `json:"code"`
	Policy string   `json:"policy,omitempty"` // profile ID; empty means the generic policy
	Hero   string   `json:"-"`
	Main   []string `json:"-"`
	Skills []string `json:"-"`
	Extra  []string `json:"-"`
}

// Preconstructed lists from ArcaneDecks, each with the policy that played it
// better in measured matches.
//
//go:embed known_decks.json
var knownDecksJSON []byte

// KnownDecks holds the decks of all profiles, then the preconstructed ones.
var KnownDecks = func() []KnownDeck {
	var out, listed []KnownDeck
	for _, id := range append([]string{ProfileID, ThunderlightProfileID, DawnProfileID, DreamWaterProfileID, CorrosionProfileID, RedMoonProfileID}, PlanIDs()...) {
		if profile, err := LookupProfile(id); err == nil {
			out = append(out, KnownDeck{Name: profile.Name, Code: profile.DeckCode, Policy: id})
		}
	}
	if err := json.Unmarshal(knownDecksJSON, &listed); err != nil {
		panic("known decks: " + err.Error())
	}
	out = append(out, listed...)
	planned := map[string]string{}
	for id, plan := range plans {
		planned[plan.Code] = id
	}
	for i := range out {
		// Two original lists have a better pilot than their own profile, which
		// for the dream-water deck counts on its seat's cheaper 心海迷离.
		if id := planned[out[i].Code]; id != "" {
			out[i].Policy = id
		} else if out[i].Policy == DreamWaterProfileID {
			out[i].Policy = ""
		}
		deck, err := model.ParseDeckCode(out[i].Code)
		if err != nil {
			panic("known deck " + out[i].Name + ": " + err.Error())
		}
		out[i].Hero, out[i].Main, out[i].Skills, out[i].Extra = deck.HeroID, deck.MainDeck, deck.SkillPool, deck.ExtraDeck
	}
	return out
}()

// heroDecks holds the known decks of each hero as card sets.
var heroDecks = func() map[string][]map[string]bool {
	out := map[string][]map[string]bool{}
	for _, d := range KnownDecks {
		have := map[string]bool{}
		for _, list := range [][]string{d.Main, d.Skills, d.Extra} {
			for _, number := range list {
				have[number] = true
			}
		}
		out[d.Hero] = append(out[d.Hero], have)
	}
	return out
}()
