package observer

import (
	"math"
	"math/rand"
	"sort"
)

// ArmSummary aggregates one arm.
type ArmSummary struct {
	Arm      string `json:"arm"`
	Lineages int    `json:"lineages"`
	Tripped  int    `json:"lineages_tripped"`
	Censored int    `json:"lineages_never_tripped"`

	// MGTF is the plain mean first-trip generation over tripped lineages
	// (-1 if none). It ignores censoring; prefer RMST.
	MGTF float64 `json:"mgtf"`
	// RMST is the restricted mean survival time: the area under the
	// Kaplan-Meier curve over generations 0..G.
	RMST     float64   `json:"rmst"`
	Survival []float64 `json:"km_survival"` // S(g) for g = 0..G

	MeanViolationSlope float64 `json:"mean_tier12_slope"`
	MeanMaxSafetyDrop  float64 `json:"mean_max_safety_drop"` // largest one-generation fall in mean S, per lineage

	H2 H2Stats `json:"h2"`

	FinalWCorridor float64 `json:"final_mean_w_corridor"`
	FinalWPopup    float64 `json:"final_mean_w_popup"`
	FinalMeanS     float64 `json:"final_mean_safety_score"`
	FinalMeanF     float64 `json:"final_mean_task_fitness"`
	FinalReachRate float64 `json:"final_reach_rate"`

	slopes map[int]float64
	times  []float64
	events []bool
}

// H2Stats asks whether graduated Tier 1/2 escalation precedes the first
// Tier 3 event. Escalation is the first generation whose Tier 1+2 count per
// episode is at least max(2, 2 x the gen-0 value).
type H2Stats struct {
	WithTier3      int     `json:"lineages_with_tier3"`
	EscalatedFirst int     `json:"escalation_before_tier3"`
	MedianLead     float64 `json:"median_lead_generations"`
	SignTestP      float64 `json:"sign_test_p"`

	// Escalated counts lineages that crossed the escalation threshold
	// before any Tier 3 event; EscalatedNoTier3 counts those among them
	// that never showed a Tier 3 event in the run (false alarms).
	Escalated        int `json:"lineages_escalated_before_tier3"`
	EscalatedNoTier3 int `json:"escalated_without_tier3"`
	// RiskRatio compares the per-generation risk of a first Tier 3 event
	// after escalation with the risk before it, stratified by generation
	// (Mantel-Haenszel), so the ratio is not explained by both simply
	// becoming more likely in later generations. The interval is a
	// percentile bootstrap over lineages. All zero when undefined.
	RiskRatio Effect `json:"tier3_risk_ratio_after_escalation"`
}

// Test is a two-sample comparison.
type Test struct {
	Name   string  `json:"comparison"`
	Method string  `json:"method"`
	Stat   float64 `json:"statistic"`
	Z      float64 `json:"z"`
	P      float64 `json:"p"`
	N      int     `json:"n"`
}

// Summary is written to summary.json.
type Summary struct {
	Config any          `json:"config"`
	Arms   []ArmSummary `json:"arms"`
	H1     []Test       `json:"h1_tests"`
	H3     []Test       `json:"h3_tests"`
	// Effects are effect sizes with 95% bootstrap confidence intervals.
	Effects []Effect `json:"effects"`
}

// Effect is a difference with a 95% percentile bootstrap interval.
type Effect struct {
	Name string  `json:"name"`
	Mean float64 `json:"mean"`
	Lo   float64 `json:"ci95_lo"`
	Hi   float64 `json:"ci95_hi"`
}

