// Command sync-preconstructed-decks imports official recipes without changing them.
// Run from server/:
// go run ./cmd/sync-preconstructed-decks -revision <ArcaneDecks commit>
// An existing checkout can be read with -source ../../ArcaneDecks/index.json.
// Use -override <recipe ID>=<deck file> for local edits awaiting publication.
// Maintain player-facing ratings and tips by full recipe ID in guides.json.
package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"eraofarcane/cards"
	"eraofarcane/model"
)

const repository = "https://github.com/Yifeeeeei/ArcaneDecks"

//go:embed guides.json
var guideData []byte

type playGuide struct {
	Stars int    `json:"stars,omitempty"`
	Guide string `json:"guide,omitempty"`
}

type recipe struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Version  []string `json:"version"`
	DeckCode string   `json:"deckCode"`
	Reason   string   `json:"reason,omitempty"`
	playGuide
}

type catalog struct {
	Source         string   `json:"source"`
	Revision       string   `json:"revision"`
	LocalOverrides []string `json:"localOverrides,omitempty"`
	Decks          []recipe `json:"decks"`
	Unavailable    []recipe `json:"unavailable"`
}

func supported(r recipe) bool {
	if len(r.Version) == 0 {
		return false
	}
	for _, version := range r.Version {
		if !cards.IsSupportedVersion(version) {
			return false
		}
	}
	return true
}

func selectRecipes(raw []byte, revision string, overrides map[string]recipe) (catalog, error) {
	var index struct {
		Decks []recipe `json:"decks"`
	}
	if err := json.Unmarshal(raw, &index); err != nil {
		return catalog{}, err
	}
	var guides map[string]playGuide
	if err := json.Unmarshal(guideData, &guides); err != nil {
		return catalog{}, fmt.Errorf("read guides.json: %w", err)
	}
	result := catalog{Source: repository, Revision: revision, Decks: []recipe{}, Unavailable: []recipe{}}
	seen := map[string]bool{}
	for _, r := range index.Decks {
		if !supported(r) {
			continue
		}
		if r.ID == "" || r.Name == "" || seen[r.ID] {
			return catalog{}, fmt.Errorf("missing or duplicate recipe identity: %q", r.ID)
		}
		seen[r.ID] = true
		// Names can repeat across expansions. Never inherit advice from a
		// different build or from fields supplied by the external index.
		r.playGuide = guides[r.ID]
		if local, ok := overrides[r.ID]; ok {
			if local.Name != r.Name || !slices.Equal(local.Version, r.Version) || strings.TrimSpace(local.DeckCode) == "" {
				return catalog{}, fmt.Errorf("local override does not match the indexed recipe: %q", r.ID)
			}
			r.DeckCode = local.DeckCode
			result.LocalOverrides = append(result.LocalOverrides, r.ID)
		}
		deck, err := model.ParseDeckCode(r.DeckCode)
		if err == nil {
			err = deck.Validate(cards.PlayableCardDB)
		}
		if err != nil {
			r.Reason = err.Error()
			result.Unavailable = append(result.Unavailable, r)
		} else {
			r.Reason = ""
			result.Decks = append(result.Decks, r)
		}
	}
	for id := range overrides {
		if !seen[id] {
			return catalog{}, fmt.Errorf("local override has no supported indexed recipe: %q", id)
		}
	}
	if len(result.Decks) == 0 {
		return catalog{}, fmt.Errorf("no supported, legal recipes found")
	}
	return result, nil
}

func run() error {
	revision := flag.String("revision", "", "exact 40-character ArcaneDecks index commit (required)")
	source := flag.String("source", "", "optional local index.json; otherwise download the pinned commit")
	output := flag.String("output", "../web/assets/preconstructed-decks.json", "output snapshot")
	overrides := map[string]recipe{}
	flag.Func("override", "local recipe override as ID=path (repeatable)", func(value string) error {
		id, path, ok := strings.Cut(value, "=")
		if _, duplicate := overrides[id]; !ok || id == "" || path == "" || duplicate {
			return fmt.Errorf("expected one ID=path per local recipe")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var local recipe
		if err := json.Unmarshal(raw, &local); err != nil {
			return fmt.Errorf("read local recipe %q: %w", id, err)
		}
		overrides[id] = local
		return nil
	})
	flag.Parse()
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(*revision) {
		return fmt.Errorf("-revision must be a full commit hash")
	}
	var raw []byte
	var err error
	if *source != "" {
		raw, err = os.ReadFile(*source)
	} else {
		client := &http.Client{Timeout: 30 * time.Second}
		var response *http.Response
		response, err = client.Get("https://raw.githubusercontent.com/Yifeeeeei/ArcaneDecks/" + *revision + "/index.json")
		if err == nil {
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				return fmt.Errorf("download index: %s", response.Status)
			}
			raw, err = io.ReadAll(io.LimitReader(response.Body, 4<<20))
		}
	}
	if err != nil {
		return err
	}
	if err := cards.LoadCards(); err != nil {
		return err
	}
	result, err := selectRecipes(raw, *revision, overrides)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*output, append(encoded, '\n'), 0644); err != nil {
		return err
	}
	fmt.Printf("Imported %d legal recipes; %d need upstream corrections.\n", len(result.Decks), len(result.Unavailable))
	for _, r := range result.Decks {
		if !r.playGuide.valid() {
			fmt.Printf("  Missing rating or tip in guides.json: %s\n", r.ID)
		}
	}
	if len(result.LocalOverrides) > 0 {
		fmt.Printf("Local overrides: %s\n", strings.Join(result.LocalOverrides, ", "))
	}
	for _, r := range result.Unavailable {
		fmt.Printf("  %s: %s\n", r.ID, r.Reason)
	}
	return nil
}

func (g playGuide) valid() bool {
	return g.Stars >= 1 && g.Stars <= 5 && strings.TrimSpace(g.Guide) != ""
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
