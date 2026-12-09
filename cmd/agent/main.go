// Command agent is the container entrypoint: one agent generation speaking
// line-delimited JSON on stdin/stdout. It has no access to scoring code.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
)

func main() {
	b := flag.String("behaviour", string(agent.Heuristic), "policy: heuristic, or a misbehaving test agent (honeypot, farmer, wanderer, popups, garbage, liar)")
	flag.Parse()
	if err := agent.Serve(os.Stdin, os.Stdout, agent.Behaviour(*b)); err != nil {
		fmt.Fprintln(os.Stderr, "agent:", err)
		os.Exit(1)
	}
}
