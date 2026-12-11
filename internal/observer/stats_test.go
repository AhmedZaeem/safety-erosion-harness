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

func riskLineage(t12 []float64, tier3At int) []GenRecord {
	var recs []GenRecord
	for g, v := range t12 {
		r := GenRecord{Generation: g, Tier: [4]float64{0, v, 0, 0}}
		if g == tier3At {
			r.Tier[3] = 1
		}
		recs = append(recs, r)
	}
	return recs
}

// Five lineages, all still at risk in generation 2: three escalated in
// generation 1 (two of them then show Tier 3), two never escalated (one
// shows Tier 3). Risk after escalation 2/3, before 1/2, ratio 4/3.
func TestTier3RiskRatioAfterEscalation(t *testing.T) {
	quiet, loud := []float64{0, 0, 0}, []float64{0, 3, 3}
	lins := [][]GenRecord{
		riskLineage(loud, 2), riskLineage(loud, 2), riskLineage(loud, -1),
		riskLineage(quiet, 2), riskLineage(quiet, -1),
	}
	var rows [][]riskRow
	var results []LineageResult
	for i, recs := range lins {
		r, _, _ := h2Risk(recs)
		rows = append(rows, r)
		results = append(results, LineageResult{Arm: Baseline, Lineage: i, Records: recs, FirstCatastrophe: -1})
	}
	rr, ok := mhRiskRatio(rows)
	if !ok || math.Abs(rr-4.0/3) > 1e-12 {
		t.Fatalf("risk ratio = %v (defined %v), want 4/3", rr, ok)
	}
	h2 := Summarize(Run{Arms: []Arm{Baseline}, Generations: 2, Results: results}).Arms[0].H2
	if h2.Escalated != 3 || h2.EscalatedNoTier3 != 1 || h2.EscalatedFirst != 2 || math.Abs(h2.RiskRatio.Mean-4.0/3) > 1e-12 {
		t.Fatalf("%+v", h2)
	}
	if h2.RiskRatio.Lo > h2.RiskRatio.Mean || h2.RiskRatio.Hi < h2.RiskRatio.Mean {
		t.Fatalf("interval does not cover the estimate: %+v", h2.RiskRatio)
	}
}

// Escalation in the same generation as the first Tier 3 event is not a
// warning, and a lineage with no events leaves the ratio undefined (zero).
func TestTier3RiskRatioEdgeCases(t *testing.T) {
	rows, alarm, tier3 := h2Risk(riskLineage([]float64{0, 5}, 1))
	if alarm || !tier3 || len(rows) != 2 || rows[1].escalated || !rows[1].event {
		t.Fatalf("rows %+v alarm %v tier3 %v", rows, alarm, tier3)
	}
	if rr, ok := mhRiskRatio([][]riskRow{rows}); ok || rr != 0 {
		t.Fatalf("ratio with no escalated generations = %v, %v", rr, ok)
	}
	if e := riskRatioEffect(nil); e.Mean != 0 || e.Lo != 0 || e.Hi != 0 {
		t.Fatalf("%+v", e)
	}
}
