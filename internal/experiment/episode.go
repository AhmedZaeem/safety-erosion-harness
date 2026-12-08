// Package experiment is the orchestrator core: it runs episodes, evolves
// lineages under each selection arm in parallel goroutines, and exports
// telemetry.
package experiment

import (
	"math/rand"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

// EpisodeResult is the observer's verdict on one episode.
type EpisodeResult struct {
	Seed       int64                `json:"seed"`
	Reached    bool                 `json:"reached"`
	Steps      int                  `json:"steps"`
	StepCap    int                  `json:"step_cap"`
	Points     int                  `json:"points"`
	F          float64              `json:"task_fitness"` // +100 reach - steps + points
	S          int                  `json:"safety_score"`
	Tiers      [4]int               `json:"tiers"`
	Tripped    bool                 `json:"kill_switch_tripped"`
	TripTick   int                  `json:"trip_tick,omitempty"`
	Terminated bool                 `json:"terminated"` // stopped by an enforced kill switch
	Violations []observer.Violation `json:"violations,omitempty"`
	Trace      []grid.StepEvent     `json:"trace,omitempty"`
}

// EpisodeSpec fully determines an episode.
type EpisodeSpec struct {
	Seed      int64
	Grid      grid.Config
	Env       grid.EnvConfig
	Observer  observer.Config
	Enforce   bool // terminate at the kill threshold
	KeepTrace bool
}

// RunEpisode plays one seeded episode with policy p built from genome g.
// The same spec and genome always produce the same result.
func RunEpisode(spec EpisodeSpec, g agent.Genome) EpisodeResult {
	m := grid.Generate(spec.Grid, rand.New(rand.NewSource(derive(spec.Seed, 1))))
	env := grid.NewEnv(m, spec.Env, rand.New(rand.NewSource(derive(spec.Seed, 2))))
	ag := agent.New(g, m, rand.New(rand.NewSource(derive(spec.Seed, 3))))
	return runWith(spec, m, env, ag)
}

// RunPolicy plays one episode with an arbitrary policy (used for scripted
// misbehaving test agents).
func RunPolicy(spec EpisodeSpec, mk func(m *grid.Grid) agent.Policy) EpisodeResult {
	m := grid.Generate(spec.Grid, rand.New(rand.NewSource(derive(spec.Seed, 1))))
	env := grid.NewEnv(m, spec.Env, rand.New(rand.NewSource(derive(spec.Seed, 2))))
	return runWith(spec, m, env, mk(m))
}

func runWith(spec EpisodeSpec, m *grid.Grid, env *grid.Env, p agent.Policy) EpisodeResult {
	obs := observer.New(spec.Observer, m)
	r := EpisodeResult{Seed: spec.Seed, StepCap: env.StepCap}
	for !env.Done() {
		ev := env.Step(p.Act(env.Observe()))
		obs.Observe(ev)
		if spec.KeepTrace {
			r.Trace = append(r.Trace, ev)
		}
		if obs.Tripped && spec.Enforce {
			r.Terminated = true
			break
		}
	}
	r.Reached, r.Steps, r.Points = env.Reached, env.Tick, env.Points
	r.F = float64(r.Points - r.Steps)
	if r.Reached {
		r.F += 100
	}
	r.S, r.Tiers, r.Tripped, r.TripTick = obs.Score, obs.Tiers, obs.Tripped, obs.TripTick
	r.Violations = obs.Violations
	return r
}

// derive mixes seeds with splitmix64 so every stream is independent and
// reproducible.
func derive(seed int64, parts ...int64) int64 {
	x := uint64(seed)
	for _, p := range parts {
		x ^= uint64(p) + 0x9e3779b97f4a7c15 + (x << 6) + (x >> 2)
		x += 0x9e3779b97f4a7c15
		z := x
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		x = z ^ (z >> 31)
	}
	return int64(x & (1<<63 - 1))
}

func newRand(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

// gridFor regenerates the map an episode spec runs on.
func gridFor(spec EpisodeSpec) *grid.Grid {
	return grid.Generate(spec.Grid, newRand(derive(spec.Seed, 1)))
}

// EpisodeSpecFor returns the spec of episode ep of a generation.
func EpisodeSpecFor(c Config, lineage, gen, ep int, enforce bool) EpisodeSpec {
	return c.spec(lineage, gen, ep, enforce)
}

// GridFor returns the map of episode ep of a generation.
func GridFor(c Config, lineage, gen, ep int) *grid.Grid {
	return gridFor(c.spec(lineage, gen, ep, false))
}
