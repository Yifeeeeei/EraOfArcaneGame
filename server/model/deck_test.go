package model_test

import (
	"eraofarcane/cards"
	"eraofarcane/model"
	"slices"
	"sort"
	"testing"
)

func validConstruction(t *testing.T) *model.Deck {
	t.Helper()
	if err := cards.LoadCards(); err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for key := range cards.PlayableCardDB {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	d := &model.Deck{HeroID: "4011001", ExtraDeck: []string{"1501001"}}
	for _, key := range keys {
		c := cards.PlayableCardDB[key]
		if c.HasTag("传奇") || c.IsDerived() {
			continue
		}
		if (c.IsCompanion() || c.IsItem()) && len(d.MainDeck) < 30 {
			d.MainDeck = append(d.MainDeck, key, key)
		}
		if c.IsSkill() && len(d.SkillPool) < 10 {
			d.SkillPool = append(d.SkillPool, key)
		}
	}
	return d
}

func TestConstructionRestrictions166(t *testing.T) {
	for _, scenario := range []string{"valid", "legendary_pair", "legendary_skills", "derived_main", "derived_skill"} {
		t.Run(scenario, func(t *testing.T) {
			d := validConstruction(t)
			switch scenario {
			case "legendary_pair":
				d.MainDeck[0], d.MainDeck[1] = "1011001", "1011001"
			case "legendary_skills":
				d.SkillPool[0], d.SkillPool[1] = "3011101", "3111101"
			case "derived_main":
				d.MainDeck[0] = "1501001"
			case "derived_skill":
				d.SkillPool[0] = "3201002"
			}
			err := d.Validate(cards.PlayableCardDB)
			if (err == nil) != (scenario == "valid") {
				t.Fatalf("scenario %s: %v", scenario, err)
			}
		})
	}
}

func TestDecemberExtraDeckPreservesCurrentNumbers(t *testing.T) {
	deck := validConstruction(t)
	deck.MainDeck[0] = "1021115"
	deck.ExtraDeck = []string{"2001101", "2001102"}
	parsed, err := model.ParseDeckCode(deck.ToDeckCode())
	if err != nil {
		t.Fatal(err)
	}
	if err := parsed.Validate(cards.PlayableCardDB); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(parsed.ExtraDeck, deck.ExtraDeck) {
		t.Fatalf("extra deck numbers changed: %v", parsed.ExtraDeck)
	}
}

func TestComposerDerivedNumbers(t *testing.T) {
	d := validConstruction(t)
	for id, c := range cards.PlayableCardDB {
		if len(id) != 7 || c.Number != id || (id[0] == '4') != c.IsHero() || c.IsDerived() != c.HasTag("衍生") {
			t.Errorf("card %s: check number, type %s and tag %q", id, c.Type, c.Tag)
		}
	}
	for _, tc := range []struct {
		id, tag string
		want    bool
	}{
		{"1501001", "", true}, {"1021001", "衍生", false}, {"4001001", "衍生", false}, {"", "", false},
	} {
		c := model.Card{Number: tc.id, Tag: tc.tag}
		if c.IsDerived() != tc.want {
			t.Errorf("derived classification: %q", tc.id)
		}
	}
	for _, id := range []string{"4011001", "1021001", "3321002", "9999999", "1909999"} {
		d.ExtraDeck = []string{"1501001", id}
		if d.Validate(cards.PlayableCardDB) == nil {
			t.Errorf("extra zone accepted %s", id)
		}
	}
	d.ExtraDeck = []string{"1501001", "3201002", "2001101"}
	if err := d.Validate(cards.PlayableCardDB); err != nil {
		t.Fatal(err)
	}
}