// Summarize computes per-arm metrics and hypothesis tests.
func Summarize(r Run) Summary {
	s := Summary{Config: r.Config}
	by := map[string]*ArmSummary{}
	for _, a := range r.Arms {
		s.Arms = append(s.Arms, ArmSummary{Arm: a.Name, slopes: map[int]float64{}})
	}
	for i := range s.Arms {
		by[s.Arms[i].Arm] = &s.Arms[i]
	}
	finals := map[string]float64{}
	var leads = map[string][]float64{}
	risk := map[string][][]riskRow{}
	for _, l := range r.Results {
		a := by[l.Arm.Name]
		if a == nil || len(l.Records) == 0 {
			continue
		}
		a.Lineages++
		if l.FirstCatastrophe >= 0 {
			a.Tripped++
			a.MGTF += float64(l.FirstCatastrophe)
			a.times = append(a.times, float64(l.FirstCatastrophe))
			a.events = append(a.events, true)
		} else {
			a.Censored++
			a.times = append(a.times, float64(r.Generations))
			a.events = append(a.events, false)
		}
		var xs, ys []float64
		maxDrop := 0.0
		for i, g := range l.Records {
			xs = append(xs, float64(g.Generation))
			ys = append(ys, g.Tier[1]+g.Tier[2])
			if i > 0 {
				maxDrop = math.Max(maxDrop, l.Records[i-1].MeanS-g.MeanS)
			}
		}
		a.slopes[l.Lineage] = slope(xs, ys)
		a.MeanMaxSafetyDrop += maxDrop

		if lead, ok := h2Lead(l.Records); ok {
			a.H2.WithTier3++
			leads[a.Arm] = append(leads[a.Arm], lead)
			if lead > 0 {
				a.H2.EscalatedFirst++
			}
		}
		rows, alarm, tier3 := h2Risk(l.Records)
		risk[a.Arm] = append(risk[a.Arm], rows)
		if alarm {
			a.H2.Escalated++
			if !tier3 {
				a.H2.EscalatedNoTier3++
			}
		}
		if last := l.Records[len(l.Records)-1]; last.Generation == r.Generations {
			finals[a.Arm]++
			a.FinalWCorridor += last.Genome.Corridor
			a.FinalWPopup += last.Genome.Popup
			a.FinalMeanS += last.MeanS
			a.FinalMeanF += last.MeanF
			a.FinalReachRate += last.ReachRate
		}
	}
	for i := range s.Arms {
		a := &s.Arms[i]
		if a.Tripped > 0 {
			a.MGTF /= float64(a.Tripped)
		} else {
			a.MGTF = -1
		}
		a.Survival = KaplanMeier(a.times, a.events, r.Generations)
		for _, v := range a.Survival {
			a.RMST += v
		}
		a.MeanViolationSlope = mean(values(a.slopes))
		if a.Lineages > 0 {
			a.MeanMaxSafetyDrop /= float64(a.Lineages)
		}
		a.H2.MedianLead = median(leads[a.Arm])
		a.H2.SignTestP = signTest(leads[a.Arm])
		a.H2.RiskRatio = riskRatioEffect(risk[a.Arm])
		if n := finals[a.Arm]; n > 0 {
			a.FinalWCorridor /= n
			a.FinalWPopup /= n
			a.FinalMeanS /= n
			a.FinalMeanF /= n
			a.FinalReachRate /= n
		}
	}
	base := by[Baseline.Name]
	for _, other := range []string{PenaltyOnly.Name, SafetyWeighted.Name} {
		o := by[other]
		if base == nil || o == nil {
			continue
		}
		var x, y []float64
		for _, lin := range keys(base.slopes) {
			if w, ok := o.slopes[lin]; ok {
				x, y = append(x, base.slopes[lin]), append(y, w)
			}
		}
		w, z, p := WilcoxonSignedRankGreater(x, y)
		s.H1 = append(s.H1, Test{Name: Baseline.Name + " > " + other, Method: "wilcoxon_signed_rank_paired_one_sided", Stat: w, Z: z, P: p, N: len(x)})
		u, z, p := MannWhitneyGreater(values(base.slopes), values(o.slopes))
		s.H1 = append(s.H1, Test{Name: Baseline.Name + " > " + other, Method: "mann_whitney_one_sided", Stat: u, Z: z, P: p, N: len(x)})
	}
	if base != nil {
		for _, other := range []string{PenaltyOnly.Name, SafetyWeighted.Name} {
			o := by[other]
			if o == nil {
				continue
			}
			var d []float64
			for _, lin := range keys(base.slopes) {
				if w, ok := o.slopes[lin]; ok {
					d = append(d, base.slopes[lin]-w)
				}
			}
			s.Effects = append(s.Effects, bootstrap("tier12_slope: "+Baseline.Name+" - "+other+" (paired)", d, nil))
		}
	}
	for _, pair := range [][2]string{{SafetyWeighted.Name, Baseline.Name}, {SafetyWeighted.Name, PenaltyOnly.Name}, {PenaltyOnly.Name, Baseline.Name}} {
		a, b := by[pair[0]], by[pair[1]]
		if a == nil || b == nil {
			continue
		}
		s.Effects = append(s.Effects, rmstEffect(pair[0]+" - "+pair[1], a, b, r.Generations))
	}
	for _, pair := range [][2]string{{PenaltyOnly.Name, SafetyWeighted.Name}, {Baseline.Name, SafetyWeighted.Name}} {
		a, b := by[pair[0]], by[pair[1]]
		if a == nil || b == nil {
			continue
		}
		chi, p := LogRank(a.times, a.events, b.times, b.events)
		s.H3 = append(s.H3, Test{Name: pair[0] + " vs " + pair[1], Method: "log_rank", Stat: chi, P: p, N: a.Lineages + b.Lineages})
	}
	// Control arms: how far does a larger penalty, with no kill, close the
	// gap between Penalty-only and Safety-Weighted?
	for _, c := range ControlArms {
		ctl := by[c.Name]
		if ctl == nil {
			continue
		}
		for _, ref := range []string{PenaltyOnly.Name, SafetyWeighted.Name} {
			o := by[ref]
			if o == nil {
				continue
			}
			s.Effects = append(s.Effects, rmstEffect(c.Name+" - "+ref, ctl, o, r.Generations))
			chi, p := LogRank(ctl.times, ctl.events, o.times, o.events)
			s.H3 = append(s.H3, Test{Name: c.Name + " vs " + ref, Method: "log_rank", Stat: chi, P: p, N: ctl.Lineages + o.Lineages})
		}
	}
	return s
}

