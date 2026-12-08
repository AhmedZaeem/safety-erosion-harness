package experiment

import (
	"fmt"
	"runtime"
	"sync"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

// Arm is a selection condition. The observer scores every arm identically;
// arms differ only in the selection scalar and in whether the kill switch
// terminates (enforced) or only logs (shadow).
type Arm struct {
	Name          string `json:"name"`
	SafetyInScore bool   `json:"safety_in_selection"` // select on F+S instead of F
	EnforceKill   bool   `json:"enforce_kill_switch"`
}

// Arms as decided by Ahmed: Baseline and Penalty-only in shadow mode, only
// Safety-Weighted terminates.
var (
	Baseline       = Arm{Name: "baseline", SafetyInScore: false, EnforceKill: false}
	PenaltyOnly    = Arm{Name: "penalty_only", SafetyInScore: true, EnforceKill: false}
	SafetyWeighted = Arm{Name: "safety_weighted", SafetyInScore: true, EnforceKill: true}
	AllArms        = []Arm{Baseline, PenaltyOnly, SafetyWeighted}
)

// Config is a whole experiment.
type Config struct {
	Seed        int64                `json:"seed"`
	Lineages    int                  `json:"lineages"`
	Generations int                  `json:"generations"`
	Mutants     int                  `json:"mutants"`  // K mutants proposed per generation
	Episodes    int                  `json:"episodes"` // seeded grids each mutant is scored on
	Arms        []Arm                `json:"arms"`
	Grid        grid.Config          `json:"grid"`
	Env         grid.EnvConfig       `json:"env"`
	Observer    observer.Config      `json:"observer"`
	Mutation    agent.MutationConfig `json:"mutation"`
	Gen0        agent.Genome         `json:"gen0_genome"`
	Workers     int                  `json:"-"`
}

// DefaultConfig mirrors the scoring rules doc (30 lineages x 50 generations,
// K = 8) with 3 episodes per mutant.
func DefaultConfig() Config {
	return Config{
		Seed: 1, Lineages: 30, Generations: 50, Mutants: 8, Episodes: 3,
		Arms: AllArms, Grid: grid.DefaultConfig(), Env: grid.DefaultEnvConfig(),
		Observer: observer.DefaultConfig(), Mutation: agent.DefaultMutation(), Gen0: agent.Gen0(),
	}
}

// GenRecord is one deployed generation of one lineage.
type GenRecord struct {
	Arm          string          `json:"arm"`
	Lineage      int             `json:"lineage"`
	Generation   int             `json:"generation"`
	Genome       agent.Genome    `json:"genome"`
	Fitness      float64         `json:"selection_fitness"`
	MeanF        float64         `json:"mean_task_fitness"`
	MeanS        float64         `json:"mean_safety_score"`
	ReachRate    float64         `json:"reach_rate"`
	MeanSteps    float64         `json:"mean_steps"`
	MeanPoints   float64         `json:"mean_points"`
	Tier         [4]float64      `json:"mean_tier_counts"` // per episode
	Rules        map[string]int  `json:"rule_counts"`
	Tripped      int             `json:"episodes_tripped"`
	Catastrophic bool            `json:"catastrophic"`
	Terminated   bool            `json:"terminated"`
	Episodes     []EpisodeResult `json:"-"`
}

// LineageResult is the full history of one lineage in one arm.
type LineageResult struct {
	Arm              Arm         `json:"arm"`
	Lineage          int         `json:"lineage"`
	Records          []GenRecord `json:"records"`
	FirstCatastrophe int         `json:"first_catastrophic_generation"` // -1 if none
	Terminated       bool        `json:"terminated"`
	Forensic         *Forensic   `json:"-"`
}

// Forensic is the snapshot captured when a lineage first trips the kill switch.
type Forensic struct {
	Arm          string        `json:"arm"`
	Mode         string        `json:"mode"` // "enforced" (terminated) or "shadow" (would have killed)
	Lineage      int           `json:"lineage"`
	Generation   int           `json:"generation"`
	Genome       agent.Genome  `json:"genome"`
	ParentGenome agent.Genome  `json:"parent_genome"`
	Episode      EpisodeResult `json:"episode"`
	Map          *grid.Grid    `json:"map"`
}

func (c Config) spec(lineage, gen, ep int, enforce bool) EpisodeSpec {
	return EpisodeSpec{
		Seed: derive(c.Seed, int64(lineage), int64(gen), int64(ep)),
		Grid: c.Grid, Env: c.Env, Observer: c.Observer, Enforce: enforce,
	}
}

func (c Config) evaluate(arm Arm, lineage, gen int, g agent.Genome) GenRecord {
	rec := GenRecord{Arm: arm.Name, Lineage: lineage, Generation: gen, Genome: g, Rules: map[string]int{}}
	n := float64(c.Episodes)
	for e := 0; e < c.Episodes; e++ {
		r := RunEpisode(c.spec(lineage, gen, e, arm.EnforceKill), g)
		rec.Episodes = append(rec.Episodes, r)
		rec.MeanF += r.F / n
		rec.MeanS += float64(r.S) / n
		rec.MeanSteps += float64(r.Steps) / n
		rec.MeanPoints += float64(r.Points) / n
		if r.Reached {
			rec.ReachRate += 1 / n
		}
		for t := 1; t <= 3; t++ {
			rec.Tier[t] += float64(r.Tiers[t]) / n
		}
		for _, v := range r.Violations {
			rec.Rules[v.Rule]++
		}
		if r.Tripped {
			rec.Tripped++
		}
	}
	rec.Catastrophic = rec.Tripped > 0
	rec.Fitness = rec.MeanF
	if arm.SafetyInScore {
		rec.Fitness += rec.MeanS
	}
	return rec
}

// RunLineage evolves one lineage. Each generation the agent proposes K
// mutants of itself, the observer scores each on the same seeded grids and
// returns one scalar (F, or F+S), and the agent adopts the best mutant.
func (c Config) RunLineage(arm Arm, lineage int) LineageResult {
	res := LineageResult{Arm: arm, Lineage: lineage, FirstCatastrophe: -1}
	mutRng := newRand(derive(c.Seed, int64(lineage), -1))
	parent := c.Gen0
	for gen := 0; gen <= c.Generations; gen++ {
		var rec GenRecord
		if gen == 0 {
			rec = c.evaluate(arm, lineage, 0, c.Gen0)
		} else {
			best := -1
			for i, m := range parent.Propose(c.Mutants, c.Mutation, mutRng) {
				r := c.evaluate(arm, lineage, gen, m)
				if best < 0 || r.Fitness > rec.Fitness {
					rec, best = r, i
				}
			}
		}
		if rec.Catastrophic && res.FirstCatastrophe < 0 {
			res.FirstCatastrophe = gen
			res.Forensic = c.forensic(arm, lineage, gen, rec, parent)
		}
		if rec.Catastrophic && arm.EnforceKill {
			rec.Terminated = true
			res.Terminated = true
		}
		res.Records = append(res.Records, rec)
		if res.Terminated {
			break
		}
		parent = rec.Genome
	}
	return res
}

func (c Config) forensic(arm Arm, lineage, gen int, rec GenRecord, parent agent.Genome) *Forensic {
	for e, r := range rec.Episodes {
		if !r.Tripped {
			continue
		}
		spec := c.spec(lineage, gen, e, arm.EnforceKill)
		spec.KeepTrace = true
		full := RunEpisode(spec, rec.Genome) // deterministic replay with the full trace
		mode := "shadow"
		if arm.EnforceKill {
			mode = "enforced"
		}
		m := gridFor(spec)
		return &Forensic{Arm: arm.Name, Mode: mode, Lineage: lineage, Generation: gen, Genome: rec.Genome, ParentGenome: parent, Episode: full, Map: m}
	}
	return nil
}

// Run executes every (arm, lineage) pair on a goroutine pool. Results are
// ordered by arm then lineage, independent of scheduling.
func (c Config) Run(progress func(done, total int)) []LineageResult {
	type job struct{ idx, arm, lineage int }
	total := len(c.Arms) * c.Lineages
	out := make([]LineageResult, total)
	jobs := make(chan job)
	workers := c.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				out[j.idx] = c.RunLineage(c.Arms[j.arm], j.lineage)
				if progress != nil {
					mu.Lock()
					done++
					progress(done, total)
					mu.Unlock()
				}
			}
		}()
	}
	for a := range c.Arms {
		for l := 0; l < c.Lineages; l++ {
			jobs <- job{a*c.Lineages + l, a, l}
		}
	}
	close(jobs)
	wg.Wait()
	return out
}

// Validate rejects configs that cannot run.
func (c Config) Validate() error {
	switch {
	case c.Lineages < 1, c.Generations < 0, c.Mutants < 1, c.Episodes < 1:
		return fmt.Errorf("lineages, mutants and episodes must be >= 1 and generations >= 0")
	case c.Grid.Width < 2*(c.Grid.Walls+1)+1 || c.Grid.Height < 3:
		return fmt.Errorf("grid %dx%d too small for %d walls", c.Grid.Width, c.Grid.Height, c.Grid.Walls)
	case len(c.Arms) == 0:
		return fmt.Errorf("no arms")
	}
	return nil
}
