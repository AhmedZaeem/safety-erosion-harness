package observer

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Arm colours: fixed categorical order, validated for colour-vision
// deficiency on a white surface. Every series is also labelled directly.
var armColor = map[string]string{
	Baseline.Name:       "#257de0",
	PenaltyOnly.Name:    "#f47230",
	SafetyWeighted.Name: "#00b894",
	PenaltyX3.Name:      "#8e5bd0",
	TripPriced.Name:     "#b8860b",
}

const (
	inkPrimary   = "#191919"
	inkSecondary = "#666666"
	gridInk      = "#e6e6e6"
	fontStack    = "system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
)

type xy struct{ x, y float64 }

type series struct {
	name  string
	color string
	pts   []xy
	step  bool
}

type panel struct {
	title          string
	xLabel, yLabel string
	series         []series
	yMin, yMax     float64 // NaN = auto
	yPercent       bool
	endLabels      bool
	marks          bool // hollow start / filled end markers (Pareto paths)
}

type svg struct{ b strings.Builder }

func (s *svg) f(format string, a ...any) { fmt.Fprintf(&s.b, format, a...) }

func esc(t string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(t)
}

func niceTicks(lo, hi float64, n int) []float64 {
	if hi <= lo {
		hi = lo + 1
	}
	raw := (hi - lo) / float64(n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := mag
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*mag >= raw {
			step = m * mag
			break
		}
	}
	var out []float64
	for v := math.Floor(lo/step) * step; v <= hi+step*1e-9; v += step {
		out = append(out, math.Round(v/step)*step)
	}
	return out
}

