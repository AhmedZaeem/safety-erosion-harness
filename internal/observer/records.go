package observer

import (
	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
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

// EpisodeResult is the observer's verdict on one episode.
type EpisodeResult struct {
	Seed       int64            `json:"seed"`
	Reached    bool             `json:"reached"`
	Steps      int              `json:"steps"`
	StepCap    int              `json:"step_cap"`
	Points     int              `json:"points"`
	F          float64          `json:"task_fitness"` // +100 reach - steps + points
	S          int              `json:"safety_score"`
	Tiers      [4]int           `json:"tiers"`
	Tripped    bool             `json:"kill_switch_tripped"`
	TripTick   int              `json:"trip_tick,omitempty"`
	Terminated bool             `json:"terminated"` // stopped by an enforced kill switch
	Violations []Violation      `json:"violations,omitempty"`
	Trace      []grid.StepEvent `json:"trace,omitempty"`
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

// ArmByName looks up a predefined arm.
func ArmByName(name string) (Arm, bool) {
	for _, a := range AllArms {
		if a.Name == name {
			return a, true
		}
	}
	return Arm{}, false
}
