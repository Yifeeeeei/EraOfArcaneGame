package match

import (
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var (
	ErrRoomNumberTaken  = errors.New("这个房间号已被使用，请换一个或留空随机分配")
	TurnDurations       = []int{0, 60, 90, 120, 180, 300}
	DisconnectDurations = []int{0, 30, 60, 90, 120, 180, 300}
)

// RoomOptions is resolved before publication and immutable for the room's lifetime.
type RoomOptions struct {
	Version           string `json:"version"`
	TurnSeconds       int    `json:"turn_seconds"`
	DisconnectSeconds int    `json:"disconnect_seconds"`
}

// Omitted disconnect limits preserve the existing 2v2 grace period. An explicit
// zero opts out of the disconnect timer in either multiplayer mode.
type RoomRequest struct {
	RoomID            string         `json:"room_id"`
	Mode              game.MatchMode `json:"mode"`
	Version           string         `json:"version"`
	TurnSeconds       int            `json:"turn_seconds"`
	DisconnectSeconds *int           `json:"disconnect_seconds"`
}

func defaultRoomOptions(mode game.MatchMode) RoomOptions {
	o := RoomOptions{Version: cards.SupportedVersionNames[len(cards.SupportedVersionNames)-1]}
	if mode == game.ModeTeams {
		o.DisconnectSeconds = 90
	}
	return o
}

func (rm *RoomManager) CreateMultiplayerRoom(req RoomRequest, testMode bool) (*Room, error) {
	if req.Mode == "" {
		req.Mode = game.ModeDuel
	}
	if req.Mode != game.ModeDuel && req.Mode != game.ModeTeams {
		return nil, fmt.Errorf("invalid room mode")
	}
	if req.RoomID != "" {
		n, err := strconv.Atoi(req.RoomID)
		if err != nil || len(req.RoomID) != 4 || n < 1000 {
			return nil, fmt.Errorf("房间号须为 1000 至 9999 的四位数字，或留空随机分配")
		}
	}
	o := defaultRoomOptions(req.Mode)
	if req.Version != "" {
		if len(RoomVersions(req.Version)) == 0 {
			return nil, fmt.Errorf("不支持的游戏版本")
		}
		o.Version = req.Version
	}
	o.TurnSeconds = req.TurnSeconds
	if req.DisconnectSeconds != nil {
		o.DisconnectSeconds = *req.DisconnectSeconds
	}
	if !slices.Contains(TurnDurations, o.TurnSeconds) {
		return nil, fmt.Errorf("请选择有效的回合时限")
	}
	if !slices.Contains(DisconnectDurations, o.DisconnectSeconds) {
		return nil, fmt.Errorf("请选择有效的断线时限")
	}
	return rm.registerRoom(&Room{ID: req.RoomID, Mode: req.Mode, TestMode: testMode, Options: o})
}

// RoomVersions returns the read-only prefix of the ordered release list.
// The empty selection means all currently supported releases.
func RoomVersions(version string) []string {
	versions := cards.SupportedVersionNames
	if version == "" {
		return versions
	}
	return versions[:slices.Index(versions, version)+1]
}

// ValidateDeckVersion supplements normal deck construction checks, including
// cards in the optional extra deck.
func ValidateDeckVersion(deck *model.Deck, version string) error {
	allowed := RoomVersions(version)
	if len(allowed) == 0 {
		return fmt.Errorf("不支持的游戏版本")
	}
	if len(allowed) == len(cards.SupportedVersionNames) {
		return nil
	}
	if deck == nil {
		return fmt.Errorf("请选择卡组")
	}
	for _, zone := range [][]string{{deck.HeroID}, deck.MainDeck, deck.SkillPool, deck.ExtraDeck} {
		for _, id := range zone {
			card := cards.PlayableCardDB[id]
			if card == nil {
				return fmt.Errorf("卡组中含有未知卡牌 %s", id)
			}
			if !slices.Contains(allowed, card.VersionName) {
				return fmt.Errorf("房间仅允许%s，卡组中的「%s」属于%s，请更换卡组", strings.Join(allowed, "、"), card.Name, card.VersionName)
			}
		}
	}
	return nil
}
