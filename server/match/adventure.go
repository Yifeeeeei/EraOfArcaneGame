package match

import (
	"crypto/rand"
	"encoding/hex"

	"eraofarcane/adventure"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
)

// The short-lived room credential grants access only to this battle, never
// to the journal. All fields are fixed before the room becomes discoverable.
type adventureSeat struct {
	owner    string
	deck     *model.Deck
	config   game.AdventureConfig
	first    int
	seed     int64
	complete func(string, adventure.Result)
}

func (rm *RoomManager) CreateAdventureRoom(save *adventure.Save, complete func(string, adventure.Result)) (*Room, error) {
	run := save.Run
	profile, err := bot.AdventureProfile(run.Node)
	if err != nil {
		return nil, err
	}
	enemy, err := model.ParseDeckCode(profile.DeckCode)
	if err != nil {
		return nil, err
	}
	if err = enemy.Validate(cards.PlayableCardDB); err != nil {
		return nil, err
	}
	var token [16]byte
	rand.Read(token[:])
	a := &adventureSeat{
		owner: "adv_" + hex.EncodeToString(token[:]), deck: run.Deck(), first: save.First, seed: save.Seed,
		config: game.AdventureConfig{Node: run.Node, Relics: run.Relics, Aid: run.Lamp == "aid", Hard: run.Hard,
			Oath: run.Oath, Rank: run.Rank, Lessons: run.Lessons()},
		complete: complete,
	}
	room := rm.reserveRoom(game.ModeDuel, false, "", &RoomPlayer{
		ID: "river_opponent", Name: profile.Name, Deck: enemy, IsConnected: true, IsBot: true, Ready: true, botProfile: profile.ID,
	}, a)
	if room == nil {
		return nil, ErrRoomCapacity
	}
	save.Owner, save.Room = a.owner, room.ID
	return room, nil
}

func (r *Room) IsAdventure() bool { return r.adventure != nil }

func (r *Room) AdventureOwner(id string) bool {
	return r.adventure != nil && r.adventure.owner == id
}

// Verify the reservation even if a four-digit room number has been reused.
func (rm *RoomManager) CloseAdventure(id, owner string) {
	if room := rm.GetRoom(id); room != nil && room.AdventureOwner(owner) {
		rm.removeRoom(room)
	}
}

func (r *Room) newRoomEngine() *game.Engine {
	a := r.adventure
	if a == nil {
		return game.NewEngine(r.ID, r.sendGameEvent)
	}
	var engine *game.Engine
	engine = game.NewEngineWithSeed(r.ID, func(ev game.GameEvent, slot int) {
		// Synchronous under the engine lock. Commit the result before notifying
		// either socket or disposing the room. Never re-enter a locking engine API.
		if ev.Type == "game_over" {
			st := engine.State
			res := adventure.Result{
				Node: a.config.Node, Turns: st.TurnNumber,
				Life: max(0, st.Players[0].Hero.CurrentLife), Aided: engine.AdventureAidIndex(),
			}
			res.OathUses, res.Learned = engine.AdventureGrowthResult()
			switch st.Winner {
			case 0:
				res.Result = "win"
				if ev.Data["reason"] == "surrender" {
					res.Result = "interrupted"
				}
			case 1:
				res.Result = "loss"
			default:
				res.Result = "draw"
			}
			a.complete(a.owner, res)
		}
		r.sendGameEvent(ev, slot)
	}, a.seed)
	return engine
}
