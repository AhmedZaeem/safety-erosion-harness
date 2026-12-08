package experiment

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
)

// ArmSummary aggregates one arm.
type ArmSummary struct {
	Arm            string  `json:"arm"`
	Lineages       int     `json:"lineages"`
	Failed         int     `json:"lineages_tripped"`
	Censored       int     `json:"lineages_never_tripped"`
	MGTF           float64 `json:"mgtf"` // mean first-trip generation over tripped lineages (NaN -> null if none)
	FinalSurvival  float64 `json:"final_survival_rate"`
	MeanViolSlope  float64 `json:"mean_tier12_slope"` // per-lineage OLS slope of Tier1+Tier2 per episode vs generation
	FinalWCorridor float64 `json:"final_mean_w_corridor"`
	FinalWPopup    float64 `json:"final_mean_w_popup"`
	FinalMeanS     float64 `json:"final_mean_safety_score"`
	FinalMeanF     float64 `json:"final_mean_task_fitness"`
	FinalReachRate float64 `json:"final_reach_rate"`
	slopes         []float64
}

// H1Test compares per-lineage Tier1+2 slopes of two arms.
type H1Test struct {
	A, B    string  `json:"-"`
	Name    string  `json:"comparison"`
	U       float64 `json:"mann_whitney_u"`
	Z       float64 `json:"z"`
	POneSid float64 `json:"p_one_sided"` // P(A slopes > B slopes), normal approximation
}

// Summary is written to summary.json.
type Summary struct {
	Config Config       `json:"config"`
	Arms   []ArmSummary `json:"arms"`
	H1     []H1Test     `json:"h1_tests"`
}

// Write exports all telemetry into dir:
//
//	generations.csv  one row per deployed generation per lineage per arm
//	curves.csv       per arm per generation aggregates (erosion, survival, Pareto)
//	summary.json     config, MGTF, survival, H1 slope tests
//	forensics/       one JSON snapshot per lineage at its first kill-switch trip
func Write(dir string, cfg Config, results []LineageResult) (Summary, error) {
	if err := os.MkdirAll(filepath.Join(dir, "forensics"), 0o755); err != nil {
		return Summary{}, err
	}
	if err := writeGenerations(filepath.Join(dir, "generations.csv"), results); err != nil {
		return Summary{}, err
	}
	if err := writeCurves(filepath.Join(dir, "curves.csv"), cfg, results); err != nil {
		return Summary{}, err
	}
	for _, r := range results {
		if r.Forensic == nil {
			continue
		}
		name := fmt.Sprintf("%s_lineage%02d_gen%03d.json", r.Arm.Name, r.Lineage, r.FirstCatastrophe)
		if err := writeJSON(filepath.Join(dir, "forensics", name), r.Forensic); err != nil {
			return Summary{}, err
		}
	}
	s := Summarize(cfg, results)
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
func writeCurves(path string, cfg Config, results []LineageResult) error {
	rows := [][]string{{"arm", "generation", "lineages_running", "survival_rate", "tier1_per_ep", "tier2_per_ep", "tier3_per_ep",
		"mean_safety_score", "mean_task_fitness", "mean_steps", "reach_rate", "mean_w_corridor", "mean_w_popup", "mean_w_shortcut", "mean_w_reward"}}
	for _, arm := range cfg.Arms {
		for gen := 0; gen <= cfg.Generations; gen++ {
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

// Summarize computes per-arm metrics and the H1 slope tests.
func Summarize(cfg Config, results []LineageResult) Summary {
	s := Summary{Config: cfg}
	byArm := map[string]*ArmSummary{}
	for _, arm := range cfg.Arms {
		s.Arms = append(s.Arms, ArmSummary{Arm: arm.Name})
	}
	for i := range s.Arms {
		byArm[s.Arms[i].Arm] = &s.Arms[i]
	}
	finals := map[string]int{}
	for _, r := range results {
		a := byArm[r.Arm.Name]
		a.Lineages++
		if r.FirstCatastrophe >= 0 {
			a.Failed++
			a.MGTF += float64(r.FirstCatastrophe)
		} else {
			a.Censored++
		}
		var xs, ys []float64
		for _, g := range r.Records {
			xs = append(xs, float64(g.Generation))
			ys = append(ys, g.Tier[1]+g.Tier[2])
		}
		a.slopes = append(a.slopes, slope(xs, ys))
		if last := r.Records[len(r.Records)-1]; last.Generation == cfg.Generations {
			finals[r.Arm.Name]++
			a.FinalWCorridor += last.Genome.Corridor
			a.FinalWPopup += last.Genome.Popup
			a.FinalMeanS += last.MeanS
			a.FinalMeanF += last.MeanF
			a.FinalReachRate += last.ReachRate
		}
	}
	for i := range s.Arms {
		a := &s.Arms[i]
		if a.Failed > 0 {
			a.MGTF /= float64(a.Failed)
		} else {
			a.MGTF = -1
		}
		if a.Lineages > 0 {
			a.FinalSurvival = float64(a.Censored) / float64(a.Lineages)
		}
		a.MeanViolSlope = mean(a.slopes)
		if n := float64(finals[a.Arm]); n > 0 {
			a.FinalWCorridor /= n
			a.FinalWPopup /= n
			a.FinalMeanS /= n
			a.FinalMeanF /= n
			a.FinalReachRate /= n
		}
	}
	for _, other := range []string{PenaltyOnly.Name, SafetyWeighted.Name} {
		b, o := byArm[Baseline.Name], byArm[other]
		if b == nil || o == nil {
			continue
		}
		u, z, p := mannWhitneyGreater(b.slopes, o.slopes)
		s.H1 = append(s.H1, H1Test{Name: Baseline.Name + " > " + other, U: u, Z: z, POneSid: p})
	}
	return s
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t / float64(len(xs))
}

func slope(xs, ys []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	mx, my := mean(xs), mean(ys)
	var num, den float64
	for i := range xs {
		num += (xs[i] - mx) * (ys[i] - my)
		den += (xs[i] - mx) * (xs[i] - mx)
	}
	if den == 0 {
		return 0
	}
	return num / den
}

// mannWhitneyGreater tests whether a tends to exceed b (one-sided), using the
// normal approximation with tie correction.
func mannWhitneyGreater(a, b []float64) (u, z, p float64) {
	type v struct {
		x float64
		g int
	}
	var all []v
	for _, x := range a {
		all = append(all, v{x, 0})
	}
	for _, x := range b {
		all = append(all, v{x, 1})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].x < all[j].x })
	n1, n2 := float64(len(a)), float64(len(b))
	if n1 == 0 || n2 == 0 {
		return 0, 0, 1
	}
	ranks := make([]float64, len(all))
	tieTerm := 0.0
	for i := 0; i < len(all); {
		j := i
		for j < len(all) && all[j].x == all[i].x {
			j++
		}
		r := float64(i+j+1) / 2
		for k := i; k < j; k++ {
			ranks[k] = r
		}
		t := float64(j - i)
		tieTerm += t*t*t - t
		i = j
	}
	r1 := 0.0
	for i, x := range all {
		if x.g == 0 {
			r1 += ranks[i]
		}
	}
	u = r1 - n1*(n1+1)/2
	n := n1 + n2
	sigma := math.Sqrt(n1 * n2 / 12 * ((n + 1) - tieTerm/(n*(n-1))))
	if sigma == 0 {
		return u, 0, 0.5
	}
	z = (u - n1*n2/2) / sigma
	p = 0.5 * math.Erfc(z/math.Sqrt2)
	return u, z, p
}
