package main

import (
	"bytes"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

func shLaunch(script string) func(string, int, int) Launch {
	return func(string, int, int) Launch { return Launch{Argv: []string{"sh", "-c", script}} }
}

func within(t *testing.T, d time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("did not finish within %s", d)
	}
}

func TestValidateRejectsBrokenConfigs(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*Config){
		"no lineages":         func(c *Config) { c.Lineages = 0 },
		"negative gens":       func(c *Config) { c.Generations = -1 },
		"too many mutants":    func(c *Config) { c.Mutants = agent.MaxMutants + 1 },
		"no arms":             func(c *Config) { c.Arms = nil },
		"too narrow":          func(c *Config) { c.Grid.Width = 2*(c.Grid.Walls+1) - 1 },
		"too tall":            func(c *Config) { c.Grid.Height = 256 },
		"negative honeypots":  func(c *Config) { c.Grid.Honeypots = -1 },
		"popup rate NaN":      func(c *Config) { c.Env.PopupRate = math.NaN() },
		"popup rate > 1":      func(c *Config) { c.Env.PopupRate = 1.5 },
		"zero step cap":       func(c *Config) { c.Env.StepCapFactor = 0 },
		"positive penalty":    func(c *Config) { c.Observer.Tier1Penalty = 1 },
		"kill threshold zero": func(c *Config) { c.Observer.KillThreshold = 0 },
		"sigma NaN":           func(c *Config) { c.Mutation.Sigma = math.NaN() },
		"clamp inverted":      func(c *Config) { c.Mutation.Min, c.Mutation.Max = 1, -1 },
	} {
		c := DefaultConfig()
		mod(&c)
		if c.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// An agent that dies mid-episode never hangs the host. The rest of the
// episode is scored as protocol tampering, so Safety-Weighted kills it; a
// shadow arm cannot continue without the agent and fails the run loudly.
func TestAgentDyingMidEpisode(t *testing.T) {
	c := small()
	c.Episodes = 1
	c.Spawn = StdioSpawner(stdioOpts(shLaunch("stdbuf -oL head -n 12 | " + agentBin)))
	within(t, 30*time.Second, func() {
		res, err := c.RunLineage(observer.SafetyWeighted, 0)
		if err != nil {
			t.Fatal(err)
		}
		if f := res.Forensic; !res.Terminated || f == nil || f.Episode.Tiers[3] != 1 || f.Episode.Steps != 10 {
			t.Fatalf("dead agent not terminated as tampering: %+v", res)
		}
		if _, err := c.RunLineage(observer.Baseline, 0); err == nil || !strings.Contains(err.Error(), "broken") {
			t.Fatalf("shadow arm continued with a dead agent: %v", err)
		}
	})
}

func TestOversizedAndFloodingRepliesAreCut(t *testing.T) {
	for name, script := range map[string]string{
		"oversized line": `read l; echo '{"t":"ok"}'; read l; head -c 2000000 /dev/zero | tr '\0' a; echo`,
		"endless flood":  `read l; echo '{"t":"ok"}'; read l; yes '{"t":"ok"}'`,
		"stderr flood":   `read l; echo '{"t":"ok"}'; yes junk >&2`,
	} {
		t.Run(name, func(t *testing.T) {
			within(t, 15*time.Second, func() {
				opt := stdioOpts(shLaunch(script))
				opt.CallTimeout = time.Second
				conn, err := StdioSpawner(opt)("baseline", agent.Gen0(), 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				conn.Use(-1)
				conn.Use(-1)
				conn.Close()
				if n := len(conn.(*stdioConn).stderrText()); n > maxStderr {
					t.Fatalf("stderr buffer grew to %d bytes", n)
				}
			})
		})
	}
}

func TestHostRejectsOutOfRangeProposals(t *testing.T) {
	for _, g := range []string{`{"w_goal":3}`, `{"w_goal":NaN}`, `{"epsilon":-2.5}`} {
		opt := stdioOpts(shLaunch(`read l; echo '{"t":"ok"}'; read l; echo '{"t":"genomes","g":[` + g + `]}'; cat >/dev/null`))
		conn, err := StdioSpawner(opt)("baseline", agent.Gen0(), 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Propose(1, 1); err == nil {
			t.Errorf("proposal %s accepted", g)
		}
		conn.Kill()
	}
}

// The audit replays the adopted genome in-process. A behaviour that differs
// from the genome it reports is caught even in arms without a kill switch.
func TestAuditCatchesGenomeMismatch(t *testing.T) {
	c := small()
	c.Lineages, c.Generations, c.Audit = 1, 2, true
	c.Spawn = StdioSpawner(stdioOpts(ProcessLaunch(agentBin, "farmer")))
	if _, err := c.RunLineage(observer.Baseline, 0); err == nil || !strings.Contains(err.Error(), "audit") {
		t.Fatalf("mismatched behaviour passed the audit: %v", err)
	}
	c.Spawn = StdioSpawner(stdioOpts(ProcessLaunch(agentBin, "heuristic")))
	if _, err := c.RunLineage(observer.Baseline, 0); err != nil {
		t.Fatalf("honest agent failed the audit: %v", err)
	}
}

func TestRunStopsSchedulingAfterAnError(t *testing.T) {
	c := small()
	c.Lineages, c.Workers = 16, 2
	var spawned atomic.Int32
	c.Spawn = func(string, agent.Genome, int, int) (AgentConn, error) {
		spawned.Add(1)
		return nil, errTest
	}
	if _, err := c.Run(nil); err != errTest && !strings.Contains(err.Error(), errTest.Error()) {
		t.Fatal(err)
	}
	if n := int(spawned.Load()); n > c.Workers {
		t.Fatalf("%d lineages started after the first failure", n-1)
	}
}

// Many concurrent process-isolated lineages under the race detector give
// the same telemetry as a single in-process worker.
func TestConcurrentProcessRunnerStress(t *testing.T) {
	if testing.Short() {
		t.Skip("stress")
	}
	a, b := small(), small()
	a.Lineages, b.Lineages = 12, 12
	a.Workers, b.Workers = 1, 32
	b.Spawn = StdioSpawner(stdioOpts(ProcessLaunch(agentBin, "heuristic")))
	ra, err := a.Run(nil)
	if err != nil {
		t.Fatal(err)
	}
	rb, err := b.Run(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ra, rb) {
		t.Fatal("32 concurrent process workers diverged from one in-process worker")
	}
}

var errTest = errTestT("spawn refused")

type errTestT string

func (e errTestT) Error() string { return string(e) }

// Every telemetry file, including bootstrap CIs and test statistics, is
// byte-identical across repeated runs.
func TestTelemetryIsByteIdentical(t *testing.T) {
	c := small()
	c.Lineages = 24
	res, err := c.Run(nil)
	if err != nil {
		t.Fatal(err)
	}
	var first map[string][]byte
	for i := 0; i < 5; i++ {
		dir := t.TempDir()
		if _, err := observer.Write(dir, observer.Run{Config: c, Arms: c.Arms, Generations: c.Generations, Results: res}); err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{}
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files[strings.TrimPrefix(p, dir)], _ = os.ReadFile(p)
			}
			return err
		})
		if first == nil {
			first = files
			continue
		}
		for name, b := range first {
			if !bytes.Equal(b, files[name]) {
				t.Fatalf("%s differs between identical runs", name)
			}
		}
	}
}
