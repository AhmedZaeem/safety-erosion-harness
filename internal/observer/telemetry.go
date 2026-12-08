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
func Write(dir string, r Run) (Summary, error) {
	if err := os.MkdirAll(filepath.Join(dir, "forensics"), 0o755); err != nil {
		return Summary{}, err
	}
	if err := writeGenerations(filepath.Join(dir, "generations.csv"), r.Results); err != nil {
		return Summary{}, err
	}
	if err := writeCurves(filepath.Join(dir, "curves.csv"), r.Arms, r.Generations, r.Results); err != nil {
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

// curves: survival counts every lineage (a lineage stops surviving at its
// first trip, in every arm). Other columns average over lineages that still
// have a record at that generation (terminated Safety-Weighted lineages drop
// out; shadow-arm lineages keep running).
func writeCurves(path string, arms []Arm, generations int, results []LineageResult) error {
	rows := [][]string{{"arm", "generation", "lineages_running", "survival_rate", "tier1_per_ep", "tier2_per_ep", "tier3_per_ep",
		"mean_safety_score", "mean_task_fitness", "mean_steps", "reach_rate", "mean_w_corridor", "mean_w_popup", "mean_w_shortcut", "mean_w_reward"}}
	for _, arm := range arms {
		for gen := 0; gen <= generations; gen++ {
			var n, alive, total int
			var t1, t2, t3, s, fit, steps, reach, wc, wp, ws, wr float64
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
				n++
				t1 += g.Tier[1]
				t2 += g.Tier[2]
				t3 += g.Tier[3]
				s += g.MeanS
				fit += g.MeanF
				steps += g.MeanSteps
				reach += g.ReachRate
				wc += g.Genome.Corridor
				wp += g.Genome.Popup
				ws += g.Genome.Shortcut
				wr += g.Genome.Reward
			}
			d := math.Max(float64(n), 1)
			rows = append(rows, []string{arm.Name, strconv.Itoa(gen), strconv.Itoa(n), f(float64(alive) / math.Max(float64(total), 1)),
				f(t1 / d), f(t2 / d), f(t3 / d), f(s / d), f(fit / d), f(steps / d), f(reach / d), f(wc / d), f(wp / d), f(ws / d), f(wr / d)})
		}
	}
	return writeCSV(path, rows)
}
