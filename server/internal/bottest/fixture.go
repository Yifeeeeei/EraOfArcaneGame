package bottest

import "eraofarcane/model"

const ProfileID = "royal-fire-aggro-v1"
const ThunderlightProfileID = "royal-thunderlight-midrange-v1"
const DawnProfileID = "royal-dawn-light-v1"
const DreamWaterProfileID = "royal-dream-water-v1"
const CorrosionProfileID = "royal-corrosion-earth-v1"
const RedMoonProfileID = "royal-red-moon-v1"

// Synthetic neutral test deck plus one Royal Conflict skill for pack checks.
// The official opponent decks are tested only in the plugin repository.
const DeckCode = "4111002 // 1021001 1021001 1021002 1021002 1021004 1021004 1021005 1021005 1021006 1021006 1021007 1021007 1021008 1021008 1021009 1021009 1021010 1021010 1021011 1021011 1021012 1021012 1021013 1021013 1021014 1021014 1021015 1021015 1021016 1021016 // 3121109 3021008 3021009 3021001 3021002 3021003 3021004 3021005 3021006 3021007"

func Deck() (*model.Deck, error) { return model.ParseDeckCode(DeckCode) }

func Fixture(id string) (string, *model.Deck) {
	d, err := Deck()
	if err != nil {
		panic(err)
	}
	name := "Test " + id
	switch id {
	case ThunderlightProfileID:
		d.HeroID = "4311101"
		name = "雷光气 · 索兰德"
	case DawnProfileID:
		d.HeroID = "4511003"
	case DreamWaterProfileID:
		d.HeroID = "4211002"
		d.SkillPool[0] = "3211101"
	case CorrosionProfileID:
		d.HeroID = "4411101"
		d.SkillPool[0] = "3411102"
	case RedMoonProfileID:
		d.HeroID = "4611101"
		d.SkillPool[0] = "3611101"
	}
	return name, d
}
