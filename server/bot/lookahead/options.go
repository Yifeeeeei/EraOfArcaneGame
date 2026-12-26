package lookahead

import (
	"context"
	"eraofarcane/game"
	"log"
	"os"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// Options size the look-ahead of one decision.
type Options struct {
	Turns  int           // turn ends played out after the decision
	First  int           // hidden-card samples for every candidate
	Final  int           // samples for the finalists
	Moves  int           // candidates kept after the one-step screening
	Keep   int           // finalists
	Margin float64       // standard errors a move must beat the policy's move by
	Edge   float64       // plus this much win probability
	Limit  time.Duration // skip the samples left after this long, except the first of each move; 0: no limit

	ctx    context.Context
	value  *deckValue
	memory *game.PlanningMemory
}

// Default is the strength the published win rates were measured at.
var Default = Options{Turns: 5, First: 4, Final: 16, Moves: 8, Keep: 3, Margin: 1, Edge: 0.01}

// Environment variables that limit the computing the opponents use.
const (
	EnvWorkers = "ARCANE_AI_WORKERS"  // simultaneous playouts of all rooms together; 0: fast policies only
	EnvSamples = "ARCANE_AI_SAMPLES"  // Options.Final
	EnvTurns   = "ARCANE_AI_TURNS"    // Options.Turns
	EnvLimit   = "ARCANE_AI_LIMIT_MS" // Options.Limit in milliseconds
)

// setting reads a non-negative number and keeps the default for anything else.
func setting(name string, value int) int {
	raw := os.Getenv(name)
	if raw == "" {
		return value
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		log.Printf("[AI] %s=%q is not a non-negative number, using %d", name, raw, value)
		return value
	}
	return n
}

type limits struct {
	options Options
	slots   chan struct{} // nil: no look-ahead
}

// process is read once. Every room shares its slots, so more matches make the
// opponents slower but never use more threads.
var process = sync.OnceValue(func() limits {
	l := limits{options: Default}
	l.options.Final = max(1, setting(EnvSamples, l.options.Final))
	l.options.First = min(l.options.First, l.options.Final)
	l.options.Turns = max(1, setting(EnvTurns, l.options.Turns))
	l.options.Limit = time.Duration(setting(EnvLimit, 0)) * time.Millisecond
	if n := setting(EnvWorkers, min(12, max(1, runtime.NumCPU()-2))); n > 0 {
		l.slots = make(chan struct{}, n)
	}
	return l
})
