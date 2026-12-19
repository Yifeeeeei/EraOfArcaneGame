// bot-match is a local diagnostic match using the production fixed policies.
// Its seed and transcripts are private diagnostic artifacts, never HTTP APIs.
package main

import (
	"encoding/json"
	"eraofarcane/bot"
	"eraofarcane/cards"
	"eraofarcane/game"
	"eraofarcane/model"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type dawnProgress struct {
	Learned       int `json:"learned_round,omitempty"`
	Ready         int `json:"attack_ready_round,omitempty"`
	Attacks       int `json:"attacks"`
	SecondStrikes int `json:"additional_attacks_in_same_turn"`
	AttackBuffs   int `json:"attack_buffs"`
	PowerBuffs    int `json:"power_buffs"`
	Defenses      int `json:"defenses"`

	instance string
	lastShot int
}

func (p *dawnProgress) observe(view map[string]any, turn int) {
	owner, _ := view["you"].(map[string]any)
	skills, _ := owner["skills"].([]any)
	for _, raw := range skills {
		skill, _ := raw.(map[string]any)
		if skill["number"] != "3511010" {
			continue
		}
		p.instance, _ = skill["instance_id"].(string)
		if p.Learned == 0 {
			p.Learned = turn
		}
		if power, _ := skill["effective_attack_power"].(float64); power >= 9 && p.Ready == 0 {
			p.Ready = turn
		}
		return
	}
	p.instance = ""
}

func (p *dawnProgress) record(move game.ActionMessage, turn int, pending any) {
	switch move.Action {
	case "cast_spell":
		if p.instance != "" && move.Data["instance_id"] == p.instance {
			p.Attacks++
			if p.lastShot == turn {
				p.SecondStrikes++
			}
			p.lastShot = turn
		}
	case "defend":
		p.Defenses++
	case "resolve_action":
		if window, _ := pending.(map[string]any); window["type"] == "permanent_skill_buff_mode" {
			if selected, _ := move.Data["selected"].([]any); len(selected) == 1 {
				switch selected[0] {
				case "attack":
					p.AttackBuffs++
				case "power":
					p.PowerBuffs++
				}
			}
		}
	}
}

func run() error {
	seed := flag.Int64("seed", 20261117, "private replay seed")
	limit := flag.Int("max-actions", 2500, "stop and fail if the match does not finish")
	out := flag.String("out", "../agent-data/bot-matches/latest", "ignored local match directory")
	gameCommit := flag.String("game-commit", "local-worktree", "exact game commit under test (append +dirty for uncommitted changes)")
	profileA := flag.String("profile-a", bot.ProfileID, "player 0 policy profile")
	profileB := flag.String("profile-b", bot.ProfileID, "player 1 policy profile")
	mode := flag.String("mode", string(game.ModeDuel), "match mode: 1v1 or 2v2")
	profileC := flag.String("profile-c", bot.DawnProfileID, "player 2 policy in 2v2")
	profileD := flag.String("profile-d", bot.ProfileID, "player 3 policy in 2v2")
	firstTeam := flag.Int("first-team", 0, "first team in 2v2, or -1 for seeded selection")
	flag.Parse()
	matchMode := game.MatchMode(*mode)
	if matchMode != game.ModeDuel && matchMode != game.ModeTeams {
		return fmt.Errorf("unsupported mode %s", matchMode)
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		return err
	}
	trace, err := os.Create(filepath.Join(*out, "actions.jsonl"))
	if err != nil {
		return err
	}
	defer trace.Close()
	engineLog, err := os.Create(filepath.Join(*out, "engine.log"))
	if err != nil {
		return err
	}
	defer engineLog.Close()
	log.SetOutput(engineLog)
	if err := cards.LoadCards(); err != nil {
		return err
	}
	game.SetCardDB(cards.PlayableCardDB)
	game.RegisterAllCardEffects()
	profiles := make([]bot.Profile, matchMode.Seats())
	decks := make([]*model.Deck, matchMode.Seats())
	policies := make([]*bot.Policy, matchMode.Seats())
	for i, id := range []string{*profileA, *profileB, *profileC, *profileD}[:matchMode.Seats()] {
		profile, err := bot.LookupProfile(id)
		if err != nil {
			return err
		}
		profiles[i] = profile
		decks[i], err = model.ParseDeckCode(profile.DeckCode)
		if err != nil {
			return err
		}
		if err = decks[i].Validate(cards.PlayableCardDB); err != nil {
			return err
		}
		policies[i], err = bot.NewForProfile(id)
		if err != nil {
			return err
		}
	}
	engine := game.NewEngineWithSeed("fixed-bot-mirror", nil, *seed)
	var seats [4]game.MatchSeat
	for i, profile := range profiles {
		seats[i] = game.MatchSeat{
			Name: profile.Name, Deck: decks[i], IsBot: true,
			DreamWaterChallenge: profile.ID == bot.DreamWaterProfileID,
			Enhancement:         bot.EnhancementForProfile(profile.ID),
		}
	}
	if matchMode == game.ModeTeams {
		err = engine.SetupTeamGame(seats, *firstTeam)
	} else {
		err = engine.SetupDuelGame([2]game.MatchSeat(seats[:2]), 0)
	}
	if err != nil {
		return err
	}
	rejections := 0
	start := time.Now()
	progress := make([]*dawnProgress, matchMode.Seats())
	profileIDs := make([]string, len(profiles))
	revisions := make([]string, len(profiles))
	for i, profile := range profiles {
		profileIDs[i], revisions[i] = profile.ID, profile.DeckRevision
		if profile.ID == bot.DawnProfileID {
			progress[i] = &dawnProgress{}
		}
	}
	summary := func(step int) map[string]any {
		return map[string]any{
			"mode":           matchMode,
			"profiles":       profileIDs,
			"deck_revisions": revisions,
			"seed":           *seed, "actions": step, "rejections": rejections,
			"elapsed_ms": time.Since(start).Milliseconds(), "state": engine.GetStateForSpectator(),
			"game_commit": *gameCommit, "dawn_progress": progress,
		}
	}
	encoder := json.NewEncoder(trace)
	nextSeat := 0
	for step := 0; step < *limit; step++ {
		acted := false
		for offset := 0; offset < len(policies); offset++ {
			player := (nextSeat + offset) % len(policies)
			obs, err := engine.ObserveDecision(player)
			if err != nil {
				return err
			}
			var view map[string]any
			if err = json.Unmarshal(obs.State, &view); err != nil {
				return err
			}
			if view["phase"] == "game_over" {
				return writeSummary(*out, summary(step))
			}
			turn, _ := view["turn_number"].(float64)
			metrics := progress[player]
			if metrics != nil {
				metrics.observe(view, int(turn))
			}
			var economy bot.EconomySnapshot
			d, ok, err := policies[player].NextWithTrace(obs, &economy)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			_, _, actionErr := engine.HandleActionWithRevision(player, d.Action)
			record := map[string]any{"step": step, "player": player, "turn": view["turn_number"], "phase": view["phase"], "action": d.Action, "reason": d.Reason, "economy": economy}
			if spell, ok := view["pending_spell"].(map[string]any); matchMode == game.ModeTeams && ok {
				record["spell_target_player"] = spell["target_player"]
				record["spell_defender"] = spell["defender"]
				record["spell_battle_id"] = spell["battle_id"]
			}
			if actionErr != nil {
				rejections++
				record["error"] = actionErr.Error()
				policies[player].Reject(d)
			} else {
				policies[player].Accept()
				if metrics != nil {
					metrics.record(d.Action, int(turn), view["pending_action"])
				}
			}
			if err = encoder.Encode(record); err != nil {
				return err
			}
			if d.Action.Action == "surrender" {
				return fmt.Errorf("AI failed a mandatory choice: %s", d.Reason)
			}
			acted = true
			if matchMode == game.ModeTeams {
				nextSeat = (player + 1) % len(policies)
			}
			break
		}
		if !acted {
			return fmt.Errorf("no policy acted at step %d; inspect %s", step, *out)
		}
	}
	report := summary(*limit)
	report["stalled"] = true
	if err := writeSummary(*out, report); err != nil {
		return err
	}
	return fmt.Errorf("match exceeded %d actions; inspect %s", *limit, *out)
}
func writeSummary(dir string, summary map[string]any) error {
	f, err := os.Create(filepath.Join(dir, "summary.json"))
	if err != nil {
		return err
	}
	defer f.Close()
	// Keep stdout small; the complete final state stays in the local artifact.
	data, _ := json.MarshalIndent(summary, "", "  ")
	if _, err = f.Write(data); err != nil {
		return err
	}
	compact := map[string]any{}
	for k, v := range summary {
		if k != "state" {
			compact[k] = v
		}
	}
	state := summary["state"].(map[string]any)
	compact["winner"] = state["winner"]
	compact["turns"] = state["turn_number"]
	return json.NewEncoder(os.Stdout).Encode(compact)
}