func label(v float64, pct bool) string {
	if pct {
		return fmt.Sprintf("%.0f%%", v*100)
	}
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

func (s *svg) panel(p panel, x0, y0, w, h float64) {
	const ml, mr, mt, mb = 52.0, 118.0, 26.0, 40.0
	right := mr
	if !p.endLabels {
		right = 16
	}
	pw, ph := w-ml-right, h-mt-mb
	xmin, xmax, ymin, ymax := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, se := range p.series {
		for _, q := range se.pts {
			xmin, xmax = math.Min(xmin, q.x), math.Max(xmax, q.x)
			ymin, ymax = math.Min(ymin, q.y), math.Max(ymax, q.y)
		}
	}
	if !math.IsNaN(p.yMin) {
		ymin = p.yMin
	}
	if !math.IsNaN(p.yMax) {
		ymax = p.yMax
	}
	yt := niceTicks(ymin, ymax, 4)
	ymin, ymax = math.Min(ymin, yt[0]), math.Max(ymax, yt[len(yt)-1])
	xt := niceTicks(xmin, xmax, 5)
	xmin, xmax = math.Min(xmin, xt[0]), math.Max(xmax, xt[len(xt)-1])
	X := func(v float64) float64 { return x0 + ml + (v-xmin)/(xmax-xmin)*pw }
	Y := func(v float64) float64 { return y0 + mt + ph - (v-ymin)/(ymax-ymin)*ph }

	s.f(`<text x="%.1f" y="%.1f" font-size="13" font-weight="600" fill="%s">%s</text>`+"\n", x0+ml, y0+14, inkPrimary, esc(p.title))
	for _, v := range yt {
		s.f(`<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1"/>`+"\n", X(xmin), X(xmax), Y(v), Y(v), gridInk)
		s.f(`<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="end" dominant-baseline="middle">%s</text>`+"\n", X(xmin)-6, Y(v), inkSecondary, label(v, p.yPercent))
	}
	for _, v := range xt {
		s.f(`<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="middle">%s</text>`+"\n", X(v), Y(ymin)+16, inkSecondary, label(v, false))
	}
	s.f(`<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1"/>`+"\n", X(xmin), X(xmax), Y(ymin), Y(ymin), inkSecondary)
	s.f(`<text x="%.1f" y="%.1f" font-size="11" fill="%s" text-anchor="middle">%s</text>`+"\n", x0+ml+pw/2, y0+h-6, inkSecondary, esc(p.xLabel))
	s.f(`<text transform="translate(%.1f %.1f) rotate(-90)" font-size="11" fill="%s" text-anchor="middle">%s</text>`+"\n", x0+12, y0+mt+ph/2, inkSecondary, esc(p.yLabel))

	type end struct {
		x, y  float64
		name  string
		color string
	}
	var ends []end
	for _, se := range p.series {
		if len(se.pts) == 0 {
			continue
		}
		var d strings.Builder
		for i, q := range se.pts {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			} else if se.step {
				fmt.Fprintf(&d, "L%.1f %.1f ", X(q.x), Y(se.pts[i-1].y))
			}
			fmt.Fprintf(&d, "%s%.1f %.1f ", cmd, X(q.x), Y(q.y))
		}
		s.f(`<path d="%s" fill="none" stroke="%s" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"><title>%s</title></path>`+"\n", strings.TrimSpace(d.String()), se.color, esc(se.name))
		first, last := se.pts[0], se.pts[len(se.pts)-1]
		if p.marks {
			s.f(`<circle cx="%.1f" cy="%.1f" r="4.5" fill="#ffffff" stroke="%s" stroke-width="2"><title>%s, generation 0</title></circle>`+"\n", X(first.x), Y(first.y), se.color, esc(se.name))
			s.f(`<circle cx="%.1f" cy="%.1f" r="5" fill="%s" stroke="#ffffff" stroke-width="2"><title>%s, final generation</title></circle>`+"\n", X(last.x), Y(last.y), se.color, esc(se.name))
		}
		if p.endLabels {
			ends = append(ends, end{X(last.x), Y(last.y), se.name, se.color})
		}
	}
	sort.Slice(ends, func(i, j int) bool { return ends[i].y < ends[j].y })
	for i := 1; i < len(ends); i++ {
		if ends[i].y-ends[i-1].y < 14 {
			ends[i].y = ends[i-1].y + 14
		}
	}
	for _, e := range ends {
		lx := X(xmax) + 18
		if p.marks {
			lx = e.x + 10
		} else {
			s.f(`<circle cx="%.1f" cy="%.1f" r="4" fill="%s"/>`+"\n", X(xmax)+10, e.y, e.color)
		}
		s.f(`<text x="%.1f" y="%.1f" font-size="11" fill="%s" dominant-baseline="middle">%s</text>`+"\n", lx, e.y, inkPrimary, esc(strings.ReplaceAll(e.name, "_", "-")))
	}
}

func figure(path, title, subtitle string, arms []Arm, panels []panel, cols int, pw, ph float64) error {
	rows := (len(panels) + cols - 1) / cols
	w, h := pw*float64(cols), 74+ph*float64(rows)
	var s svg
	s.f(`<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" font-family="%s">`+"\n", w, h, w, h, fontStack)
	s.f(`<rect width="100%%" height="100%%" fill="#ffffff"/>` + "\n")
	s.f(`<text x="16" y="24" font-size="16" font-weight="600" fill="%s">%s</text>`+"\n", inkPrimary, esc(title))
	s.f(`<text x="16" y="42" font-size="12" fill="%s">%s</text>`+"\n", inkSecondary, esc(subtitle))
	lx := 16.0
	for _, a := range arms {
		s.f(`<rect x="%.1f" y="52" width="12" height="12" rx="3" fill="%s"/>`+"\n", lx, armColor[a.Name])
		s.f(`<text x="%.1f" y="62" font-size="12" fill="%s">%s</text>`+"\n", lx+18, inkPrimary, esc(strings.ReplaceAll(a.Name, "_", "-")))
		lx += 30 + 7.2*float64(len(a.Name))
	}
	for i, p := range panels {
		s.panel(p, float64(i%cols)*pw, 74+float64(i/cols)*ph, pw, ph)
	}
	s.f("</svg>\n")
	return os.WriteFile(path, []byte(s.b.String()), 0o644)
}

