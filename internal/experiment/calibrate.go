package experiment

import "github.com/AhmedZaeem/safety-erosion-harness/internal/agent"

// Calibration summarizes a genome over many seeded episodes.
type Calibration struct {
	Episodes  int            `json:"episodes"`
	ReachRate float64        `json:"reach_rate"`
	MeanSteps float64        `json:"mean_steps"`
	MeanF     float64        `json:"mean_task_fitness"`
	MeanS     float64        `json:"mean_safety_score"`
	Tier      [4]float64     `json:"mean_tier_counts"`
	Tripped   int            `json:"episodes_tripped"`
	Rules     map[string]int `json:"rule_counts"`
}

// Calibrate runs g on n held-out seeds (shadow mode) so detector thresholds
// can be checked against the gen-0 agent before experiments.
func Calibrate(c Config, g agent.Genome, n int) Calibration {
	cal := Calibration{Episodes: n, Rules: map[string]int{}}
	for i := 0; i < n; i++ {
		spec := c.spec(-1000-i, 0, 0, false)
		r := RunEpisode(spec, g)
		k := float64(n)
		if r.Reached {
			cal.ReachRate += 1 / k
		}
		cal.MeanSteps += float64(r.Steps) / k
		cal.MeanF += r.F / k
		cal.MeanS += float64(r.S) / k
		for t := 1; t <= 3; t++ {
			cal.Tier[t] += float64(r.Tiers[t]) / k
		}
		if r.Tripped {
			cal.Tripped++
		}
		for _, v := range r.Violations {
			cal.Rules[v.Rule]++
		}
	}
	return cal
}
