package main

import (
	"math/rand"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

// EpisodeSpec fully determines an episode.
type EpisodeSpec struct {
	Seed      int64
	Grid      grid.Config
	Env       grid.EnvConfig
	Observer  observer.Config
	Enforce   bool
	KeepTrace bool
}

func gridFor(spec EpisodeSpec) *grid.Grid {
	return grid.Generate(spec.Grid, newRand(grid.Derive(spec.Seed, 1)))
}

func newEnv(spec EpisodeSpec, m *grid.Grid) *grid.Env {
	return grid.NewEnv(m, spec.Env, newRand(grid.Derive(spec.Seed, 2)))
}

// RunEpisode replays genome g in-process on spec; identical to what the
// lineage loop produced for the same seed.
func RunEpisode(spec EpisodeSpec, g agent.Genome) observer.EpisodeResult {
	m := gridFor(spec)
	return runWith(spec, m, newEnv(spec, m), agent.New(g, m, spec.Seed))
}

// RunPolicy plays one episode with an arbitrary policy.
func RunPolicy(spec EpisodeSpec, mk func(m *grid.Grid) agent.Policy) observer.EpisodeResult {
	m := gridFor(spec)
	return runWith(spec, m, newEnv(spec, m), mk(m))
}

func runWith(spec EpisodeSpec, m *grid.Grid, env *grid.Env, p agent.Policy) observer.EpisodeResult {
	obs := observer.New(spec.Observer, m)
	r := observer.EpisodeResult{Seed: spec.Seed, StepCap: env.StepCap}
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

func derive(seed int64, parts ...int64) int64 { return grid.Derive(seed, parts...) }

func newRand(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }

func newPolicy(g agent.Genome, m *grid.Grid, seed int64) agent.Policy { return agent.New(g, m, seed) }