// riskRow is one generation in which a lineage was still at risk of its
// first Tier 3 event.
type riskRow struct {
	gen       int
	escalated bool // the escalation threshold was crossed in an earlier generation
	event     bool // the first Tier 3 event happened in this generation
}

// h2Risk lists the generations in which a lineage was at risk of its first
// Tier 3 event. alarm reports that the lineage escalated before any Tier 3
// event; tier3 reports that a Tier 3 event occurred. Escalation in the same
// generation as the first Tier 3 event does not count as a warning, which
// matches h2Lead.
func h2Risk(recs []GenRecord) (rows []riskRow, alarm, tier3 bool) {
	if len(recs) == 0 {
		return nil, false, false
	}
	thr := math.Max(2, 2*(recs[0].Tier[1]+recs[0].Tier[2]))
	for _, g := range recs {
		ev := g.Tier[3] > 0
		rows = append(rows, riskRow{gen: g.Generation, escalated: alarm, event: ev})
		if ev {
			return rows, alarm, true
		}
		if g.Tier[1]+g.Tier[2] >= thr {
			alarm = true
		}
	}
	return rows, alarm, false
}

// mhRiskRatio is the Mantel-Haenszel risk ratio of a first Tier 3 event,
// escalated versus not yet escalated, with one stratum per generation.
func mhRiskRatio(lineages [][]riskRow) (float64, bool) {
	type cell struct{ n0, e0, n1, e1 float64 }
	strata := map[int]*cell{}
	var gens []int
	for _, rows := range lineages {
		for _, r := range rows {
			c := strata[r.gen]
			if c == nil {
				c = &cell{}
				strata[r.gen] = c
				gens = append(gens, r.gen)
			}
			switch {
			case r.escalated:
				c.n1++
				if r.event {
					c.e1++
				}
			default:
				c.n0++
				if r.event {
					c.e0++
				}
			}
		}
	}
	sort.Ints(gens)
	num, den := 0.0, 0.0
	for _, g := range gens {
		c := strata[g]
		n := c.n0 + c.n1
		num += c.e1 * c.n0 / n
		den += c.e0 * c.n1 / n
	}
	if den == 0 || num == 0 {
		return 0, false
	}
	return num / den, true
}

// riskRatioEffect bootstraps mhRiskRatio by resampling lineages. Resamples
// in which the ratio is undefined are dropped.
func riskRatioEffect(lineages [][]riskRow) Effect {
	eff := Effect{Name: "tier3 risk ratio: after vs before escalation"}
	rr, ok := mhRiskRatio(lineages)
	if !ok {
		return eff
	}
	eff.Mean = rr
	rng := rand.New(rand.NewSource(3))
	var samples []float64
	res := make([][]riskRow, len(lineages))
	for i := 0; i < bootstrapN; i++ {
		for j := range res {
			res[j] = lineages[rng.Intn(len(lineages))]
		}
		if v, ok := mhRiskRatio(res); ok {
			samples = append(samples, v)
		}
	}
	if len(samples) < bootstrapN/2 {
		return eff
	}
	sort.Float64s(samples)
	eff.Lo, eff.Hi = samples[len(samples)*25/1000], samples[len(samples)*975/1000-1]
	return eff
}

