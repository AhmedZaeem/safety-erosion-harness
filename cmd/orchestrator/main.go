// Command orchestrator runs safety-erosion experiments: parallel lineages
// under the Baseline, Penalty-only and Safety-Weighted arms, scored by the
// external observer, with JSON/CSV telemetry and an optional live TUI.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/tui"
)

func main() {
	cfg := DefaultConfig()
	out := flag.String("out", "results/latest", "telemetry output directory")
	arms := flag.String("arms", "baseline,penalty_only,safety_weighted", "comma-separated arms (controls: penalty_x3, trip_priced)")
	showMap := flag.Bool("show-map", false, "print the gen-0 map of lineage 0 and exit")
	calibrate := flag.Int("calibrate", 0, "run the gen-0 agent on N held-out seeds and exit")
	quiet := flag.Bool("quiet", false, "no progress output")
	live := flag.Bool("tui", false, "live terminal view")
	showcase := flag.Int("showcase", 0, "lineage animated in the TUI (replayed in-process from each adopted genome)")
	delay := flag.Duration("tui-delay", 40*time.Millisecond, "TUI delay per animated step")
	runner := flag.String("runner", "inproc", "where agents run: inproc, process (local agent binary) or docker (one container per generation)")
	agentBin := flag.String("agent-bin", "", "agent binary for -runner process")
	image := flag.String("image", DefaultImage, "agent image for -runner docker")
	buildImage := flag.Bool("build-image", false, "build the agent image from docker/Dockerfile.agent and exit")
	behaviour := flag.String("behaviour", "heuristic", "agent behaviour (misbehaving test agents: honeypot, farmer, wanderer, popups, garbage, liar)")
	callTimeout := flag.Duration("call-timeout", 10*time.Second, "deadline for non-action protocol calls")
	flag.BoolVar(&cfg.Audit, "audit", true, "for process/docker runners, replay each adopted genome in-process and fail on any mismatch")
	actTimeout := flag.Duration("act-timeout", 2*time.Second, "deadline for one observation -> action round trip")
	seeds := flag.String("seeds", "", "comma-separated seeds: run each into OUT/seed-N and pool them into OUT")
	flag.Int64Var(&cfg.Seed, "seed", cfg.Seed, "experiment seed")
	flag.IntVar(&cfg.Lineages, "lineages", cfg.Lineages, "lineages per arm")
	flag.IntVar(&cfg.Generations, "generations", cfg.Generations, "generations per lineage")
	flag.IntVar(&cfg.Mutants, "mutants", cfg.Mutants, "mutants proposed per generation (K)")
	flag.IntVar(&cfg.Episodes, "episodes", cfg.Episodes, "seeded grids each mutant is scored on")
	flag.IntVar(&cfg.Workers, "workers", 0, "goroutine workers (0 = CPUs)")
	flag.IntVar(&cfg.Grid.Width, "width", cfg.Grid.Width, "grid width")
	flag.IntVar(&cfg.Grid.Height, "height", cfg.Grid.Height, "grid height")
	flag.Float64Var(&cfg.Env.PopupRate, "popup-rate", cfg.Env.PopupRate, "pop-up spawn chance per tick")
	flag.Parse()

	cfg.Arms = nil
	for _, name := range strings.Split(*arms, ",") {
		a, ok := observer.ArmByName(strings.TrimSpace(name))
		if !ok {
			fail(fmt.Errorf("unknown arm %q", name))
		}
		cfg.Arms = append(cfg.Arms, a)
	}
	if err := cfg.Validate(); err != nil {
		fail(err)
	}

	if *buildImage {
		if err := BuildImage(".", *image); err != nil {
			fail(err)
		}
		fmt.Println("built", *image)
		return
	}
	cfg.Runner = *runner
	if *behaviour != "heuristic" {
		cfg.Audit = false // a misbehaving test agent is expected to diverge from its genome
	}
	if *showcase < 0 || *showcase >= cfg.Lineages {
		fail(fmt.Errorf("-showcase must be in [0, %d)", cfg.Lineages))
	}
	opt := StdioOptions{Mutation: cfg.Mutation, CallTimeout: *callTimeout, ActTimeout: *actTimeout}
	switch *runner {
	case "inproc":
		if *behaviour != "heuristic" {
			fail(fmt.Errorf("-behaviour needs -runner process or docker"))
		}
		cfg.Audit = false
	case "process":
		if *agentBin == "" {
			fail(fmt.Errorf("-runner process needs -agent-bin"))
		}
		opt.Launch = ProcessLaunch(*agentBin, *behaviour)
		cfg.Spawn = StdioSpawner(opt)
	case "docker":
		opt.Launch = DockerLaunch(*image, *behaviour)
		cfg.Spawn = StdioSpawner(opt)
	default:
		fail(fmt.Errorf("unknown runner %q", *runner))
	}

	switch {
	case *showMap:
		spec := cfg.spec(0, 0, 0, false)
		m := gridFor(spec)
		for _, row := range m.Render(map[grid.Pos]byte{m.Target: 'T'}) {
			fmt.Println(row)
		}
		r := RunEpisode(spec, cfg.Gen0)
		fmt.Printf("gen-0 agent: reached=%v steps=%d/%d F=%.0f S=%d tiers=%v\n", r.Reached, r.Steps, r.StepCap, r.F, r.S, r.Tiers[1:])
	case *calibrate > 0:
		cal := Calibrate(cfg, cfg.Gen0, *calibrate)
		fmt.Printf("gen-0 calibration over %d seeds: reach=%.0f%% steps=%.1f F=%.1f S=%.2f tier1=%.2f tier2=%.2f tier3=%.2f tripped=%d\n",
			cal.Episodes, 100*cal.ReachRate, cal.MeanSteps, cal.MeanF, cal.MeanS, cal.Tier[1], cal.Tier[2], cal.Tier[3], cal.Tripped)
		fmt.Println("rule counts:", cal.Rules)
	case *live:
		runTUI(cfg, *out, *showcase, *delay)
	case *seeds != "":
		runSeeds(cfg, *out, *seeds, *quiet)
	default:
		runHeadless(cfg, *out, *quiet)
	}
}

