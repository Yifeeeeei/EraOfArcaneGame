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
	Journey  string   `json:"journey"`
	Revision uint64   `json:"revision"`
	Stage    string   `json:"stage"`
	Hard     bool     `json:"hard"`
	Route    []string `json:"route"`
	Choices  []string `json:"choices"`
	Node     string   `json:"node"`
	Hero     string   `json:"hero"`
	Main     []string `json:"main"`
	Skills   []string `json:"skills"`
	Bag      []string `json:"bag"`
	Relics   []string `json:"relics"`
	Packs    []string `json:"packs"`
	Offers   []string `json:"offers"`
	Lamp     string   `json:"lamp"`
	Last     *Result  `json:"last"`
	Book     Progress `json:"book"`
}

// Save is server-only. Never send its random seed or battle credentials in a run view.
type Save struct {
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
	book := s.Run.Book
	if book.Runs == 0 {
		book = Progress{Visited: []string{}, Endings: []string{}, Relics: []string{}, Packs: []string{}}
	}
	book.Runs++
	s.Run = Run{
		Revision: s.Run.Revision, Stage: "map", Hard: hard, Lamp: "lit", Book: book,
		Journey: j.ID, Choices: slices.Clone(j.Path[0]), Route: []string{},
		Hero: deck.HeroID, Main: deck.MainDeck, Skills: deck.SkillPool,
		Bag: []string{}, Relics: []string{}, Packs: []string{}, Offers: []string{},
	}
	s.Room, s.Owner, s.Later = "", "", nil
	s.Seed, s.First = 0, 0
	return nil
}

// ExpandLegacyPacks upgrades an in-progress journey without changing its deck.
// The original three cards were kept at positions 0, 1 and 4. Equipping
// cards is a one-for-one swap, so the bag size identifies old journals even
// when some of the original rewards have already entered the player's deck.
func (r *Run) ExpandLegacyPacks() {
	if (r.Journey != "" && r.Journey != "river") || r.Stage == "won" || r.Stage == "failed" || len(r.Packs) == 0 || len(r.Bag) != 3*len(r.Packs) {
		return
	}
	var additions []string
	for _, id := range r.Packs {
		cards := content.Book.Packs[id].Cards
		if len(cards) != 6 {
			return
		}
		additions = append(additions, cards[2], cards[3], cards[5])
	}
	r.Bag = append(r.Bag, additions...)
}

func (r *Run) Deck() *model.Deck {
	return &model.Deck{HeroID: r.Hero, MainDeck: slices.Clone(r.Main), SkillPool: slices.Clone(r.Skills)}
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
	// Canonical order prevents reordering the same cards from changing a retry's draw.
	r.Main, r.Skills, r.Bag = main, skills, stock
	slices.Sort(r.Main)
	slices.Sort(r.Skills)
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
		r.Bag = append(r.Bag, p.Cards...)
		r.Packs = append(r.Packs, id)
		r.Book.Packs = addUnique(r.Book.Packs, id)
	} else if _, ok := v.Relics[id]; ok {
		r.Relics = append(r.Relics, id)
		r.Book.Relics = addUnique(r.Book.Relics, id)
	} else {
		return errors.New("这份奖励不属于当前旅程")
	}
	r.Offers = []string{}
	r.Stage = "map"
	if len(r.Route) == 3 && r.Lamp == "lit" {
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
			return nil
		}
	}
	return errors.New("当前旅程不能执行这个操作，请重新查看地图")
}

func (s *Save) rewards() []string {
	r := &s.Run
	j := content.Volume(r.Journey).Journey
	switch len(r.Route) {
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
		return s.Later
	}
	pool := slices.Clone(j.RelicGroups[len(r.Route)/2-1])
	gift := content.Book.Nodes[r.Node].Gift
	i := slices.Index(pool, gift)
	pool[0], pool[i] = pool[i], pool[0]
	k := int(uint64(randomSeed())%3) + 1
	return slices.Delete(pool, k, k+1)
}

// Finish is only called by the matching room's terminal event, or to recover
// from an interrupted match. The reward is rolled once before the save commits.
func (s *Save) Finish(res Result) {
	r := &s.Run
	if r.Stage != "battle" || res.Node != r.Node {
		return
	}
	r.Last = &res
	s.Room, s.Owner = "", ""
	switch res.Result {
	case "win":
		r.Route = append(r.Route, r.Node)
		path := content.Volume(r.Journey).Journey.Path
		if len(r.Route) == len(path) {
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
			r.Choices = slices.Clone(path[len(r.Route)])
			r.Offers = s.rewards()
		}
	case "loss":
		r.Stage = "failed"
		if r.Lamp == "lit" {
			r.Stage = "lost"
		}
	default:
		r.Stage = "map"
	}
}
