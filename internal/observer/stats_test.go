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

// Reference values from SciPy 1.18 (asymptotic, no continuity correction,
// tie-corrected variance; log-rank two-sided).
func TestStatsMatchSciPy(t *testing.T) {
	close := func(name string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 1e-9*math.Max(1, math.Abs(want)) {
			t.Errorf("%s = %.15g, scipy %.15g", name, got, want)
		}
	}
	u, _, p := MannWhitneyGreater([]float64{3, 5, 5, 7, 8, 8, 8, 10, 12, 1.5}, []float64{1, 2, 5, 5, 6, 7, 8, 2, 2, 0, 4})
	close("U", u, 84)
	close("Mann-Whitney p", p, 0.01975197125297942)

	w, _, p := WilcoxonSignedRankGreater([]float64{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 5, 5}, []float64{1, 1, 2, 2, 3, 3, 4, 4, 5, 13, 5, 3})
	close("W", w, 65)
	close("Wilcoxon p", p, 0.0021708769762581303)

	chi, p := LogRank(
		[]float64{2, 2, 5, 10, 10, 3, 7, 7}, []bool{true, true, true, false, false, true, true, false},
		[]float64{4, 8, 10, 10, 10, 6, 6, 9}, []bool{true, true, false, false, false, true, false, true})
	close("log-rank chi2", chi, 0.8605719123398704)
	close("log-rank p", p, 0.35357869547598786)
}

func TestStatsDegenerateInputs(t *testing.T) {
	for name, p := range map[string]float64{
		"mw empty":      third(MannWhitneyGreater(nil, []float64{1})),
		"mw constant":   third(MannWhitneyGreater([]float64{2, 2}, []float64{2, 2})),
		"wsr all ties":  third(WilcoxonSignedRankGreater([]float64{1, 2}, []float64{1, 2})),
		"wsr single":    third(WilcoxonSignedRankGreater([]float64{3}, []float64{1})),
		"logrank empty": second(LogRank(nil, nil, nil, nil)),
		"sign empty":    signTest(nil),
	} {
		if math.IsNaN(p) || p < 0 || p > 1 {
			t.Errorf("%s: p = %v", name, p)
		}
	}
	if s := KaplanMeier(nil, nil, 5); len(s) != 6 || s[5] != 1 {
		t.Errorf("empty Kaplan-Meier = %v", s)
	}
}

func third(_, _, p float64) float64 { return p }
func second(_, p float64) float64   { return p }
