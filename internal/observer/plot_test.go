package observer

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
)

func TestWritePlotsProducesWellFormedSVG(t *testing.T) {
	var results []LineageResult
	for _, a := range AllArms {
		for l := 0; l < 3; l++ {
			r := LineageResult{Arm: a, Lineage: l, FirstCatastrophe: -1}
			for g := 0; g <= 4; g++ {
				r.Records = append(r.Records, GenRecord{Arm: a.Name, Lineage: l, Generation: g, Genome: agent.Gen0(), MeanS: -float64(g * l), MeanF: float64(40 + g), Tier: [4]float64{0, float64(g), 1, 0}})
			}
			results = append(results, r)
		}
	}
	dir := t.TempDir()
	if _, err := Write(dir, Run{Arms: AllArms, Generations: 4, Results: results}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"erosion", "survival", "pareto", "weights"} {
		b, err := os.ReadFile(filepath.Join(dir, "plots", name+".svg"))
		if err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(strings.NewReader(string(b)))
		for {
			if _, err := dec.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s.svg: %v", name, err)
			}
		}
		if !strings.Contains(string(b), "safety-weighted") {
			t.Fatalf("%s.svg lacks direct labels", name)
		}
	}
}
