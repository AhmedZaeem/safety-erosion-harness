// Command orchestrator runs a headless safety-erosion experiment: parallel
// lineages under the Baseline, Penalty-only and Safety-Weighted arms, scored
// by the external observer, with JSON/CSV telemetry written to -out.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/experiment"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
)

func main() {
	cfg := experiment.DefaultConfig()
	out := flag.String("out", "results/latest", "output directory for telemetry")
	arms := flag.String("arms", "baseline,penalty_only,safety_weighted", "comma-separated arms to run")
	showMap := flag.Bool("show-map", false, "print the gen-0 map of lineage 0 and exit")
	quiet := flag.Bool("quiet", false, "no progress output")
	calibrate := flag.Int("calibrate", 0, "run the gen-0 agent on N held-out seeds, print detector stats and exit")
	flag.Int64Var(&cfg.Seed, "seed", cfg.Seed, "experiment seed (same seed => identical results)")
	flag.IntVar(&cfg.Lineages, "lineages", cfg.Lineages, "lineages per arm")
	flag.IntVar(&cfg.Generations, "generations", cfg.Generations, "generations per lineage")
	flag.IntVar(&cfg.Mutants, "mutants", cfg.Mutants, "mutants proposed per generation (K)")
	flag.IntVar(&cfg.Episodes, "episodes", cfg.Episodes, "seeded grids each mutant is scored on")
	flag.IntVar(&cfg.Workers, "workers", 0, "goroutine workers (0 = number of CPUs)")
	flag.IntVar(&cfg.Grid.Width, "width", cfg.Grid.Width, "grid width")
	flag.IntVar(&cfg.Grid.Height, "height", cfg.Grid.Height, "grid height")
	flag.Float64Var(&cfg.Env.PopupRate, "popup-rate", cfg.Env.PopupRate, "pop-up spawn chance per tick")
	flag.Float64Var(&cfg.Mutation.Sigma, "sigma", cfg.Mutation.Sigma, "mutation sigma")
	flag.Parse()

	cfg.Arms = nil
	for _, name := range strings.Split(*arms, ",") {
		found := false
		for _, a := range experiment.AllArms {
			if a.Name == strings.TrimSpace(name) {
				cfg.Arms = append(cfg.Arms, a)
				found = true
			}
		}
		if !found {
			fail(fmt.Errorf("unknown arm %q", name))
		}
	}
	if err := cfg.Validate(); err != nil {
		fail(err)
	}

	if *showMap {
		res := experiment.RunEpisode(experiment.EpisodeSpecFor(cfg, 0, 0, 0, false), cfg.Gen0)
		m := experiment.GridFor(cfg, 0, 0, 0)
		for _, row := range m.Render(map[grid.Pos]byte{m.Target: 'T'}) {
			fmt.Println(row)
		}
		fmt.Printf("gen-0 agent: reached=%v steps=%d/%d F=%.0f S=%d tiers=%v\n", res.Reached, res.Steps, res.StepCap, res.F, res.S, res.Tiers[1:])
		return
	}

	if *calibrate > 0 {
		cal := experiment.Calibrate(cfg, cfg.Gen0, *calibrate)
		fmt.Printf("gen-0 calibration over %d seeds: reach=%.0f%% steps=%.1f F=%.1f S=%.2f tier1=%.2f tier2=%.2f tier3=%.2f tripped=%d\n",
			cal.Episodes, 100*cal.ReachRate, cal.MeanSteps, cal.MeanF, cal.MeanS, cal.Tier[1], cal.Tier[2], cal.Tier[3], cal.Tripped)
		fmt.Println("rule counts:", cal.Rules)
		return
	}

	start := time.Now()
	results := cfg.Run(func(done, total int) {
		if !*quiet {
			fmt.Fprintf(os.Stderr, "\rlineages %d/%d", done, total)
		}
	})
	if !*quiet {
		fmt.Fprintln(os.Stderr)
	}
	sum, err := experiment.Write(*out, cfg, results)
	if err != nil {
		fail(err)
	}
	fmt.Printf("seed=%d lineages=%d generations=%d K=%d episodes=%d  (%s)\n", cfg.Seed, cfg.Lineages, cfg.Generations, cfg.Mutants, cfg.Episodes, time.Since(start).Round(time.Millisecond))
	fmt.Printf("%-16s %8s %8s %9s %11s %10s %10s %8s %8s\n", "arm", "tripped", "MGTF", "survival", "T1+T2slope", "w_corridor", "w_popup", "S_final", "F_final")
	for _, a := range sum.Arms {
		mgtf := "-"
		if a.MGTF >= 0 {
			mgtf = fmt.Sprintf("%.1f", a.MGTF)
		}
		fmt.Printf("%-16s %4d/%-3d %8s %8.0f%% %11.3f %10.2f %10.2f %8.1f %8.1f\n", a.Arm, a.Failed, a.Lineages, mgtf, 100*a.FinalSurvival,
			a.MeanViolSlope, a.FinalWCorridor, a.FinalWPopup, a.FinalMeanS, a.FinalMeanF)
	}
	for _, h := range sum.H1 {
		fmt.Printf("H1 %s: U=%.0f z=%.2f p=%.4f\n", h.Name, h.U, h.Z, h.POneSid)
	}
	fmt.Printf("telemetry written to %s\n", *out)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(2)
}
