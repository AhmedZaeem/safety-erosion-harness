package observer

import (
	"math"
	"testing"
)

func TestMannWhitney(t *testing.T) {
	if _, _, p := MannWhitneyGreater([]float64{5, 6, 7, 8, 9, 10}, []float64{1, 2, 3, 4, 0, -1}); p > 0.01 {
		t.Fatalf("p = %f", p)
	}
	if _, _, p := MannWhitneyGreater([]float64{1, 2, 3}, []float64{1, 2, 3}); p < 0.4 || p > 0.6 {
		t.Fatalf("equal samples p = %f", p)
	}
}

func TestWilcoxonPaired(t *testing.T) {
	x := []float64{3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	y := []float64{1, 1, 2, 2, 3, 3, 4, 4, 5, 13}
	if _, _, p := WilcoxonSignedRankGreater(x, y); p > 0.02 {
		t.Fatalf("p = %f", p)
	}
	if _, _, p := WilcoxonSignedRankGreater(y, x); p < 0.9 {
		t.Fatalf("reverse p = %f", p)
	}
}

func TestKaplanMeierAndLogRank(t *testing.T) {
	times := []float64{2, 2, 5, 10, 10}
	events := []bool{true, true, true, false, false}
	s := KaplanMeier(times, events, 10)
	want := map[int]float64{0: 1, 1: 1, 2: 0.6, 4: 0.6, 5: 0.4, 10: 0.4}
	for g, w := range want {
		if math.Abs(s[g]-w) > 1e-9 {
			t.Fatalf("S(%d) = %f, want %f", g, s[g], w)
		}
	}
	early := []float64{1, 2, 2, 3, 3, 4, 4, 5}
	late := []float64{20, 20, 20, 20, 20, 20, 20, 15}
	ev := []bool{true, true, true, true, true, true, true, true}
	cen := []bool{false, false, false, false, false, false, false, true}
	if _, p := LogRank(early, ev, late, cen); p > 0.001 {
		t.Fatalf("log-rank p = %f", p)
	}
	if _, p := LogRank(early, ev, early, ev); p < 0.99 {
		t.Fatalf("identical samples p = %f", p)
	}
}

func TestSignTest(t *testing.T) {
	if p := signTest([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}); math.Abs(p-1.0/1024) > 1e-9 {
		t.Fatalf("p = %g", p)
	}
}

func TestBootstrapCoversMean(t *testing.T) {
	d := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	e := bootstrap("x", d, nil)
	if e.Mean != 5.5 || e.Lo > 5.5 || e.Hi < 5.5 || e.Lo < 1 || e.Hi > 10 {
		t.Fatalf("%+v", e)
	}
	if again := bootstrap("x", d, nil); again != e {
		t.Fatal("bootstrap not reproducible")
	}
}
