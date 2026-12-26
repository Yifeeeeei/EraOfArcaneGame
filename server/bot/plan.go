package bot

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Plan is the tuned knowledge behind one look-ahead opponent. Its rules build
// on an existing profile or on the generic policy, and add no seat bonuses.
type Plan struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Code    string         `json:"code"`
	Base    string         `json:"base,omitempty"`    // profile to build on; empty means generic
	Extra   bool           `json:"extra,omitempty"`   // value cards the base earth deck does not hold; see corrosion_extra.go
	Storm   bool           `json:"storm,omitempty"`   // chain cheap attacks and quick spells; see storm.go
	Sword   int            `json:"sword,omitempty"`   // price of defending with a spell that could attack next turn; see tempo.go
	Drive   bool           `json:"drive,omitempty"`   // never end the turn while a learned spell can still attack; see tempo.go
	Purpose int            `json:"purpose,omitempty"` // learn to close a gap in defence against quick decks; see learn_purpose.go
	Patient map[string]int `json:"patient,omitempty"` // per enemy hero: attack this much later than developing
	Press   int            `json:"press,omitempty"`   // cast 破晓 into a defence at this score; see dawn_press.go
	Reserve string         `json:"reserve,omitempty"` // skill to defend with only when nothing else will do
	Spare   int            `json:"spare,omitempty"`   // let the generic rules use what the base leaves over, from this score up
	Weights []float64      `json:"weights,omitempty"` // replaces genericWeights
	Keep    map[string]int `json:"keep,omitempty"`    // opening hand points per card number
	KeepAt  int            `json:"keep_at,omitempty"` // keep a hand with this many points
	Early   map[string]int `json:"early,omitempty"`   // extra score in the first three own turns
	Late    map[string]int `json:"late,omitempty"`    // extra score afterwards

	Net   *Learned `json:"-"` // self-play weights; see learned.go
	Value []byte   `json:"-"` // position values for look-ahead; see lookahead/value.go
}

//go:embed plans
var planFiles embed.FS

// plans by profile ID. A file that does not load is a build error, not a
// condition to handle at runtime.
var plans = func() map[string]*Plan {
	out := map[string]*Plan{}
	entries, err := planFiles.ReadDir("plans")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || strings.HasSuffix(id, ".value") {
			continue
		}
		raw, _ := planFiles.ReadFile("plans/" + entry.Name())
		plan := &Plan{}
		if err := json.Unmarshal(raw, plan); err != nil || plan.ID != id {
			panic(fmt.Sprintf("AI plan %s: %v", entry.Name(), err))
		}
		if raw, err := planFiles.ReadFile("plans/" + id + ".weights.gz"); err == nil {
			if plan.Net, err = unpackLearned(raw); err != nil {
				panic(fmt.Sprintf("AI plan %s: %v", id, err))
			}
		}
		plan.Value, _ = planFiles.ReadFile("plans/" + id + ".value.json")
		out[id] = plan
	}
	return out
}()

func unpackLearned(raw []byte) (*Learned, error) {
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if raw, err = io.ReadAll(z); err != nil {
		return nil, err
	}
	return readLearned(raw)
}

// PlanFor returns the plan of a look-ahead profile, or nil for the others.
func PlanFor(id string) *Plan { return plans[id] }

// PlanIDs lists the look-ahead profiles in a fixed order.
func PlanIDs() []string {
	ids := make([]string, 0, len(plans))
	for id := range plans {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (plan *Plan) profile() Profile {
	return Profile{ID: plan.ID, Name: plan.Name + "（推演）", DeckCode: plan.Code, DeckRevision: planRevision}
}

// planRevision names this set of decks, plans and weights in match records.
const planRevision = "lookahead-2026-12"

// NewPlanned plays a plan's rules without looking ahead.
func NewPlanned(plan *Plan) *Policy {
	p := NewGeneric()
	if plan.Base != "" {
		p = NewRefined(plan.Base)
	}
	p.plan, p.net = plan, plan.Net
	return p
}

// NewRefined plays an existing profile with the shared refinements. Look-ahead
// uses it to answer for an opponent; the profile's own matches do not.
func NewRefined(id string) *Policy {
	p, err := NewForProfile(id)
	if err != nil {
		return NewGeneric()
	}
	p.refined = true
	return p
}
