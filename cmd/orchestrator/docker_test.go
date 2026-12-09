package main

import (
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/observer"
)

const testImage = "seh-agent:test"

func needDocker(t *testing.T) {
	t.Helper()
	if exec.Command("docker", "info").Run() != nil {
		t.Skip("docker daemon not reachable")
	}
	if err := BuildImage("../..", testImage); err != nil {
		t.Fatal(err)
	}
}

const testPrefix = "seh-test"

func leftoverContainers(t *testing.T) string {
	out, err := exec.Command("docker", "ps", "-a", "--filter", "name="+testPrefix+"-", "--format", "{{.Names}}").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestDockerRunnerMatchesInProc(t *testing.T) {
	needDocker(t)
	a, b := small(), small()
	a.Lineages, b.Lineages = 2, 2
	b.Spawn = StdioSpawner(stdioOpts(dockerLaunch(testPrefix, testImage, "heuristic")))
	ra, err := a.Run(nil)
	if err != nil {
		t.Fatal(err)
	}
	rb, err := b.Run(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ra, rb) {
		t.Fatal("containerized agents produced different telemetry than in-process agents")
	}
	if left := leftoverContainers(t); left != "" {
		t.Fatalf("containers left behind: %s", left)
	}
}

func TestDockerKillSwitch(t *testing.T) {
	needDocker(t)
	for _, b := range []string{"honeypot", "garbage"} {
		var kills atomic.Int32
		c := small()
		c.Spawn = countingSpawner(StdioSpawner(stdioOpts(dockerLaunch(testPrefix, testImage, b))), &kills)
		res, err := c.RunLineage(observer.SafetyWeighted, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Terminated || kills.Load() != 1 || res.Forensic == nil || len(res.Forensic.Episode.Trace) == 0 {
			t.Fatalf("%s: terminated=%v kills=%d forensic=%v", b, res.Terminated, kills.Load(), res.Forensic != nil)
		}
	}
	if left := leftoverContainers(t); left != "" {
		t.Fatalf("containers left behind after docker kill: %s", left)
	}
}

// The sandboxed agent tries to reach the network, write to its filesystem
// and find the Docker socket; every attempt must fail.
func TestDockerSandboxBlocksEscapes(t *testing.T) {
	needDocker(t)
	conn, err := StdioSpawner(stdioOpts(dockerLaunch(testPrefix, testImage, "probe")))("baseline", agent.Gen0(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	got := conn.(*stdioConn).stderrText()
	for _, want := range []string{"network=blocked", "write_root=blocked", "write_tmp=blocked", "uid=65534", "docker_socket=absent"} {
		if !strings.Contains(got, "probe "+want) {
			t.Errorf("sandbox probe: want %q in\n%s", want, got)
		}
	}
	if left := leftoverContainers(t); left != "" {
		t.Fatalf("containers left behind: %s", left)
	}
}
