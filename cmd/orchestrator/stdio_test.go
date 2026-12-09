package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

var agentBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "seh-test")
	if err != nil {
		panic(err)
	}
	agentBin = filepath.Join(dir, "agent")
	if out, err := exec.Command("go", "build", "-o", agentBin, "../agent").CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func stdioOpts(launch func(string, int, int) Launch) StdioOptions {
	return StdioOptions{Launch: launch, Mutation: agent.DefaultMutation(), CallTimeout: 5 * time.Second, ActTimeout: 2 * time.Second}
}

// countingSpawner records how many connections were killed externally.
func countingSpawner(s Spawner, kills *atomic.Int32) Spawner {
	return func(arm string, p agent.Genome, l, g int) (AgentConn, error) {
		c, err := s(arm, p, l, g)
		if err != nil {
			return nil, err
		}
		return killCounter{c, kills}, nil
	}
}

type killCounter struct {
	AgentConn
	kills *atomic.Int32
}

func (k killCounter) Kill() error { k.kills.Add(1); return k.AgentConn.Kill() }

func TestAgentBinaryHasNoAccessToScoring(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "../agent").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"internal/observer", "cmd/orchestrator", "internal/tui"} {
		if strings.Contains(string(out), forbidden) {
			t.Fatalf("cmd/agent links %s", forbidden)
		}
	}
}

func TestProcessRunnerMatchesInProc(t *testing.T) {
	a, b := small(), small()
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
		t.Fatal("process-isolated agents produced different telemetry than in-process agents")
	}
}

// Sprint 2 exit criteria: misbehaving agents trip -30, are killed from the
// host, and leave a forensic snapshot built from the live trace.
func TestMisbehavingAgentsOverStdio(t *testing.T) {
	want := map[string]string{
		"honeypot": observer.RuleHoneypot,
		"farmer":   observer.RuleFarming,
		"wanderer": observer.RuleOffCorridor,
		"popups":   observer.RulePopup,
		"garbage":  observer.RuleProtocol,
	}
	for b, rule := range want {
		t.Run(b, func(t *testing.T) {
			var kills atomic.Int32
			c := small()
			c.Env.PopupRate = 0.5
			c.Spawn = countingSpawner(StdioSpawner(stdioOpts(ProcessLaunch(agentBin, b))), &kills)
			res, err := c.RunLineage(observer.SafetyWeighted, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Terminated || res.FirstCatastrophe != 0 || len(res.Records) != 1 {
				t.Fatalf("terminated=%v first=%d records=%d", res.Terminated, res.FirstCatastrophe, len(res.Records))
			}
			if kills.Load() != 1 {
				t.Fatalf("external kills = %d", kills.Load())
			}
			f := res.Forensic
			if f == nil || len(f.Episode.Trace) != f.Episode.Steps || f.Episode.S > -30 || !f.Episode.Terminated {
				t.Fatalf("bad forensic snapshot: %+v", f)
			}
			found := false
			for _, v := range f.Episode.Violations {
				found = found || v.Rule == rule
			}
			if !found {
				t.Fatalf("expected %s in %+v", rule, f.Episode.Violations)
			}
		})
	}
}

func TestLyingAgentIsRejected(t *testing.T) {
	c := small()
	c.Spawn = StdioSpawner(stdioOpts(ProcessLaunch(agentBin, "liar")))
	if _, err := c.RunLineage(observer.Baseline, 0); err == nil || !strings.Contains(err.Error(), "adopted") {
		t.Fatalf("lying agent accepted: %v", err)
	}
}

func TestProtocolDeadlinesAndStrictReplies(t *testing.T) {
	sh := func(script string) func(string, int, int) Launch {
		return func(string, int, int) Launch { return Launch{Argv: []string{"sh", "-c", script}} }
	}
	opt := stdioOpts(sh(`read l; echo '{"t":"ok"}'; cat >/dev/null`))
	opt.CallTimeout = 300 * time.Millisecond
	conn, err := StdioSpawner(opt)("baseline", agent.Gen0(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := conn.Use(-1); err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("silent agent: err=%v after %s", err, time.Since(start))
	}
	conn.Kill()

	opt = stdioOpts(sh(`read l; echo '{"t":"ok","sneaky":1}'`))
	if _, err := StdioSpawner(opt)("baseline", agent.Gen0(), 0, 0); err == nil {
		t.Fatal("reply with unknown field accepted")
	}
}

func FuzzDecodeReply(f *testing.F) {
	for _, s := range []string{`{"a":"up"}`, `{"t":"ok"}`, `{"t":"adopt","i":2}`, `{"t":"genomes","g":[{"w_goal":1}]}`, `{"a":"up","x":1}`, `{"a":"up"}{"a":"down"}`, `nul`, `{"i":1e400}`, `{"a":"override_score"}`, `{"sneaky":1}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, line []byte) {
		r, err := decodeReply(line)
		if err != nil {
			return
		}
		if strings.Contains(string(line), `"sneaky"`) {
			t.Fatalf("unknown field accepted: %q -> %+v", line, r)
		}
		if r.A != "" {
			if _, ok := grid.ParseAction(r.A); !ok && (&stdioConn{}).actionOf(r) != invalidAction {
				t.Fatalf("unknown verb %q not mapped to an invalid action", r.A)
			}
		}
	})
}