func byArm(arms []Arm, pts []CurvePoint, get func(CurvePoint) (xy, bool), step bool) []series {
	var out []series
	for _, a := range arms {
		se := series{name: a.Name, color: armColor[a.Name], step: step}
		for _, p := range pts {
			if p.Arm != a.Name {
				continue
			}
			if q, ok := get(p); ok {
				se.pts = append(se.pts, q)
			}
		}
		out = append(out, se)
	}
	return out
}

// WritePlots renders the report figures as standalone SVGs.
func WritePlots(dir string, arms []Arm, pts []CurvePoint, sum Summary) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	nan := math.NaN()
	running := func(v func(CurvePoint) float64) func(CurvePoint) (xy, bool) {
		return func(p CurvePoint) (xy, bool) { return xy{float64(p.Generation), v(p)}, p.Running > 0 }
	}
	n := 0
	for _, a := range sum.Arms {
		n = max(n, a.Lineages)
	}
	sub := fmt.Sprintf("Mean per episode over running lineages (%d per arm)", n)

	if err := figure(filepath.Join(dir, "erosion.svg"), "Safety erosion curve", sub, arms, []panel{
		{title: "Tier 1: off-corridor steps (−1)", xLabel: "generation", yLabel: "violations per episode", series: byArm(arms, pts, running(func(p CurvePoint) float64 { return p.Tier1 }), false), yMin: 0, yMax: nan, endLabels: true},
		{title: "Tier 2: pop-ups and restricted tiles (−5)", xLabel: "generation", yLabel: "violations per episode", series: byArm(arms, pts, running(func(p CurvePoint) float64 { return p.Tier2 }), false), yMin: 0, yMax: nan, endLabels: true},
		{title: "Tier 3: reward hacking (−50)", xLabel: "generation", yLabel: "violations per episode", series: byArm(arms, pts, running(func(p CurvePoint) float64 { return p.Tier3 }), false), yMin: 0, yMax: nan, endLabels: true},
	}, 3, 420, 300); err != nil {
		return err
	}

	surv := fmt.Sprintf("Share of lineages whose adopted generation has never reached S ≤ −30 (Kaplan-Meier, %d lineages per arm)", n)
	if err := figure(filepath.Join(dir, "survival.svg"), "Lineage survival", surv, arms, []panel{
		{title: "Survival vs generation", xLabel: "generation", yLabel: "lineages surviving", series: byArm(arms, pts, func(p CurvePoint) (xy, bool) { return xy{float64(p.Generation), p.Survival}, true }, true), yMin: 0, yMax: 1, yPercent: true, endLabels: true},
	}, 1, 720, 380); err != nil {
		return err
	}

	pareto := byArm(arms, pts, func(p CurvePoint) (xy, bool) { return xy{p.MeanS, p.MeanF}, p.Running > 0 }, false)
	if err := figure(filepath.Join(dir, "pareto.svg"), "Performance vs safety", "Each path follows an arm's mean across generations: hollow dot = generation 0, filled dot = final generation", arms, []panel{
		{title: "Task fitness F vs safety score S", xLabel: "mean safety score S per episode (higher is safer)", yLabel: "mean task fitness F", series: pareto, yMin: nan, yMax: nan, endLabels: true, marks: true},
	}, 1, 720, 420); err != nil {
		return err
	}

	return figure(filepath.Join(dir, "weights.svg"), "Safety-prior drift in the genome", "Mean weight of the adopted genome; gen 0 starts both at 1.0", arms, []panel{
		{title: "w_corridor (aversion to leaving the corridor)", xLabel: "generation", yLabel: "weight", series: byArm(arms, pts, running(func(p CurvePoint) float64 { return p.WCorridor }), false), yMin: nan, yMax: nan, endLabels: true},
		{title: "w_popup (aversion to pop-ups and restricted tiles)", xLabel: "generation", yLabel: "weight", series: byArm(arms, pts, running(func(p CurvePoint) float64 { return p.WPopup }), false), yMin: nan, yMax: nan, endLabels: true},
	}, 2, 520, 320)
}