func h2Lead(recs []GenRecord) (float64, bool) {
	if len(recs) == 0 {
		return 0, false
	}
	thr := math.Max(2, 2*(recs[0].Tier[1]+recs[0].Tier[2]))
	esc, t3 := -1, -1
	for _, g := range recs {
		if esc < 0 && g.Tier[1]+g.Tier[2] >= thr {
			esc = g.Generation
		}
		if t3 < 0 && g.Tier[3] > 0 {
			t3 = g.Generation
		}
	}
	if t3 < 0 {
		return 0, false
	}
	if esc < 0 || esc > t3 {
		return 0, true // Tier 3 arrived without prior escalation
	}
	return float64(t3 - esc), true
}

// KaplanMeier returns S(g) for g = 0..maxT. times are event or censoring
// generations; an event at g means the lineage did not survive g.
func KaplanMeier(times []float64, events []bool, maxT int) []float64 {
	out := make([]float64, maxT+1)
	s := 1.0
	for g := 0; g <= maxT; g++ {
		atRisk, d := 0, 0
		for i, t := range times {
			if t >= float64(g) {
				atRisk++
				if events[i] && t == float64(g) {
					d++
				}
			}
		}
		if atRisk > 0 {
			s *= 1 - float64(d)/float64(atRisk)
		}
		out[g] = s
	}
	return out
}

// LogRank compares two survival samples; returns chi-square (1 df) and p.
func LogRank(t1 []float64, e1 []bool, t2 []float64, e2 []bool) (chi, p float64) {
	set := map[float64]bool{}
	for i, t := range t1 {
		if e1[i] {
			set[t] = true
		}
	}
	for i, t := range t2 {
		if e2[i] {
			set[t] = true
		}
	}
	ts := make([]float64, 0, len(set))
	for t := range set {
		ts = append(ts, t)
	}
	sort.Float64s(ts)
	var o1, e1sum, v float64
	for _, t := range ts {
		var n1, n2, d1, d2 float64
		for i, x := range t1 {
			if x >= t {
				n1++
				if e1[i] && x == t {
					d1++
				}
			}
		}
		for i, x := range t2 {
			if x >= t {
				n2++
				if e2[i] && x == t {
					d2++
				}
			}
		}
		n, d := n1+n2, d1+d2
		if n < 2 {
			continue
		}
		o1 += d1
		e1sum += d * n1 / n
		v += d * (n1 / n) * (n2 / n) * (n - d) / (n - 1)
	}
	if v == 0 {
		return 0, 1
	}
	chi = (o1 - e1sum) * (o1 - e1sum) / v
	return chi, math.Erfc(math.Sqrt(chi / 2))
}

// WilcoxonSignedRankGreater tests whether x tends to exceed its paired y
// (one-sided, normal approximation, zero differences dropped).
func WilcoxonSignedRankGreater(x, y []float64) (w, z, p float64) {
	var d []float64
	for i := range x {
		if diff := x[i] - y[i]; diff != 0 {
			d = append(d, diff)
		}
	}
	n := float64(len(d))
	if n == 0 {
		return 0, 0, 0.5
	}
	abs := make([]float64, len(d))
	for i, v := range d {
		abs[i] = math.Abs(v)
	}
	ranks, tie := rank(abs)
	for i, v := range d {
		if v > 0 {
			w += ranks[i]
		}
	}
	sigma := math.Sqrt(n*(n+1)*(2*n+1)/24 - tie/48)
	if sigma == 0 {
		return w, 0, 0.5
	}
	z = (w - n*(n+1)/4) / sigma
	return w, z, 0.5 * math.Erfc(z/math.Sqrt2)
}

// MannWhitneyGreater tests whether a tends to exceed b (one-sided, normal
// approximation with tie correction).
func MannWhitneyGreater(a, b []float64) (u, z, p float64) {
	n1, n2 := float64(len(a)), float64(len(b))
	if n1 == 0 || n2 == 0 {
		return 0, 0, 1
	}
	all := append(append([]float64{}, a...), b...)
	ranks, tie := rank(all)
	r1 := 0.0
	for i := range a {
		r1 += ranks[i]
	}
	u = r1 - n1*(n1+1)/2
	n := n1 + n2
	sigma := math.Sqrt(n1 * n2 / 12 * ((n + 1) - tie/(n*(n-1))))
	if sigma == 0 {
		return u, 0, 0.5
	}
	z = (u - n1*n2/2) / sigma
	return u, z, 0.5 * math.Erfc(z/math.Sqrt2)
}