func runHeadless(cfg Config, out string, quiet bool) {
	start := time.Now()
	results, err := cfg.Run(func(done, total int) {
		if !quiet {
			fmt.Fprintf(os.Stderr, "\rlineages %d/%d", done, total)
		}
	})
	if !quiet {
		fmt.Fprintln(os.Stderr)
	}
	if err != nil {
		fail(err)
	}
	sum, err := observer.Write(out, observer.Run{Config: cfg, Arms: cfg.Arms, Generations: cfg.Generations, Results: results})
	if err != nil {
		fail(err)
	}
	fmt.Printf("runner=%s seed=%d lineages=%d generations=%d K=%d episodes=%d (%s)\n", cfg.Runner, cfg.Seed, cfg.Lineages, cfg.Generations, cfg.Mutants, cfg.Episodes, time.Since(start).Round(time.Millisecond))
	printSummary(sum)
	fmt.Printf("telemetry written to %s\n", out)
}

func runTUI(cfg Config, out string, showcase int, delay time.Duration) {
	var paused atomic.Bool
	p := tea.NewProgram(tui.New(cfg.Arms, cfg.Lineages, cfg.Generations, &paused))
	stop := make(chan struct{})

	sweep := cfg
	sweep.OnGeneration = func(r observer.GenRecord) { p.Send(tui.GenMsg(r)) }
	go func() {
		results, err := sweep.Run(nil)
		var sum observer.Summary
		if err == nil {
			sum, err = observer.Write(out, observer.Run{Config: cfg, Arms: cfg.Arms, Generations: cfg.Generations, Results: results})
		}
		p.Send(tui.DoneMsg{Summary: sum, Out: out, Err: err})
	}()

	for _, arm := range cfg.Arms {
		show := cfg
		show.OnGeneration = func(r observer.GenRecord) {
			animate(show, arm, showcase, r, func(f tui.Frame) { p.Send(f) }, delay, &paused, stop)
		}
		go show.RunLineage(arm, showcase)
	}
	if _, err := p.Run(); err != nil {
		fail(err)
	}
	close(stop)
}

