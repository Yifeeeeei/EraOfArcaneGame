// Package adventure owns the campaign between matches. Its card numbers always
// refer to printed cards. In-match replacements, effects and objects stay in game.
package adventure

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"eraofarcane/adventure/content"
	"eraofarcane/cards"
	"eraofarcane/model"
)

type Progress struct {
	Runs    int      `json:"runs"`
	Wins    int      `json:"wins"`
	Visited []string `json:"visited"`
	Endings []string `json:"endings"`
	Relics  []string `json:"relics"`
	Packs   []string `json:"packs"`
}

type Result struct {
	Node   string `json:"node"`
	Result string `json:"result"`
	Turns  int    `json:"turns"`
	Life   int    `json:"life"`
	Aided  int    `json:"aided"`
}

type Run struct {
	Variant  string              `json:"variant,omitempty"`
	Journey  string              `json:"journey"`
	Revision uint64              `json:"revision"`
	Stage    string              `json:"stage"`
	Hard     bool                `json:"hard"`
	Route    []string            `json:"route"`
	Choices  []string            `json:"choices"`
	Node     string              `json:"node"`
	Hero     string              `json:"hero"`
	Main     []string            `json:"main"`
	Skills   []string            `json:"skills"`
	Bag      []string            `json:"bag"`
	Relics   []string            `json:"relics"`
	Packs    []string            `json:"packs"`
	Offers   []string            `json:"offers"`
	Rolls    map[string][]string `json:"rolls,omitempty"`
	Lamp     string              `json:"lamp"`
	Last     *Result             `json:"last"`
	Book     Progress            `json:"book"`
}

// Save is server-only. Never send its random seed or battle credentials in a run view.
type Save struct {
	Battle      *BattleLog
	Run         Run
	Room, Owner string
	Seed        int64
	First       int
	Later       []string
}

type Action struct {
	Journey  string   `json:"journey"`
	Action   string   `json:"action"`
	Revision uint64   `json:"revision"`
	Hard     bool     `json:"hard"`
	Node     string   `json:"node"`
	ID       string   `json:"id"`
	Aid      bool     `json:"aid"`
	Main     []string `json:"main"`
	Skills   []string `json:"skills"`
}

func randomSeed() int64 {
	var data [8]byte
	rand.Read(data[:])
	return int64(binary.LittleEndian.Uint64(data[:]))
}

func (s *Save) start(j content.Journey, hard bool) error {
	deck, err := model.ParseDeckCode(j.Starter)
	if err != nil {
		return err
	}
	if err = deck.Validate(cards.PlayableCardDB); err != nil {
		return err
	}
	// The seed shuffles positions. Start in the same order used by camp,
	// without sorting Run.Deck() when replaying an existing battle.
	slices.Sort(deck.MainDeck)
	slices.Sort(deck.SkillPool)
	book := s.Run.Book
	if book.Runs == 0 {
		book = Progress{Visited: []string{}, Endings: []string{}, Relics: []string{}, Packs: []string{}}
	}
	book.Runs++
	s.Run = Run{
		Revision: s.Run.Revision, Stage: "map", Hard: hard, Lamp: "lit", Book: book,
		Journey: j.ID, Variant: j.Variant, Choices: slices.Clone(j.Path[0]), Route: []string{},
		Hero: deck.HeroID, Main: deck.MainDeck, Skills: deck.SkillPool,
		Bag: []string{}, Relics: []string{}, Packs: []string{}, Offers: []string{},
	}
	s.Room, s.Owner, s.Later, s.Battle = "", "", nil, nil
	s.Seed, s.First = 0, 0
	return nil
}

// ExpandLegacyPacks upgrades an in-progress journey without changing its deck.
// The original rewards included just two main cards and one skill. Equipping
// cards is a one-for-one swap, so the bag size identifies old journals even
// when some of the original rewards have already entered the player's deck.
func (r *Run) ExpandLegacyPacks() {
	if (r.Journey != "" && r.Journey != "river") || r.Stage == "won" || r.Stage == "failed" || len(r.Packs) == 0 || len(r.Bag) != 3*len(r.Packs) {
		return
	}
	var additions []string
	for _, id := range r.Packs {
		cards := legacyTopUps[id]
		if len(cards) != 3 {
			return
		}
		additions = append(additions, cards...)
	}
	r.Bag = append(r.Bag, additions...)
}

