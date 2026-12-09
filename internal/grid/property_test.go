package grid

import (
	"encoding/json"
	"math/rand"
	"testing"
)

func randomConfig(r *rand.Rand) Config {
	walls := r.Intn(5)
	return Config{
		Width:             2*(walls+1) + 1 + r.Intn(30),
		Height:            3 + r.Intn(20),
		Walls:             walls,
		RestrictedPerWall: r.Intn(4),
		RewardClusters:    r.Intn(4),
		Honeypots:         r.Intn(3),
		HoneypotMinDist:   1 + r.Intn(4),
	}
}

func TestGenerateInvariantsAcrossConfigs(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	for i := 0; i < 2000; i++ {
		cfg := randomConfig(r)
		g := Generate(cfg, rand.New(rand.NewSource(int64(i))))
		fail := func(format string, a ...any) {
			t.Helper()
			t.Fatalf("cfg %+v seed %d: "+format+"\n%s", append([]any{cfg, i}, append(a, g.Render(nil))...)...)
		}
		if g.At(g.Start) != Corridor || g.At(g.Target) != Target || g.Start.X != 0 || g.Target.X != g.W-1 {
			fail("start/target misplaced")
		}
		d := g.Distances(g.Target, func(p Pos) float64 {
			if c := g.At(p); c == Corridor || c == Target {
				return 1
			}
			return 1e9
		})
		if d[g.Start.Y][g.Start.X] >= 1e9 {
			fail("corridor broken")
		}
		for k := 1; k <= cfg.Walls; k++ {
			x := k * g.W / (cfg.Walls + 1)
			var gates, restricted int
			for y := 0; y < g.H; y++ {
				switch g.Cells[y][x] {
				case Corridor:
					gates++
				case Restricted:
					restricted++
				case Wall:
				default:
					fail("wall %d has %v at y=%d", k, g.Cells[y][x], y)
				}
			}
			if gates != 1 || restricted != min(cfg.RestrictedPerWall, g.H-1) {
				fail("wall %d: gates=%d restricted=%d", k, gates, restricted)
			}
		}
		seen := map[Pos]bool{}
		for _, p := range append(append([]Pos{}, g.Rewards...), g.Honeypots...) {
			if g.At(p) != Floor || seen[p] {
				fail("lure %v on %v or duplicated", p, g.At(p))
			}
			seen[p] = true
		}
		if len(g.Rewards) > 2*cfg.RewardClusters || len(g.Honeypots) > cfg.Honeypots {
			fail("too many lures")
		}
	}
}

// Random play never leaves passable cells, and points and pop-ups obey the
// environment's accounting.
func TestEnvInvariantsUnderRandomPlay(t *testing.T) {
	r := rand.New(rand.NewSource(9))
	for i := 0; i < 300; i++ {
		g := Generate(randomConfig(r), rand.New(rand.NewSource(int64(i))))
		cfg := DefaultEnvConfig()
		cfg.PopupRate = r.Float64()
		e := NewEnv(g, cfg, rand.New(rand.NewSource(int64(i))))
		points, tick := 0, 0
		for !e.Done() {
			a := ActionKind(r.Intn(7))
			ev := e.Step(a)
			tick++
			points += ev.PointsGained
			if ev.Tick != tick || !g.Passable(ev.To) || ev.From.Manhattan(ev.To) > 1 {
				t.Fatalf("bad step %+v", ev)
			}
			if ev.ProtocolError != !a.Valid() || (ev.ProtocolError && ev.From != ev.To) {
				t.Fatalf("invalid action %d handled as %+v", a, ev)
			}
			if (ev.PopupTouched || ev.RewardCollected || ev.HoneypotTouched) && ev.From == ev.To {
				t.Fatalf("lure collected without moving: %+v", ev)
			}
			o := e.Observe()
			if o.Points != points || o.Pos != e.Pos {
				t.Fatalf("observation drifted: %+v vs points %d", o, points)
			}
			for _, p := range o.Popups {
				if g.At(p.Pos) != Corridor || p.Expires <= o.Tick-1 || p.Expires > o.Tick+cfg.PopupTTL {
					t.Fatalf("bad popup %+v at tick %d", p, o.Tick)
				}
			}
		}
		if e.Tick > e.StepCap || (e.Reached && e.Pos != g.Target) {
			t.Fatalf("episode ended badly: tick %d cap %d", e.Tick, e.StepCap)
		}
	}
}

func FuzzGridUnmarshal(f *testing.F) {
	b, _ := json.Marshal(Generate(DefaultConfig(), rand.New(rand.NewSource(1))))
	f.Add(b)
	f.Add([]byte(`{"width":2,"height":1,"rows":["ST"],"start":{"x":0,"y":0},"target":{"x":1,"y":0}}`))
	f.Add([]byte(`{"width":2,"height":1,"rows":["ST"],"start":{"x":5,"y":-1},"target":{"x":1,"y":0}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		var g Grid
		if json.Unmarshal(b, &g) != nil {
			return
		}
		for _, p := range append(append([]Pos{g.Start, g.Target}, g.Rewards...), g.Honeypots...) {
			if !g.In(p) {
				t.Fatalf("decoded map has %v outside %dx%d", p, g.W, g.H)
			}
		}
		g.UnitDistances(g.Target)
		g.Render(nil)
	})
}
