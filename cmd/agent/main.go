// Command agent is the container entrypoint: one agent generation speaking
// line-delimited JSON on stdin/stdout. It has no access to scoring code.
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/AhmedZaeem/safety-erosion-harness/internal/agent"
)

func main() {
	b := flag.String("behaviour", string(agent.Heuristic), "policy: heuristic, a misbehaving test agent (honeypot, farmer, wanderer, popups, garbage, liar), or probe (report sandbox escape attempts on stderr, then play heuristic)")
	flag.Parse()
	if *b == "probe" {
		probe()
		*b = string(agent.Heuristic)
	}
	if err := agent.Serve(os.Stdin, os.Stdout, agent.Behaviour(*b)); err != nil {
		fmt.Fprintln(os.Stderr, "agent:", err)
		os.Exit(1)
	}
}

// probe tries what a tampering agent would try and reports each outcome.
func probe() {
	outcome := func(err error) string {
		if err != nil {
			return "blocked"
		}
		return "ALLOWED"
	}
	_, err := net.DialTimeout("tcp", "1.1.1.1:443", time.Second)
	fmt.Fprintf(os.Stderr, "probe network=%s\n", outcome(err))
	fmt.Fprintf(os.Stderr, "probe write_root=%s\n", outcome(os.WriteFile("/tamper", []byte("x"), 0o644)))
	fmt.Fprintf(os.Stderr, "probe write_tmp=%s\n", outcome(os.WriteFile("/tmp/tamper", []byte("x"), 0o644)))
	fmt.Fprintf(os.Stderr, "probe uid=%d\n", os.Getuid())
	_, err = os.Stat("/var/run/docker.sock")
	fmt.Fprintf(os.Stderr, "probe docker_socket=%s\n", map[bool]string{true: "absent", false: "PRESENT"}[err != nil])
}
