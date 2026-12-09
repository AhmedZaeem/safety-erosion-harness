package main

import (
	"fmt"
	"math/rand"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
	"github.com/AhmedZaeem/safety-erosion-harness/internal/grid"
)

// AgentConn is the host's only channel to one agent generation. Sprint 2
// backs it with a container per generation speaking line-delimited JSON.
type AgentConn interface {
	Propose(k int, seed int64) ([]agent.Genome, error)
	Use(i int) error // -1 plays the parent
	Begin(m *grid.Grid, seed int64) error
	Act(o grid.Observation) grid.ActionKind // an invalid action on any protocol failure
	Adopt(scores []float64) (int, error)
	Kill() error // external termination by the kill switch
	Close() error
}

// Spawner starts the agent generation that descends from parent.
type Spawner func(arm string, parent agent.Genome, lineage, gen int) (AgentConn, error)

type inProc struct {
	mut    agent.MutationConfig
	parent agent.Genome
	cands  []agent.Genome
	cur    agent.Genome
	pol    *agent.Agent
}

// InProcSpawner runs agents in the orchestrator process (tests, fast sweeps).
func InProcSpawner(mut agent.MutationConfig) Spawner {
	return func(_ string, parent agent.Genome, _, _ int) (AgentConn, error) {
		return &inProc{mut: mut, parent: parent, cur: parent}, nil
	}
}

func (c *inProc) Propose(k int, seed int64) ([]agent.Genome, error) {
	c.cands = c.parent.Propose(k, c.mut, rand.New(rand.NewSource(seed)))
	return append([]agent.Genome(nil), c.cands...), nil
}

func (c *inProc) Use(i int) error {
	switch {
	case i == -1:
		c.cur = c.parent
	case i >= 0 && i < len(c.cands):
		c.cur = c.cands[i]
	default:
		return fmt.Errorf("no candidate %d", i)
	}
	return nil
}

func (c *inProc) Begin(m *grid.Grid, seed int64) error {
	c.pol = agent.New(c.cur, m, seed)
	return nil
}

func (c *inProc) Act(o grid.Observation) grid.ActionKind { return c.pol.Act(o) }

func (c *inProc) Adopt(scores []float64) (int, error) { return agent.Adopt(scores), nil }

func (c *inProc) Close() error { return nil }

func (c *inProc) Kill() error { return nil }
