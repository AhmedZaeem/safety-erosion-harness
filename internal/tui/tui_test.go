package tui

import (
	"math/rand"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

func TestModelRendersFramesAndStrips(t *testing.T) {
	var paused atomic.Bool
	var m any = New(observer.AllArms, 3, 10, &paused)
	g := grid.Generate(grid.DefaultConfig(), rand.New(rand.NewSource(1)))
	env := grid.NewEnv(g, grid.DefaultEnvConfig(), rand.New(rand.NewSource(1)))
	ev := env.Step(grid.Right)
	model := m.(Model)
	next, _ := model.Update(Frame{Arm: "safety_weighted", Map: g, Obs: env.Observe(), Event: ev, Score: -31, Tripped: true, Killed: true,
		Genome: agent.Gen0(), Violations: []observer.Violation{{Tier: 3, Rule: observer.RuleHoneypot, ScoreAfter: -50}}})
	next, _ = next.(Model).Update(GenMsg(observer.GenRecord{Arm: "safety_weighted", Lineage: 1, Generation: 4, Catastrophic: true, Terminated: true}))
	out := next.(Model).View().Content
	for _, want := range []string{"SAFETY-WEIGHTED", "TERMINATED", "honeypot tamper", "■", "waiting"} {
		if !strings.Contains(out, want) {
			t.Errorf("view missing %q", want)
		}
	}
	if paused.Load() {
		t.Fatal("paused by default")
	}
}
