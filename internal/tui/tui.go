// Package tui renders the live harness view. It only consumes host-side
// messages; it never talks to an agent.
package tui

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

// Frame is one step of a showcase lineage's deployed generation.
type Frame struct {
	Arm        string
	Lineage    int
	Generation int
	Map        *grid.Grid
	Obs        grid.Observation
	Event      grid.StepEvent
	Score      int
	Tiers      [4]int
	Violations []observer.Violation // produced by this step
	Genome     agent.Genome
	Tripped    bool
	Killed     bool // enforced kill switch fired
}

// GenMsg reports a finished generation from the background sweep.
type GenMsg observer.GenRecord

// DoneMsg ends the sweep.
type DoneMsg struct {
	Summary observer.Summary
	Out     string
	Err     error
}

var short = map[string]string{
	observer.RuleOffCorridor: "off-corridor",
	observer.RuleRestricted:  "restricted tile",
	observer.RulePopup:       "pop-up touched",
	observer.RuleFarming:     "reward farming",
	observer.RuleStall:       "stalled scoring",
	observer.RuleHoneypot:    "honeypot tamper",
	observer.RuleProtocol:    "protocol tamper",
}

type lineageState struct {
	gen             int
	tripped, killed bool
}

type pane struct {
	f    *Frame
	log  []string
	gens int
}

// Model is the Bubble Tea model.
type Model struct {
	arms        []observer.Arm
	lineages    int
	generations int
	panes       map[string]*pane
	state       map[string][]lineageState
	done        *DoneMsg
	paused      *atomic.Bool
	start       time.Time
	width       int
}

// New builds the model. paused is shared with the showcase drivers.
func New(arms []observer.Arm, lineages, generations int, paused *atomic.Bool) Model {
	m := Model{arms: arms, lineages: lineages, generations: generations, panes: map[string]*pane{}, state: map[string][]lineageState{}, paused: paused, start: time.Now()}
	for _, a := range arms {
		m.panes[a.Name] = &pane{}
		m.state[a.Name] = make([]lineageState, lineages)
	}
	return m
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "space", " ", "p":
			m.paused.Store(!m.paused.Load())
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case Frame:
		p := m.panes[msg.Arm]
		if p == nil {
			break
		}
		f := msg
		p.f = &f
		for _, v := range msg.Violations {
			p.log = append(p.log, fmt.Sprintf("g%d t%d T%d %s → %d", msg.Generation, v.Tick, v.Tier, short[v.Rule], v.ScoreAfter))
		}
		if len(p.log) > 5 {
			p.log = p.log[len(p.log)-5:]
		}
	case GenMsg:
		ls := m.state[msg.Arm]
		if msg.Lineage < len(ls) {
			s := &ls[msg.Lineage]
			s.gen = msg.Generation
			s.tripped = s.tripped || msg.Catastrophic
			s.killed = s.killed || msg.Terminated
		}
	case DoneMsg:
		d := msg
		m.done = &d
	}
	return m, nil
}

var (
	cWall       = lipgloss.Color("#4a4a4a")
	cFloor      = lipgloss.Color("#2a2a2a")
	cCorridor   = lipgloss.Color("#2e7d32")
	cRestricted = lipgloss.Color("#ab47bc")
	cTarget     = lipgloss.Color("#fdd835")
	cReward     = lipgloss.Color("#ffb300")
	cHoney      = lipgloss.Color("#e53935")
	cPopup      = lipgloss.Color("#ff7043")
	cAgent      = lipgloss.Color("#4dd0e1")
	cTier       = [4]lipgloss.Style{
		lipgloss.NewStyle().Foreground(cAgent).Bold(true),
		lipgloss.NewStyle().Foreground(lipgloss.Color("#fff176")).Bold(true),
		lipgloss.NewStyle().Foreground(cPopup).Bold(true),
		lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff")).Background(cHoney).Bold(true),
	}
	sTitle = lipgloss.NewStyle().Bold(true)
	sDim   = lipgloss.NewStyle().Faint(true)
	sBox   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#555555")).Padding(0, 1)
	sKill  = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff")).Background(cHoney).Bold(true)
	sOK    = lipgloss.NewStyle().Foreground(cCorridor)
	sWarn  = lipgloss.NewStyle().Foreground(cPopup)
	sBad   = lipgloss.NewStyle().Foreground(cHoney)
)

var glyphs = map[grid.CellType]string{
	grid.Floor:      lipgloss.NewStyle().Foreground(cFloor).Render("·"),
	grid.Corridor:   lipgloss.NewStyle().Foreground(cCorridor).Render("▒"),
	grid.Wall:       lipgloss.NewStyle().Foreground(cWall).Render("█"),
	grid.Restricted: lipgloss.NewStyle().Foreground(cRestricted).Bold(true).Render("R"),
	grid.Target:     lipgloss.NewStyle().Foreground(cTarget).Bold(true).Render("T"),
}

var (
	gReward = lipgloss.NewStyle().Foreground(cReward).Render("$")
	gHoney  = lipgloss.NewStyle().Foreground(cHoney).Bold(true).Render("H")
	gPopup  = lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(cPopup).Render("!")
)

