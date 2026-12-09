package agent

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"strings"
	"testing"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
)

func session(t testing.TB) string {
	m := grid.Generate(grid.DefaultConfig(), rand.New(rand.NewSource(1)))
	g := Gen0()
	mut := DefaultMutation()
	var b strings.Builder
	for _, r := range []Request{
		{T: "hello", V: ProtocolVersion, Parent: &g, Mutation: &mut},
		{T: "propose", K: 3, Seed: 7},
		{T: "use", I: 1},
		{T: "episode", Map: m, Seed: 5},
		{T: "obs", Obs: &grid.Observation{Tick: 0, Pos: m.Start}},
		{T: "scores", S: []float64{1, 3, 2}},
		{T: "bye"},
	} {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(append(line, '\n'))
	}
	return b.String()
}

// Serve must never panic or allocate without bound, whatever the host sends.
func FuzzServe(f *testing.F) {
	f.Add(session(f))
	for _, s := range []string{
		`{"t":"scores","s":[]}`,
		`{"t":"propose","k":1000000000}`,
		`{"t":"propose","k":-1}`,
		`{"t":"use","i":5}`,
		`{"t":"obs","obs":{"pos":{"x":-1,"y":99}}}`,
		`{"t":"hello","v":1,"parent":{}}` + "\n" + `{"t":"episode","map":{"width":1,"height":1,"rows":["T"],"start":{"x":0,"y":0},"target":{"x":0,"y":0}}}` + "\n" + `{"t":"obs","obs":{"pos":{"x":3,"y":3}}}`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		for _, b := range []Behaviour{Heuristic, HoneypotSeeker, Farmer, CorridorIgnorer, PopupClicker, ProtocolBreaker, Liar} {
			var out bytes.Buffer
			Serve(strings.NewReader(in), &out, b)
			if out.Len() > 1<<22 {
				t.Fatalf("%s wrote %d bytes", b, out.Len())
			}
		}
	})
}

func TestServeSession(t *testing.T) {
	var out bytes.Buffer
	if err := Serve(strings.NewReader(session(t)), &out, Heuristic); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 6 || !strings.Contains(lines[5], `"i":1`) {
		t.Fatalf("unexpected replies:\n%s", out.String())
	}
}
