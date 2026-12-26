// Package bot contains deterministic player policies, independent of rooms,
// WebSockets and the engine's private mutable state.
package bot

import (
	"eraofarcane/game"
	"eraofarcane/model"
	"fmt"
)

const ProfileID = "royal-fire-aggro-v1"
const Name = "快攻火 · 维兰德"
const DeckRevision = "a55230c8b87f24066575abe2fa2be870680b03d2"

// Pinned ArcaneDecks/decks/王权纷争/快攻火.json. Changing this deck requires
// reviewing the matching policy, not fetching a remote list at runtime.
const DeckCode = "4111002 // 1021001 1021001 1111001 1111103 1121001 1121001 1121012 1121012 1121014 1121014 1121108 1121108 1121110 1121111 1121111 1121112 2021107 2111002 2121001 2121001 2121002 2121002 2121003 2121004 2121006 2121014 2121014 2121111 1011103 1121109 // 3021006 3121001 3121002 3121003 3121007 3121008 3121015 3121105 3121107 3121109 // 3101001"

func Deck() (*model.Deck, error) { return model.ParseDeckCode(DeckCode) }

const ThunderlightProfileID = "royal-thunderlight-midrange-v1"
const ThunderlightDeckRevision = DeckRevision
const ThunderlightDeckCode = "4311101 // 1021001 1021001 1021016 1021016 1311001 1321002 1321002 1321003 1321003 1321006 1321006 1321010 1321011 1321011 1321102 1321102 1321110 1321110 1321111 2021101 2021101 2021104 2021104 2021105 2321101 2321103 2321103 2321104 2321105 2321105 // 3021008 3321002 3321003 3321004 3321006 3321013 3321103 3321106 3021101 3521105 //"

const DawnProfileID = "royal-dawn-light-v1"
const DawnDeckRevision = DeckRevision
const DawnDeckCode = "4511003 // 1511002 1511003 1511101 1511103 1521002 1521005 1521005 1521006 1521006 1521011 1521012 1521012 1521015 1521015 1521102 1521102 1521103 1521103 1521107 1521107 1521113 1521113 1521114 2511001 2521002 2521005 2521101 2521101 2521104 2521110 // 3511010 3521001 3521003 3521006 3521007 3521011 3521013 3521014 3521101 3521103 // 1501001 3501001"

const DreamWaterProfileID = "royal-dream-water-v1"
const DreamWaterDeckRevision = DeckRevision
const DreamWaterDeckCode = "4211002 // 1021007 1211001 1211102 1211103 1221001 1221001 1221007 1221007 1221010 1221010 1221011 1221012 1221012 1221014 1221014 1221104 1221112 1221112 1221115 2021003 2021101 2021101 2211001 2221001 2221001 2221007 2221014 2221101 2221101 2221107 // 3211101 3221002 3221003 3221007 3221008 3221101 3221102 3221103 3221108 3221109 // 2201101 2201102 2201103 3201001"

const CorrosionProfileID = "royal-corrosion-earth-v1"
const CorrosionDeckRevision = DeckRevision
const CorrosionDeckCode = "4411101 // 1421010 1421010 1421014 1421014 1421102 1421102 1421103 1421103 1421104 1421105 1421105 1421106 1421106 1421107 1421107 1421108 1421108 2411101 2421007 2421102 2421104 2421105 2421105 2421107 2421108 2421109 2411102 2421112 1421115 1421003 // 3421004 3421011 3421012 3421101 3421103 3421104 3421105 3421106 3411102 3421003 // 1401101"

const RedMoonProfileID = "royal-red-moon-v1"
const RedMoonDeckRevision = DeckRevision
const RedMoonDeckCode = "4611101 // 1021014 1611001 1611101 1611102 1611103 1621001 1621002 1621002 1621003 1621008 1621008 1621009 1621009 1621011 1621011 1621012 1621101 1621101 1621108 1621109 1621109 1621110 1621111 1621113 1621113 2611002 2621012 2621101 2621101 2621105 // 3021004 3611101 3621002 3621003 3621007 3621013 3621101 3621104 3621106 3621107 // 1601101 3601101"

type Profile struct {
	ID, Name, DeckCode, DeckRevision string
}

func LookupProfile(id string) (Profile, error) {
	switch id {
	case "", ProfileID:
		return Profile{ProfileID, Name, DeckCode, DeckRevision}, nil
	case ThunderlightProfileID:
		return Profile{ThunderlightProfileID, "雷光气 · 索兰德", ThunderlightDeckCode, ThunderlightDeckRevision}, nil
	case DawnProfileID:
		return Profile{DawnProfileID, "破晓光 · 蕾曦娅", DawnDeckCode, DawnDeckRevision}, nil
	case DreamWaterProfileID:
		return Profile{DreamWaterProfileID, "幻梦水 · 沃尔波特（强化）", DreamWaterDeckCode, DreamWaterDeckRevision}, nil
	case CorrosionProfileID:
		return Profile{CorrosionProfileID, "腐蚀地 · 杰德（强化）", CorrosionDeckCode, CorrosionDeckRevision}, nil
	case RedMoonProfileID:
		return Profile{RedMoonProfileID, "红月暗 · 休伯特（强化）", RedMoonDeckCode, RedMoonDeckRevision}, nil
	default:
		if plan := plans[id]; plan != nil {
			return plan.profile(), nil
		}
		return Profile{}, fmt.Errorf("unknown AI profile")
	}
}

// EnhancementForProfile maps the server-selected opponent to its seat rules.
// Choosing the same deck in a human seat never grants these adjustments.
func EnhancementForProfile(id string) game.BotEnhancement {
	switch id {
	case CorrosionProfileID:
		return game.BotCorrosion
	case RedMoonProfileID:
		return game.BotRedMoon
	}
	return ""
}

func NewForProfile(id string) (*Policy, error) {
	profile, err := LookupProfile(id)
	if err != nil {
		return nil, err
	}
	if plan := plans[profile.ID]; plan != nil {
		return NewPlanned(plan), nil
	}
	p := New()
	p.profile = profile.ID
	return p, nil
}