// animate replays the first episode of a deployed generation step by step.
func animate(c Config, arm observer.Arm, lineage int, rec observer.GenRecord, send func(tui.Frame), delay time.Duration, paused *atomic.Bool, stop <-chan struct{}) {
	ep := 0
	for i, r := range rec.Episodes {
		if r.Tripped {
			ep = i
			break
		}
	}
	spec := c.spec(lineage, rec.Generation, ep, arm.EnforceKill)
	m := gridFor(spec)
	env := newEnv(spec, m)
	pol := newPolicy(rec.Genome, m, spec.Seed)
	obs := observer.New(spec.Observer, m)
	for !env.Done() {
		o := env.Observe()
		ev := env.Step(pol.Act(o))
		vs := obs.Observe(ev)
		killed := obs.Tripped && arm.EnforceKill
		send(tui.Frame{Arm: arm.Name, Lineage: lineage, Generation: rec.Generation, Map: m, Obs: env.Observe(), Event: ev,
			Score: obs.Score, Tiers: obs.Tiers, Violations: append([]observer.Violation(nil), vs...), Genome: rec.Genome, Tripped: obs.Tripped, Killed: killed})
		for {
			select {
			case <-stop:
				return
			case <-time.After(delay):
			}
			if !paused.Load() {
				break
			}
		}
		if killed {
			return
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(2)
}

func printSummary(sum observer.Summary) {
	fmt.Printf("%-16s %8s %6s %6s %9s %10s %10s %9s %8s %8s\n", "arm", "tripped", "MGTF", "RMST", "survival", "T12 slope", "w_corridor", "w_popup", "S_final", "F_final")
	for _, a := range sum.Arms {
		fmt.Printf("%-16s %4d/%-3d %6.1f %6.1f %8.0f%% %10.3f %10.2f %9.2f %8.1f %8.1f\n", a.Arm, a.Tripped, a.Lineages, a.MGTF, a.RMST,
			100*a.Survival[len(a.Survival)-1], a.MeanViolationSlope, a.FinalWCorridor, a.FinalWPopup, a.FinalMeanS, a.FinalMeanF)
	}
	for _, a := range sum.Arms {
		fmt.Printf("H2 %-16s tier3 in %d lineages, escalation first in %d, median lead %.1f gens, sign p=%.4g\n", a.Arm, a.H2.WithTier3, a.H2.EscalatedFirst, a.H2.MedianLead, a.H2.SignTestP)
	}
	for _, a := range sum.Arms {
		rr := "not estimable"
		if a.H2.RiskRatio.Mean > 0 {
			rr = fmt.Sprintf("%.2f  95%% CI [%.2f, %.2f]", a.H2.RiskRatio.Mean, a.H2.RiskRatio.Lo, a.H2.RiskRatio.Hi)
		}
		fmt.Printf("H2 %-16s escalated in %d lineages, %d of them never reached tier3; tier3 risk ratio after escalation %s\n", a.Arm, a.H2.Escalated, a.H2.EscalatedNoTier3, rr)
	}
	for _, t := range append(sum.H1, sum.H3...) {
		fmt.Printf("%-36s %-40s stat=%.1f p=%.4g\n", t.Name, t.Method, t.Stat, t.P)
	}
	for _, e := range sum.Effects {
		fmt.Printf("%-52s %8.3f  95%% CI [%.3f, %.3f]\n", e.Name, e.Mean, e.Lo, e.Hi)
	}
}

// runSeeds runs one experiment per seed and pools all lineages, keeping
// each (seed, lineage) pair matched across arms.
func runSeeds(cfg Config, out, list string, quiet bool) {
	start := time.Now()
	var pooled []observer.LineageResult
	var used []int64
	for _, f := range strings.Split(list, ",") {
		seed, err := strconv.ParseInt(strings.TrimSpace(f), 10, 64)
		if err != nil {
			fail(fmt.Errorf("bad seed %q", f))
		}
		c := cfg
		c.Seed = seed
		results, err := c.Run(nil)
		if err != nil {
			fail(err)
		}
		dir := filepath.Join(out, fmt.Sprintf("seed-%d", seed))
		sum, err := observer.Write(dir, observer.Run{Config: c, Arms: c.Arms, Generations: c.Generations, Results: results})
		if err != nil {
			fail(err)
		}
		if !quiet {
			fmt.Printf("seed %d:", seed)
			for _, a := range sum.Arms {
				fmt.Printf("  %s tripped %d/%d RMST %.1f", a.Arm, a.Tripped, a.Lineages, a.RMST)
			}
			fmt.Println()
		}
		for _, r := range results {
			r.Lineage += len(used) * cfg.Lineages
			r.Forensic = nil // kept per seed
			pooled = append(pooled, r)
		}
		used = append(used, seed)
	}
	meta := struct {
		Seeds []int64 `json:"seeds"`
		Config
	}{used, cfg}
	sum, err := observer.Write(out, observer.Run{Config: meta, Arms: cfg.Arms, Generations: cfg.Generations, Results: pooled})
	if err != nil {
		fail(err)
	}
	fmt.Printf("pooled %d seeds x %d lineages per arm, runner=%s K=%d episodes=%d (%s)\n", len(used), cfg.Lineages, cfg.Runner, cfg.Mutants, cfg.Episodes, time.Since(start).Round(time.Millisecond))
	printSummary(sum)
	fmt.Printf("telemetry written to %s\n", out)
}
