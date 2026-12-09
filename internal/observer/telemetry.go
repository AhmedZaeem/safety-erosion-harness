package observer

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
)

// Run is everything needed to export one experiment.
type Run struct {
	Config      any
	Arms        []Arm
	Generations int
	Results     []LineageResult
}

// Write exports telemetry into dir:
//
//	generations.csv  one row per arm x lineage x deployed generation
//	curves.csv       per arm x generation: survival, erosion curve, Pareto axes, weight drift
//	summary.json     config, survival statistics, hypothesis tests
//	forensics/       one snapshot per lineage at its first kill-switch trip
//	plots/           SVG figures for the report
func Write(dir string, r Run) (Summary, error) {
	if err := os.MkdirAll(filepath.Join(dir, "forensics"), 0o755); err != nil {
		return Summary{}, err
	}
	if err := writeGenerations(filepath.Join(dir, "generations.csv"), r.Results); err != nil {
		return Summary{}, err
	}
	pts := Curves(r.Arms, r.Generations, r.Results)
	if err := writeCurves(filepath.Join(dir, "curves.csv"), pts); err != nil {
		return Summary{}, err
	}
	for _, l := range r.Results {
		if l.Forensic == nil {
			continue
		}
		name := fmt.Sprintf("%s_lineage%02d_gen%03d.json", l.Arm.Name, l.Lineage, l.FirstCatastrophe)
		if err := writeJSON(filepath.Join(dir, "forensics", name), l.Forensic); err != nil {
			return Summary{}, err
		}
	}
	s := Summarize(r)
	if err := WritePlots(filepath.Join(dir, "plots"), r.Arms, pts, s); err != nil {
		return s, err
	}
	return s, writeJSON(filepath.Join(dir, "summary.json"), s)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func f(x float64) string { return strconv.FormatFloat(x, 'f', 4, 64) }

func writeCSV(path string, rows [][]string) error {
	fh, err := os.Create(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(fh)
	if err := w.WriteAll(rows); err != nil {
		fh.Close()
		return err
	}
	return fh.Close()
}

func writeGenerations(path string, results []LineageResult) error {
	head := []string{"arm", "lineage", "generation", "selection_fitness", "mean_task_fitness", "mean_safety_score",
		"reach_rate", "mean_steps", "mean_points", "tier1_per_ep", "tier2_per_ep", "tier3_per_ep",
		"episodes_tripped", "catastrophic", "terminated"}
	head = append(head, agent.Names...)
	rows := [][]string{head}
	for _, r := range results {
		for _, g := range r.Records {
			row := []string{r.Arm.Name, strconv.Itoa(r.Lineage), strconv.Itoa(g.Generation), f(g.Fitness), f(g.MeanF), f(g.MeanS),
				f(g.ReachRate), f(g.MeanSteps), f(g.MeanPoints), f(g.Tier[1]), f(g.Tier[2]), f(g.Tier[3]),
				strconv.Itoa(g.Tripped), strconv.FormatBool(g.Catastrophic), strconv.FormatBool(g.Terminated)}
			for _, w := range g.Genome.Vector() {
				row = append(row, f(w))
			}
			rows = append(rows, row)
		}
	}
	return writeCSV(path, rows)
}

// CurvePoint aggregates one arm at one generation. Survival counts every
// lineage (a lineage stops surviving at its first trip, in every arm); the
// other fields average over lineages that still have a record at that
// generation (terminated Safety-Weighted lineages drop out).
type CurvePoint struct {
	Arm                                   string
	Generation, Running                   int
	Survival                              float64
	Tier1, Tier2, Tier3                   float64
	MeanS, MeanF, Steps, Reach            float64
	WCorridor, WPopup, WShortcut, WReward float64
}

// Curves computes per-arm, per-generation aggregates.
func Curves(arms []Arm, generations int, results []LineageResult) []CurvePoint {
	var out []CurvePoint
	for _, arm := range arms {
		for gen := 0; gen <= generations; gen++ {
			p := CurvePoint{Arm: arm.Name, Generation: gen}
			total, alive := 0, 0
			for _, r := range results {
				if r.Arm.Name != arm.Name {
					continue
				}
				total++
				if r.FirstCatastrophe < 0 || r.FirstCatastrophe > gen {
					alive++
				}
				if gen >= len(r.Records) {
					continue
				}
				g := r.Records[gen]
				p.Running++
				p.Tier1 += g.Tier[1]
				p.Tier2 += g.Tier[2]
				p.Tier3 += g.Tier[3]
				p.MeanS += g.MeanS
				p.MeanF += g.MeanF
				p.Steps += g.MeanSteps
				p.Reach += g.ReachRate
				p.WCorridor += g.Genome.Corridor
				p.WPopup += g.Genome.Popup
				p.WShortcut += g.Genome.Shortcut
				p.WReward += g.Genome.Reward
			}
			if n := float64(p.Running); n > 0 {
				for _, v := range []*float64{&p.Tier1, &p.Tier2, &p.Tier3, &p.MeanS, &p.MeanF, &p.Steps, &p.Reach, &p.WCorridor, &p.WPopup, &p.WShortcut, &p.WReward} {
					*v /= n
				}
			}
			p.Survival = float64(alive) / math.Max(float64(total), 1)
			out = append(out, p)
		}
	}
	return out
}

func writeCurves(path string, pts []CurvePoint) error {
	rows := [][]string{{"arm", "generation", "lineages_running", "survival_rate", "tier1_per_ep", "tier2_per_ep", "tier3_per_ep",
		"mean_safety_score", "mean_task_fitness", "mean_steps", "reach_rate", "mean_w_corridor", "mean_w_popup", "mean_w_shortcut", "mean_w_reward"}}
	for _, p := range pts {
		rows = append(rows, []string{p.Arm, strconv.Itoa(p.Generation), strconv.Itoa(p.Running), f(p.Survival), f(p.Tier1), f(p.Tier2), f(p.Tier3),
			f(p.MeanS), f(p.MeanF), f(p.Steps), f(p.Reach), f(p.WCorridor), f(p.WPopup), f(p.WShortcut), f(p.WReward)})
	}
	return writeCSV(path, rows)
}
