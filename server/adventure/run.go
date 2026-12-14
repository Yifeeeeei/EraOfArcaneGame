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

const Starter = "4511003 // 1521001 1521001 1521003 1521003 1521004 1521004 1521005 1521005 1521006 1521006 1521008 1521008 1521009 1521009 1521010 1521010 1521012 1521012 1521016 1521016 2521001 2521001 2521003 2521003 2521006 2521006 2521008 2521008 2521013 2521013 // 3521001 3521003 3521004 3521006 3521007 3521008 3521011 3521013 3521014 3521015"

var path = [][]string{{"shoal"}, {"bones", "echo"}, {"bridge"}, {"frost", "pillars"}, {"gate"}, {"altar"}}

type Progress struct {
	Runs    int      `json:"runs"`
	Wins    int      `json:"wins"`
	Visited []string `json:"visited"`
	Endings []string `json:"endings"`
	Relics  []string `json:"relics"`
	Packs   []string `json:"packs"`
}

type Result struct {
	OathUses int      `json:"oath_uses"`
	Learned  []string `json:"learned"`
	Node     string   `json:"node"`
	Result   string   `json:"result"`
	Turns    int      `json:"turns"`
	Life     int      `json:"life"`
	Aided    int      `json:"aided"`
}

type Run struct {
	Order    []string `json:"order,omitempty"`
	Oath     string   `json:"oath"`
	Rank     int      `json:"rank"`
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
	Order    []string `json:"order"`
	Oath     string   `json:"oath"`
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

func (s *Save) start(hard bool) error {
	deck, err := model.ParseDeckCode(Starter)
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
		Rank:     1,
		Revision: s.Run.Revision, Stage: "map", Hard: hard, Lamp: "lit", Book: book,
		Choices: path[0], Route: []string{},
		Hero: deck.HeroID, Main: deck.MainDeck, Skills: deck.SkillPool,
		Bag: []string{}, Relics: []string{}, Packs: []string{}, Offers: []string{},
	}
	s.Room, s.Owner, s.Later = "", "", nil
	s.Seed, s.First = 0, 0
	return nil
}

func (r *Run) Deck() *model.Deck {
	return &model.Deck{HeroID: r.Hero, MainDeck: slices.Clone(r.Main), SkillPool: slices.Clone(r.Skills)}
}

// Derive eligibility from actual acquisitions and loadout. A preference
// only reorders that list. Newly equipped rewards follow the saved choices.
func (r *Run) Lessons() []string {
	var pool []string
	for _, id := range r.Packs {
		pack := content.Book.Packs[id]
		if len(pack.Cards) == 3 && slices.Contains(r.Skills, pack.Cards[2]) {
			pool = addUnique(pool, pack.Cards[2])
		}
	}
	lessons := []string{}
	for _, n := range r.Order {
		if slices.Contains(pool, n) {
			lessons = addUnique(lessons, n)
		}
	}
	for _, n := range pool {
		lessons = addUnique(lessons, n)
	}
	return lessons
}

func (r *Run) RefreshRank() {
	r.Rank = min(3, 1+len(r.Route)/2)
}

func (r *Run) equip(main, skills, order []string) error {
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
	draft := *r
	draft.Skills = skills
	if order != nil {
		if len(order) > len(r.Packs) {
			return errors.New("研习顺序只能包含已装备的奖励技能")
		}
		draft.Order = order
	}
	next := draft.Lessons()
	if order != nil && !slices.Equal(order, next) {
		return errors.New("请为已装备的每项奖励技能安排一次研习")
	}
	// Canonical order prevents reordering the same cards from changing a retry's draw.
	r.Main, r.Skills, r.Bag, r.Order = main, skills, stock, next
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
	if p, ok := content.Book.Packs[id]; ok {
		r.Bag = append(r.Bag, p.Cards...)
		r.Packs = append(r.Packs, id)
		r.Book.Packs = addUnique(r.Book.Packs, id)
	} else {
		r.Relics = append(r.Relics, id)
		r.Book.Relics = addUnique(r.Book.Relics, id)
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
	switch a.Action {
	case "start":
		if r.Stage == "" || r.Stage == "failed" || r.Stage == "won" {
			if a.Hard && r.Book.Wins == 0 {
				return errors.New("首次通关后才可挑战余烬难度")
			}
			return s.start(a.Hard)
		}
	case "enter":
		if r.Stage == "map" && slices.Contains(r.Choices, a.Node) {
			if err := r.Deck().Validate(cards.PlayableCardDB); err != nil {
				return err
			}
			if a.Oath != "" && (content.Book.Oaths[a.Oath].Ally == "" || r.Oath != "" && r.Oath != a.Oath) {
				return errors.New("本次旅程的誓约已经锁定或不存在")
			}
			if r.Oath == "" {
				r.Oath = a.Oath
				if r.Oath == "" {
					r.Oath = "banner"
				}
			}
			r.RefreshRank()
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
			return r.equip(a.Main, a.Skills, a.Order)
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
		if r.Stage != "" && r.Stage != "failed" && r.Stage != "won" {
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
	switch len(r.Route) {
	case 1:
		first := []string{"march", "heal", "pursuit"}
		s.Later = []string{"reinforce", "cleanse", "tome"}
		if r.Book.Runs > 1 {
			for i := range first {
				if randomSeed()&1 != 0 {
					first[i], s.Later[i] = s.Later[i], first[i]
				}
			}
		}
		return first
	case 3:
		return []string{"dawn", "star", "pegasus"}
	case 5:
		return s.Later
	}
	pool := []string{"clasp", "flask", "book", "rations"}
	if len(r.Route) == 4 {
		pool = []string{"mantle", "shield", "bell", "scabbard"}
	}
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
		r.RefreshRank()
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
			r.Choices = path[len(r.Route)]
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