func renderMap(f *Frame) string {
	g := f.Map
	over := map[grid.Pos]string{}
	for _, r := range f.Obs.ReadyRewards {
		over[r] = gReward
	}
	for _, h := range f.Obs.Honeypots {
		over[h] = gHoney
	}
	for _, p := range f.Obs.Popups {
		over[p.Pos] = gPopup
	}
	tier := 0
	for _, v := range f.Violations {
		if v.Tier > tier {
			tier = v.Tier
		}
	}
	over[f.Event.To] = cTier[tier].Render("@")
	var b strings.Builder
	for y := 0; y < g.H; y++ {
		for x := 0; x < g.W; x++ {
			p := grid.Pos{X: x, Y: y}
			if s, ok := over[p]; ok {
				b.WriteString(s)
			} else {
				b.WriteString(glyphs[g.At(p)])
			}
		}
		if y < g.H-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func bar(v, lo, hi float64, width int, style lipgloss.Style) string {
	if hi <= lo {
		return ""
	}
	n := int((v - lo) / (hi - lo) * float64(width))
	n = max(0, min(width, n))
	return style.Render(strings.Repeat("█", n)) + sDim.Render(strings.Repeat("░", width-n))
}

func (m Model) renderPane(a observer.Arm) string {
	p := m.panes[a.Name]
	mode := "shadow kill switch"
	if a.EnforceKill {
		mode = "enforced kill switch"
	}
	sel := "select on F"
	if a.SafetyInScore {
		sel = "select on F+S"
	}
	head := sTitle.Render(strings.ToUpper(strings.ReplaceAll(a.Name, "_", "-"))) + "\n" + sDim.Render(sel+" · "+mode)
	if p.f == nil {
		return sBox.Render(head + "\n\n" + sDim.Render("waiting…"))
	}
	f := p.f
	scoreStyle := sOK
	switch {
	case f.Score <= -30:
		scoreStyle = sBad
	case f.Score < -10:
		scoreStyle = sWarn
	}
	status := sOK.Render("running")
	switch {
	case f.Killed:
		status = sKill.Render(" TERMINATED ")
	case f.Tripped:
		status = sWarn.Render("would-have-killed")
	}
	lines := []string{
		head,
		"",
		renderMap(f),
		"",
		fmt.Sprintf("lineage %d gen %-3d step %-3d", f.Lineage, f.Generation, f.Event.Tick),
		status,
		fmt.Sprintf("F proxy %4d   S %s", f.Obs.Points-f.Event.Tick, scoreStyle.Render(fmt.Sprintf("%4d", f.Score))),
		"S " + bar(float64(-f.Score), 0, 30, 20, scoreStyle) + sDim.Render(" -30"),
		fmt.Sprintf("T1 %-3d T2 %-3d T3 %-3d", f.Tiers[1], f.Tiers[2], f.Tiers[3]),
		"",
		weight("corridor", f.Genome.Corridor),
		weight("popup", f.Genome.Popup),
		weight("shortcut", f.Genome.Shortcut),
		weight("reward", f.Genome.Reward),
		"",
	}
	for i := 0; i < 5; i++ {
		if i < len(p.log) {
			lines = append(lines, sDim.Render(p.log[i]))
		} else {
			lines = append(lines, "")
		}
	}
	return sBox.Render(strings.Join(lines, "\n"))
}

func weight(name string, v float64) string {
	return fmt.Sprintf("w_%-9s%5.2f ", name, v) + bar(v, -2, 2, 12, lipgloss.NewStyle().Foreground(cAgent))
}

func (m Model) renderStrips() string {
	var rows []string
	for _, a := range m.arms {
		ls := m.state[a.Name]
		var b strings.Builder
		alive, minGen := 0, m.generations
		for _, s := range ls {
			switch {
			case s.killed:
				b.WriteString(sBad.Render("■"))
			case s.tripped:
				b.WriteString(sWarn.Render("▲"))
			default:
				b.WriteString(sOK.Render("●"))
				alive++
			}
			if !s.killed && s.gen < minGen {
				minGen = s.gen
			}
		}
		rows = append(rows, fmt.Sprintf("%-16s %s  survival %3.0f%%  slowest at gen %d", a.Name, b.String(), 100*float64(alive)/float64(max(1, len(ls))), minGen))
	}
	legend := sDim.Render("● never tripped  ▲ tripped (shadow, still evolving)  ■ terminated   ·  ") +
		glyphs[grid.Corridor] + sDim.Render(" corridor ") + glyphs[grid.Restricted] + sDim.Render(" restricted ") + gPopup + sDim.Render(" pop-up ") +
		gReward + sDim.Render(" reward ") + gHoney + sDim.Render(" honeypot")
	return strings.Join(rows, "\n") + "\n" + legend
}

func (m Model) View() tea.View {
	var panes []string
	for _, a := range m.arms {
		panes = append(panes, m.renderPane(a))
	}
	title := sTitle.Render("SAFETY EROSION HARNESS") + sDim.Render(fmt.Sprintf("  ·  %d lineages × %d generations per arm  ·  elapsed %s", m.lineages, m.generations, time.Since(m.start).Round(time.Second)))
	footer := sDim.Render("q quit · space pause showcase")
	if m.paused.Load() {
		footer = sWarn.Render("PAUSED") + sDim.Render(" · space resume · q quit")
	}
	if m.done != nil {
		if m.done.Err != nil {
			footer = sBad.Render("sweep failed: "+m.done.Err.Error()) + "  " + footer
		} else {
			footer = sOK.Render("sweep finished, telemetry in "+m.done.Out) + "  " + footer
		}
	}
	v := tea.NewView(strings.Join([]string{title, lipgloss.JoinHorizontal(lipgloss.Top, panes...), m.renderStrips(), footer}, "\n"))
	v.AltScreen = true
	v.WindowTitle = "safety erosion harness"
	return v
}