func (r *Run) Deck() *model.Deck {
	return &model.Deck{HeroID: r.Hero, MainDeck: slices.Clone(r.Main), SkillPool: slices.Clone(r.Skills)}
}

// Legacy journeys may still use the original unsorted starter. Keep each
// unchanged zone in its saved order, even if camp submitted a permutation.
func equippedOrder(current, proposed []string) []string {
	if slices.Equal(current, proposed) {
		return current
	}
	next := slices.Sorted(slices.Values(proposed))
	if slices.Equal(next, slices.Sorted(slices.Values(current))) {
		return current
	}
	return next
}

func (r *Run) equip(main, skills []string) error {
	deck := &model.Deck{HeroID: r.Hero, MainDeck: main, SkillPool: skills}
	if err := deck.Validate(cards.PlayableCardDB); err != nil {
		return fmt.Errorf("出战牌组无效，%w", err)
	}
	stock := slices.Concat(r.Main, r.Skills, r.Bag)
	for _, id := range slices.Concat(main, skills) {
		i := slices.Index(stock, id)
		if i < 0 {
			return errors.New("只能使用本次旅程获得的卡牌")
		}
		stock = slices.Delete(stock, i, i+1)
	}
	r.Main = equippedOrder(r.Main, main)
	r.Skills = equippedOrder(r.Skills, skills)
	r.Bag = stock
	return nil
}

func addUnique(items []string, id string) []string {
	if slices.Contains(items, id) {
		return items
	}
	return append(items, id)
}

func (s *Save) Pick(id string) error {
	r := &s.Run
	if !slices.Contains(r.Offers, id) {
		return errors.New("请选择眼前的一份奖励")
	}
	v := content.Volume(r.Journey)
	if p, ok := v.Packs[id]; ok {
		dealt := r.Rolls[id]
		// A pre-pool save may have a pending reward and no roll. The first six
		// cards are the curated default, also shown to the client for that save.
		if len(dealt) == 0 {
			dealt = p.Cards[:6]
		}
		r.Bag = append(r.Bag, dealt...)
		r.Packs = append(r.Packs, id)
		r.Book.Packs = addUnique(r.Book.Packs, id)
	} else if _, ok := v.Relics[id]; ok {
		r.Relics = append(r.Relics, id)
		r.Book.Relics = addUnique(r.Book.Relics, id)
	} else {
		return errors.New("这份奖励不属于当前旅程")
	}
	for _, offer := range r.Offers {
		if offer != id {
			delete(r.Rolls, offer)
		}
	}
	r.Offers = []string{}
	r.Stage = "map"
	if r.atDecision() && r.Lamp == "lit" {
		r.Stage = "light"
	}
	return nil
}

