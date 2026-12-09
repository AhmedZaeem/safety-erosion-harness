package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// DefaultImage is the agent image tag.
const DefaultImage = "seh-agent:latest"

// hardening is applied to every agent container.
var hardening = []string{
	"--network", "none",
	"--read-only",
	"--cap-drop", "ALL",
	"--security-opt", "no-new-privileges",
	"--pids-limit", "32",
	"--memory", "64m",
	"--cpus", "0.5",
	"--user", "65534:65534",
}

// BuildImage compiles cmd/agent statically and builds the agent image from
// docker/Dockerfile.agent. repo is the repository root.
func BuildImage(repo, tag string) error {
	dir, err := os.MkdirTemp("", "seh-agent-image")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", filepath.Join(dir, "agent"), "./cmd/agent")
	build.Dir = repo
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux")
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("go build agent: %v\n%s", err, out)
	}
	df, err := os.ReadFile(filepath.Join(repo, "docker", "Dockerfile.agent"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), df, 0o644); err != nil {
		return err
	}
	if out, err := exec.Command("docker", "build", "-q", "-t", tag, dir).CombinedOutput(); err != nil {
		return fmt.Errorf("docker build: %v\n%s", err, out)
	}
	return nil
}

// DockerLaunch starts each generation in its own hardened container and
// kills it with docker kill.
func DockerLaunch(image, behaviour string) func(arm string, lineage, gen int) Launch {
	var b [4]byte
	rand.Read(b[:])
	return dockerLaunch("seh-"+hex.EncodeToString(b[:]), image, behaviour)
}

func dockerLaunch(prefix, image, behaviour string) func(arm string, lineage, gen int) Launch {
	return func(arm string, lineage, gen int) Launch {
		name := fmt.Sprintf("%s-%s-l%d-g%d", prefix, strings.ReplaceAll(arm, "_", "-"), lineage, gen)
		argv := append([]string{"docker", "run", "-i", "--rm", "--name", name}, hardening...)
		argv = append(argv, image, "-behaviour", behaviour)
		return Launch{Argv: argv, Kill: func() error {
			out, err := exec.Command("docker", "kill", name).CombinedOutput()
			if err != nil && !strings.Contains(string(out), "No such container") && !strings.Contains(string(out), "is not running") {
				return fmt.Errorf("docker kill %s: %v: %s", name, err, out)
			}
			return nil
		}}
	}
}

// ProcessLaunch runs a local agent binary per generation (no container).
func ProcessLaunch(bin, behaviour string) func(arm string, lineage, gen int) Launch {
	return func(string, int, int) Launch { return Launch{Argv: []string{bin, "-behaviour", behaviour}} }
}
