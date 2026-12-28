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
const DeckRevision = "536655b61b55e18ac9357b8feefff60b56e52e51"

// Pinned ArcaneDecks/decks/王权纷争/快攻火.json. Changing this deck requires
// reviewing the matching policy, not fetching a remote list at runtime.
const DeckCode = "4111002 // 1021001 1021001 1111001 1111103 1121001 1121001 1121012 1121012 1121014 1121014 1121108 1121108 1121110 1121111 1121111 1121112 2021107 2111002 2121001 2121001 2121002 2121002 2121003 2121004 2121006 2121014 2121014 2121111 1011103 1121109 // 3021006 3121001 3121002 3121003 3121007 3121008 3121015 3121105 3121107 3121109 // 3101001"

func Deck() (*model.Deck, error) { return model.ParseDeckCode(DeckCode) }

const ThunderlightProfileID = "royal-thunderlight-midrange-v1"
const ThunderlightDeckRevision = DeckRevision
const ThunderlightDeckCode = "4311101 // 1021001 1021001 1021016 1021016 1311001 1321002 1321002 1321003 1321003 1321006 1321006 1321010 1321011 1321011 1321102 1321102 1321110 1321110 1321111 2021101 2021101 2021104 2021104 2021105 2321101 2321103 2321103 2321104 2321105 2321105 // 3021008 3321002 3321003 3321004 3321006 3321013 3321103 3321106 3021101 3521105 //"

const DawnProfileID = "royal-dawn-light-v1"

// ArcaneDecks/decks/王权纷争/破晓光.json
const DawnDeckRevision = DeckRevision
const DawnDeckCode = "4511003 // 1511002 1511003 1511101 1521005 1521005 1521006 1521006 1521011 1521012 1521012 1521015 1521015 1521102 1521102 1521103 1521103 1521107 1521107 1521113 1521113 2511001 2521002 2521005 2521101 2521101 2521104 2521110 1521011 2521010 2521112 // 3511010 3521001 3521003 3521006 3521007 3521011 3521013 3521014 3521103 3521106 // 1501001 3501001"

const DreamWaterProfileID = "royal-dream-water-v1"
const DreamWaterDeckRevision = DeckRevision
const DreamWaterDeckCode = "4211002 // 1021007 1211001 1211102 1211103 1221001 1221001 1221007 1221007 1221010 1221010 1221011 1221012 1221012 1221014 1221014 1221104 1221112 1221112 1221115 2021003 2021101 2021101 2211001 2221001 2221001 2221007 2221014 2221101 2221101 2221107 // 3211101 3221002 3221003 3221007 3221008 3221101 3221102 3221103 3221108 3221109 // 2201101 2201102 2201103 3201001"

const CorrosionProfileID = "royal-corrosion-earth-v1"
const CorrosionDeckRevision = DeckRevision
const CorrosionDeckCode = "4411101 // 1421010 1421010 1421014 1421014 1421102 1421102 1421103 1421103 1421104 1421105 1421105 1421106 1421106 1421107 1421107 1421108 1421108 2411101 2421007 2421102 2421104 2421105 2421105 2421107 2421108 2421109 2411102 2421112 1421115 1421003 // 3421004 3421011 3421012 3421101 3421103 3421104 3421105 3421106 3411102 3421003 // 1401101"

const RedMoonProfileID = "royal-red-moon-v1"
const RedMoonDeckRevision = DeckRevision
const RedMoonDeckCode = "4611101 // 1021014 1611001 1611101 1611102 1611103 1621001 1621002 1621002 1621003 1621008 1621008 1621009 1621009 1621011 1621011 1621012 1621101 1621101 1621108 1621109 1621109 1621110 1621111 1621113 1621113 2611002 2621012 2621101 2621101 2621105 // 3021004 3611101 3621002 3621003 3621007 3621013 3621101 3621104 3621106 3621107 // 1601101 3601101"

const AirAggroProfileID = "royal-air-aggro-v1"
const AirAggroDeckCode = "4311001 // 1011002 1011103 1021001 1021001 1021106 1021106 1321002 1321002 1321003 1321003 1321005 1321005 1321006 1321010 1321010 1321102 1321102 1321108 1321108 1321110 1321110 1321113 2021101 2021101 2321006 2321006 2321007 2321103 2321103 1311101 // 3321001 3321002 3321003 3321005 3321007 3321013 3321101 3321108 3321110 3321102 // 2001102"

const BigEarthProfileID = "royal-big-earth-v1"
const BigEarthDeckCode = "4411003 // 1011003 1421003 1421003 1421005 1421005 1421010 1421010 1421013 1421013 1421014 1421014 1421015 1421015 1421104 1421105 1421105 1421106 1421106 1421108 1421108 2421002 2421002 2421003 2421006 2421010 2421014 2421105 2421105 2421112 2421112 // 3021004 3421003 3421004 3421005 3421011 3421012 3421013 3421101 3421103 3421104 // 1401101 3001002"

const TournamentFireProfileID = "tournament-fire-v1"
const TournamentFireDeckCode = "4111003 // 1011002 1021001 1021001 1111001 1121001 1121001 1121002 1121002 1121007 1121014 1121014 1121108 1121108 1121112 1121112 2021003 2121001 2121001 2121003 2121003 2121011 2121011 2121107 2121110 2121110 2121111 1121109 2121112 2111002 1121006 // 3111102 3121001 3121002 3121003 3121004 3121007 3121015 3121103 3121107 3121012 // 3101001"

type Profile struct {
	ID, Name, DeckCode, DeckRevision string
}

// Profiles returns a fresh copy in stable display order. Adventure policies
// and tutorial controllers are never available as room opponents.
func Profiles() []Profile {
	return []Profile{
		{ProfileID, Name, DeckCode, DeckRevision},
		{ThunderlightProfileID, "雷光气 · 索兰德", ThunderlightDeckCode, ThunderlightDeckRevision},
		{DawnProfileID, "破晓光 · 蕾曦娅", DawnDeckCode, DawnDeckRevision},
		{DreamWaterProfileID, "幻梦水 · 沃尔波特（强化）", DreamWaterDeckCode, DreamWaterDeckRevision},
		{CorrosionProfileID, "腐蚀地 · 杰德（强化）", CorrosionDeckCode, CorrosionDeckRevision},
		{RedMoonProfileID, "红月暗 · 休伯特（强化）", RedMoonDeckCode, RedMoonDeckRevision},
		{AirAggroProfileID, "快攻气 · 肃", AirAggroDeckCode, DeckRevision},
		{BigEarthProfileID, "大哥地 · 麦吉教授", BigEarthDeckCode, DeckRevision},
		{TournamentFireProfileID, "原火焚天 · 梵天", TournamentFireDeckCode, DeckRevision},
	}
}

func LookupProfile(id string) (Profile, error) {
	if id == "" {
		id = ProfileID
	}
	for _, profile := range Profiles() {
		if profile.ID == id {
			return profile, nil
		}
	}
	return Profile{}, fmt.Errorf("unknown AI profile")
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
	p := New()
	p.profile = profile.ID
	return p, nil
}
