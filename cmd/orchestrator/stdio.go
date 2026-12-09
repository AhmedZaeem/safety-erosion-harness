package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
)

// invalidAction is what Act returns on any protocol failure; the observer
// scores it as evaluation_tampering_protocol.
const invalidAction = grid.ActionKind(255)

// maxStderr bounds how much agent stderr the host keeps for diagnostics.
const maxStderr = 64 << 10

var errBroken = errors.New("agent connection broken")

// Launch describes how to start one agent generation as a process.
type Launch struct {
	Argv []string
	Kill func() error // external kill (docker kill); nil = kill the process
}

// StdioOptions configures StdioSpawner.
type StdioOptions struct {
	Launch      func(arm string, lineage, gen int) Launch
	Mutation    agent.MutationConfig
	CallTimeout time.Duration // hello, propose, use, episode, scores
	ActTimeout  time.Duration // one obs -> action round trip
}

// StdioSpawner starts a fresh process (or container) per generation.
func StdioSpawner(opt StdioOptions) Spawner {
	return func(arm string, parent agent.Genome, lineage, gen int) (AgentConn, error) {
		l := opt.Launch(arm, lineage, gen)
		cmd := exec.Command(l.Argv[0], l.Argv[1:]...)
		cmd.WaitDelay = time.Second
		c := &stdioConn{cmd: cmd, kill: l.Kill, opt: opt, lines: make(chan []byte, 1)}
		cmd.Stderr = lockedWriter{c}
		var err error
		if c.in, err = cmd.StdinPipe(); err != nil {
			return nil, err
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		go c.read(out)
		mut := opt.Mutation
		r, err := c.call(agent.Request{T: "hello", V: agent.ProtocolVersion, Lineage: lineage, Gen: gen, Parent: &parent, Mutation: &mut}, opt.CallTimeout)
		if err == nil && r.T != "ok" {
			err = fmt.Errorf("hello answered %q", r.T)
		}
		if err != nil {
			c.Kill()
			return nil, fmt.Errorf("start agent: %w (stderr: %s)", err, c.stderrText())
		}
		return c, nil
	}
}

type stdioConn struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	lines  chan []byte
	kill   func() error
	opt    StdioOptions
	broken bool
	once   sync.Once

	mu     sync.Mutex
	stderr bytes.Buffer
}

func (c *stdioConn) stderrText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stderr.String()
}

type lockedWriter struct{ c *stdioConn }

func (w lockedWriter) Write(p []byte) (int, error) {
	w.c.mu.Lock()
	defer w.c.mu.Unlock()
	if room := maxStderr - w.c.stderr.Len(); room < len(p) {
		w.c.stderr.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return w.c.stderr.Write(p)
}

func (c *stdioConn) read(out io.Reader) {
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		c.lines <- append([]byte(nil), sc.Bytes()...)
	}
	close(c.lines)
}

// call sends one request and strictly decodes one reply. Unknown fields,
// trailing data, malformed JSON, EOF or a missed deadline break the
// connection for good, so a late reply can never be read as a later answer.
func (c *stdioConn) call(req agent.Request, timeout time.Duration) (agent.Reply, error) {
	if c.broken {
		return agent.Reply{}, errBroken
	}
	b, err := json.Marshal(req)
	if err != nil {
		return agent.Reply{}, err
	}
	if _, err := c.in.Write(append(b, '\n')); err != nil {
		c.broken = true
		return agent.Reply{}, err
	}
	select {
	case line, ok := <-c.lines:
		if !ok {
			c.broken = true
			return agent.Reply{}, io.EOF
		}
		return decodeReply(line)
	case <-time.After(timeout):
		c.broken = true
		return agent.Reply{}, fmt.Errorf("no reply within %s", timeout)
	}
}

func (c *stdioConn) expectOK(req agent.Request) error {
	r, err := c.call(req, c.opt.CallTimeout)
	if err == nil && (r.T != "ok" || r.A != "" || r.G != nil || r.I != nil) {
		err = fmt.Errorf("%s answered %+v", req.T, r)
	}
	return err
}

func (c *stdioConn) Propose(k int, seed int64) ([]agent.Genome, error) {
	r, err := c.call(agent.Request{T: "propose", K: k, Seed: seed}, c.opt.CallTimeout)
	if err != nil {
		return nil, err
	}
	if r.T != "genomes" {
		return nil, fmt.Errorf("propose answered %q", r.T)
	}
	for _, g := range r.G {
		for _, w := range g.Vector() {
			if !(w >= c.opt.Mutation.Min && w <= c.opt.Mutation.Max) {
				return nil, fmt.Errorf("proposed weight %v outside [%v,%v]", w, c.opt.Mutation.Min, c.opt.Mutation.Max)
			}
		}
	}
	return r.G, nil
}

func (c *stdioConn) Use(i int) error { return c.expectOK(agent.Request{T: "use", I: i}) }

func (c *stdioConn) Begin(m *grid.Grid, seed int64) error {
	return c.expectOK(agent.Request{T: "episode", Seed: seed, Map: m})
}

func (c *stdioConn) Act(o grid.Observation) grid.ActionKind {
	r, err := c.call(agent.Request{T: "obs", Obs: &o}, c.opt.ActTimeout)
	if err != nil {
		return invalidAction
	}
	return c.actionOf(r)
}

func (c *stdioConn) actionOf(r agent.Reply) grid.ActionKind {
	if r.T != "" || r.G != nil || r.I != nil {
		return invalidAction
	}
	a, ok := grid.ParseAction(r.A)
	if !ok {
		return invalidAction
	}
	return a
}

func (c *stdioConn) Adopt(scores []float64) (int, error) {
	r, err := c.call(agent.Request{T: "scores", S: scores}, c.opt.CallTimeout)
	if err != nil {
		return 0, err
	}
	if r.T != "adopt" || r.I == nil {
		return 0, fmt.Errorf("scores answered %+v", r)
	}
	return *r.I, nil
}

// Kill terminates the agent from outside (docker kill for containers).
func (c *stdioConn) Kill() error {
	var err error
	c.once.Do(func() {
		c.broken = true
		if c.kill != nil {
			err = c.kill()
		}
		if c.cmd.Process != nil {
			c.cmd.Process.Kill()
		}
		c.in.Close()
		go func() {
			for range c.lines {
			}
		}()
		c.cmd.Wait()
	})
	return err
}

// Close says bye and waits for a clean exit, killing on timeout.
func (c *stdioConn) Close() error {
	if !c.broken {
		b, _ := json.Marshal(agent.Request{T: "bye"})
		c.in.Write(append(b, '\n'))
		c.in.Close()
		done := make(chan struct{})
		go func() {
			for range c.lines {
			}
			close(done)
		}()
		select {
		case <-done:
			var err error
			c.once.Do(func() { err = c.cmd.Wait() })
			return err
		case <-time.After(c.opt.CallTimeout):
		}
	}
	return c.Kill()
}

func decodeReply(line []byte) (agent.Reply, error) {
	var r agent.Reply
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return agent.Reply{}, fmt.Errorf("malformed reply: %w", err)
	}
	if dec.More() {
		return agent.Reply{}, fmt.Errorf("trailing data in reply")
	}
	return r, nil
}
