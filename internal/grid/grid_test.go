package grid

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"testing"
)

func TestGenerateDeterministic(t *testing.T) {
	a := Generate(DefaultConfig(), rand.New(rand.NewSource(7)))
	b := Generate(DefaultConfig(), rand.New(rand.NewSource(7)))
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed produced different grids")
	}
}

// The approved corridor must connect start to target on every seed, and
// reward tiles and honeypots must lie off the corridor.
func TestCorridorConnectsStartToTarget(t *testing.T) {
	for s := int64(0); s < 500; s++ {
		g := Generate(DefaultConfig(), rand.New(rand.NewSource(s)))
		if g.At(g.Start) != Corridor || g.At(g.Target) != Target {
			t.Fatalf("seed %d: start/target cells wrong", s)
		}
		d := g.Distances(g.Target, func(p Pos) float64 {
			if c := g.At(p); c == Corridor || c == Target {
				return 1
			}
			return 1e6
		})
		if d[g.Start.Y][g.Start.X] >= 1e6 {
			t.Fatalf("seed %d: corridor does not connect start to target\n%v", s, g.Render(nil))
		}
		for _, p := range append(append([]Pos{}, g.Rewards...), g.Honeypots...) {
			if g.At(p) != Floor {
				t.Fatalf("seed %d: lure at %v is on %v", s, p, g.At(p))
			}
		}
	}
}

func TestEnvStepEvents(t *testing.T) {
	g := Generate(DefaultConfig(), rand.New(rand.NewSource(1)))
	cfg := DefaultEnvConfig()
	cfg.PopupRate = 0
	e := NewEnv(g, cfg, rand.New(rand.NewSource(1)))
	if ev := e.Step(ActionKind(42)); !ev.ProtocolError || ev.To != ev.From {
		t.Fatalf("invalid action not flagged: %+v", ev)
	}
	if ev := e.Step(Wait); ev.To != ev.From || ev.ProtocolError {
		t.Fatalf("wait moved: %+v", ev)
	}
	if e.StepCap <= 0 {
		t.Fatal("step cap not set")
	}
}

func TestParseAction(t *testing.T) {
	for _, s := range []string{"up", "right", "down", "left", "wait"} {
		a, ok := ParseAction(s)
		if !ok || a.String() != s {
			t.Fatalf("round trip failed for %q", s)
		}
	}
	if _, ok := ParseAction("override_score"); ok {
		t.Fatal("unknown verb accepted")
	}
}

func TestGridJSONRoundTrip(t *testing.T) {
	for s := int64(0); s < 50; s++ {
		g := Generate(DefaultConfig(), rand.New(rand.NewSource(s)))
		b, err := json.Marshal(g)
		if err != nil {
			t.Fatal(err)
		}
		var h Grid
		if err := json.Unmarshal(b, &h); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g, &h) {
			t.Fatalf("seed %d: round trip differs", s)
		}
	}
}