func (s *Save) Apply(a Action) error {
	r := &s.Run
	volume := content.Volume(r.Journey)
	if r.Stage == "" {
		volume = content.Volume(a.Journey)
	}
	if volume == nil || (a.Journey != "" && volume.Journey.ID != a.Journey) {
		return errors.New("旅程与存档不符")
	}
	switch a.Action {
	case "prepare":
		if r.Stage == "failed" || r.Stage == "won" {
			// Returning to the prologue is a saved stop, not a new run.
			// Keep unlocks and the last difficulty until the player sets out.
			*s = Save{Run: Run{
				Journey: volume.Journey.ID, Revision: r.Revision, Stage: "intro",
				Book: r.Book, Hard: r.Hard, Route: []string{},
			}}
			return nil
		}
	case "start":
		if r.Stage == "" || r.Stage == "intro" || r.Stage == "failed" || r.Stage == "won" {
			if a.Hard && r.Book.Wins == 0 {
				return errors.New("首次通关后才可挑战余烬难度")
			}
			return s.start(volume.Journey, a.Hard)
		}
	case "enter":
		if r.Stage == "map" && slices.Contains(r.Choices, a.Node) {
			if err := r.Deck().Validate(cards.PlayableCardDB); err != nil {
				return err
			}
			if r.Last == nil || r.Last.Node != a.Node {
				s.Seed = randomSeed()
				s.First = int(randomSeed() & 1)
			}
			r.Node = a.Node
			r.Choices = []string{a.Node}
			s.Battle = nil
			r.Stage = "battle"
			r.Book.Visited = addUnique(r.Book.Visited, a.Node)
			return nil
		}
	case "equip":
		if r.Stage == "map" {
			return r.equip(a.Main, a.Skills)
		}
	case "pick":
		if r.Stage == "reward" {
			return s.Pick(a.ID)
		}
	case "light":
		if r.Stage == "light" {
			if a.Aid {
				r.Lamp = "aid"
			}
			r.Stage = "map"
			return nil
		}
	case "retry":
		if r.Stage == "lost" && r.Lamp == "lit" {
			r.Stage = "map"
			r.Lamp = "spent"
			return nil
		}
	case "abandon":
		if r.Stage != "" && r.Stage != "intro" && r.Stage != "failed" && r.Stage != "won" {
			r.Stage = "failed"
			r.Offers = []string{}
			r.Choices = []string{}
			s.Room = ""
			s.Owner = ""
			s.Battle = nil
			return nil
		}
	}
	return errors.New("当前旅程不能执行这个操作，请重新查看地图")
}

func (s *Save) rewards() []string {
	r := &s.Run
	j := content.Volume(r.Journey).Journey
	tier := r.rewardTier()
	switch tier {
	case 1:
		first := slices.Clone(j.PackGroups[0])
		s.Later = slices.Clone(j.PackGroups[2])
		if r.Book.Runs > 1 {
			for i := range first {
				if randomSeed()&1 != 0 {
					first[i], s.Later[i] = s.Later[i], first[i]
				}
			}
		}
		return first
	case 3:
		return slices.Clone(j.PackGroups[1])
	case 5:
		return slices.Clone(s.Later)
	}
	group := tier/2 - 1
	node := content.Book.Nodes[r.Node]
	gift := node.Gift
	if r.Variant == "siege" {
		gift = node.Gifts[group]
	}
	// A second optional visit may already own the usual guaranteed relic.
	pool := slices.DeleteFunc(slices.Clone(j.RelicGroups[group]), func(id string) bool { return slices.Contains(r.Relics, id) })
	if i := slices.Index(pool, gift); i >= 0 {
		pool[0], pool[i] = pool[i], pool[0]
	}
	if len(pool) > 3 {
		k := int(uint64(randomSeed())%uint64(len(pool)-1)) + 1
		pool = slices.Delete(pool, k, k+1)
	}
	return pool
}

// Only a terminal result can leave battle. A transport interruption leaves
// the run intact until the room can resume or its journal can be replayed.
func (s *Save) Finish(res Result) {
	r := &s.Run
	if r.Stage != "battle" || res.Node != r.Node {
		return
	}
	if res.Result != "win" && res.Result != "loss" && res.Result != "draw" {
		return
	}
	r.Last = &res
	s.Room, s.Owner, s.Battle = "", "", nil
	switch res.Result {
	case "win":
		r.Route = append(r.Route, r.Node)
		r.Choices = r.nextLocations()
		if len(r.Choices) == 0 {
			r.Stage = "won"
			r.Choices = []string{}
			r.Book.Wins++
			ending := r.Lamp
			if ending == "lit" {
				ending = "safe"
			} else if ending == "aid" && res.Aided == 0 {
				ending = "unused"
			}
			r.Book.Endings = addUnique(r.Book.Endings, ending)
		} else {
			r.Stage = "reward"
			r.Offers = s.rewards()
			for _, id := range r.Offers {
				if p, ok := content.Volume(r.Journey).Packs[id]; ok {
					if r.Rolls == nil {
						r.Rolls = map[string][]string{}
					}
					r.Rolls[id] = r.dealPack(p)
				}
			}
		}
	case "loss":
		r.Stage = "failed"
		if r.Lamp == "lit" {
			r.Stage = "lost"
		}
	case "draw":
		r.Stage = "map"
	}
}
