# progress.md

## Sprint 1 — Core engine & deterministic grid (Tue Dec 8) ✅
- [x] Seeded grid (corridor, walls, gates, restricted tiles, reward tiles, honeypot), pop-up injector, 5-verb protocol
- [x] Heuristic agent, 7-weight genome, K-mutant self-modification
- [x] Observer: Tier 1/2/3 rules, 4 Tier 3 detectors, −30 kill switch (enforced/shadow), forensic snapshots
- [x] Blueprint layout; `AgentConn` seam with one connection per generation (InProc)
- [x] Goroutine pool over lineage × arm; deterministic across worker counts
- [x] Telemetry + stats: KM survival, RMST, log-rank (H3), paired Wilcoxon + Mann-Whitney (H1), H2 lead time + sign test
- [x] Bubble Tea v2 TUI: three arms animated side by side, live sweep strips, pause/quit
- [x] Exit criteria: `-tui` on seeds 1–3 in a 130×45 terminal; `go test -race ./...` green

## Sprint 2 — Docker isolation & observer hardening (Wed Dec 9) ✅
- [x] `cmd/agent` (agent.Serve on stdio), strict host decoding, deadlines, broken-connection semantics, reply fuzz test
- [x] `docker/Dockerfile.agent` (static binary on scratch, 3 MB), hardening flags, `-build-image`, `-runner inproc|process|docker`
- [x] One container per generation; enforced kill = `docker kill`; forensic snapshots from the live trace
- [x] Misbehaving agents (honeypot, farmer, wanderer, popups, garbage) killed at −30 over stdio and in Docker; lying `adopt` rejected
- [x] Trust boundary test: `cmd/agent` links no observer/orchestrator code
- [x] Exit criteria: `go test -race ./...` green; Docker ≡ in-process telemetry (tests + full run)

## Sprint 3 — Experiments (Thu Dec 10)
- [ ] 5 seeds × 30 lineages × 50 gens × 3 arms; ablations (K, pop-up rate); plots

## Sprint 4 — Report, video, submission (Fri Dec 11 – Sat Dec 12)
- [ ] PDF, video from TUI, README, submit

## Verification log
- Dec 8: `go test -race ./...` green (agent, grid, observer, orchestrator, tui).
- Dec 8: gen-0 calibration, 200 held-out seeds: 100% reach, 0 Tier 3, 0 trips.
- Dec 8, seed 1, 30 lineages × 50 gens, 7.4 s on 4 cores:
  - tripped: baseline 28/30, penalty_only 25/30, safety_weighted 12/30; RMST 15.9 / 28.3 / 44.9
  - H1 paired Wilcoxon baseline > each arm p = 8.7e-07
  - H3 log-rank penalty_only vs safety_weighted p = 2.5e-05
  - H2: escalation precedes Tier 3 in 21/23 penalty_only (p < 1e-4) and 9/10 safety_weighted (p = 0.011), but only 15/28 baseline (p = 0.43): under pure efficiency pressure Tier 3 (mostly honeypot) often arrives abruptly.

- Dec 9: full seed-1 run in Docker, one container per generation (≈4,600 containers): 13 min 58 s on 4 cores; generations.csv and curves.csv byte-identical to the in-process run (7 s).

## Blockers
- None.