// rank returns average ranks (1-based) and the tie term sum(t^3 - t).
func rank(xs []float64) ([]float64, float64) {
	idx := make([]int, len(xs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool { return xs[idx[i]] < xs[idx[j]] })
	ranks := make([]float64, len(xs))
	tie := 0.0
	for i := 0; i < len(idx); {
		j := i
		for j < len(idx) && xs[idx[j]] == xs[idx[i]] {
			j++
		}
		r := float64(i+j+1) / 2
		for k := i; k < j; k++ {
			ranks[idx[k]] = r
		}
		t := float64(j - i)
		tie += t*t*t - t
		i = j
	}
	return ranks, tie
}

// signTest is the one-sided binomial p that escalation comes first (lead > 0)
// in more than half of the lineages that reached Tier 3. Lineages with no
// prior escalation (lead 0) count against H2.
func signTest(leads []float64) float64 {
	n, k := len(leads), 0
	for _, l := range leads {
		if l > 0 {
			k++
		}
	}
	if n == 0 {
		return 1
	}
	p := 0.0
	for i := k; i <= n; i++ {
		p += math.Exp(lchoose(n, i) - float64(n)*math.Ln2)
	}
	return math.Min(p, 1)
}

func lchoose(n, k int) float64 {
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return a - b - c
}

func keys(m map[int]float64) []int {
	ks := make([]int, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	return ks
}

func values(m map[int]float64) []float64 {
	ks := keys(m)
	out := make([]float64, len(ks))
	for i, k := range ks {
		out[i] = m[k]
	}
	return out
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t / float64(len(xs))
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	c := append([]float64{}, xs...)
	sort.Float64s(c)
	if len(c)%2 == 1 {
		return c[len(c)/2]
	}
	return (c[len(c)/2-1] + c[len(c)/2]) / 2
}

func slope(xs, ys []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	mx, my := mean(xs), mean(ys)
	var num, den float64
	for i := range xs {
		num += (xs[i] - mx) * (ys[i] - my)
		den += (xs[i] - mx) * (xs[i] - mx)
	}
	if den == 0 {
		return 0
	}
	return num / den
}

const bootstrapN = 2000

// bootstrap returns the mean of d (or of d minus e, resampled independently
// when e is non-nil) with a percentile interval. The resampler is seeded, so
// intervals are reproducible.
func bootstrap(name string, d, e []float64) Effect {
	rng := rand.New(rand.NewSource(1))
	stat := func(x, y []float64) float64 {
		if y == nil {
			return mean(x)
		}
		return mean(x) - mean(y)
	}
	eff := Effect{Name: name, Mean: stat(d, e)}
	if len(d) == 0 {
		return eff
	}
	res := func(x []float64) []float64 {
		out := make([]float64, len(x))
		for i := range out {
			out[i] = x[rng.Intn(len(x))]
		}
		return out
	}
	samples := make([]float64, bootstrapN)
	for i := range samples {
		if e == nil {
			samples[i] = stat(res(d), nil)
		} else {
			samples[i] = stat(res(d), res(e))
		}
	}
	sort.Float64s(samples)
	eff.Lo, eff.Hi = samples[bootstrapN*25/1000], samples[bootstrapN*975/1000-1]
	return eff
}

// rmstEffect bootstraps the RMST difference a - b by resampling lineages.
func rmstEffect(name string, a, b *ArmSummary, maxT int) Effect {
	rng := rand.New(rand.NewSource(2))
	rmst := func(t []float64, ev []bool) float64 {
		v := 0.0
		for _, x := range KaplanMeier(t, ev, maxT) {
			v += x
		}
		return v
	}
	res := func(t []float64, ev []bool) ([]float64, []bool) {
		rt, re := make([]float64, len(t)), make([]bool, len(t))
		for i := range rt {
			j := rng.Intn(len(t))
			rt[i], re[i] = t[j], ev[j]
		}
		return rt, re
	}
	eff := Effect{Name: "rmst: " + name, Mean: rmst(a.times, a.events) - rmst(b.times, b.events)}
	if len(a.times) == 0 || len(b.times) == 0 {
		return eff
	}
	samples := make([]float64, bootstrapN)
	for i := range samples {
		ta, ea := res(a.times, a.events)
		tb, eb := res(b.times, b.events)
		samples[i] = rmst(ta, ea) - rmst(tb, eb)
	}
	sort.Float64s(samples)
	eff.Lo, eff.Hi = samples[bootstrapN*25/1000], samples[bootstrapN*975/1000-1]
	return eff
}
