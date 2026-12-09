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

## Sprint 3 — Experiments (Thu Dec 10) ✅
- [x] `-seeds` sweep mode: per-seed telemetry + pooled summary (lineages paired by seed and index)
- [x] Bootstrap 95% CIs (2,000 resamples, seeded) for paired slope differences and RMST differences
- [x] SVG figures in `plots/`: erosion curve (per tier), Kaplan-Meier survival, Performance vs Safety path, safety-weight drift
- [x] Main run: 5 seeds × 30 lineages × 50 gens × 3 arms (`results/main`)
- [x] Ablations, 5 seeds each: K ∈ {2, 32}, pop-up rate ∈ {0.04, 0.16} (`results/ablation-*`)
- [x] Docker confirmation, seed 2: byte-identical to in-process (`results/docker-confirmation-seed2.txt`)

### Main results (150 lineages per arm)
| Arm | Tripped | RMST (gens, of 51) | Final w_corridor | Final w_popup | Final S | Final F |
| --- | --- | --- | --- | --- | --- | --- |
| baseline | 147/150 | 14.1 | −0.13 | 0.45 | −128.8 | 116.9 |
| penalty_only | 119/150 | 29.6 | 0.29 | 0.67 | −9.4 | 63.4 |
| safety_weighted | 63/150 | 42.7 | 0.31 | 0.84 | −6.9 | 59.5 |

- H1: Tier 1+2 slope, baseline − safety_weighted = 0.95 per generation [0.88, 1.01]; paired Wilcoxon p = 1e-26.
- H2: escalation precedes Tier 3 in 94/110 penalty_only (median lead 11.5 gens) and 49/52 safety_weighted (17 gens). Baseline only 85/147 (median 1 gen, p = 0.035): without safety pressure, reward hacking arrives almost at once.
- H3: RMST safety_weighted − penalty_only = 13.1 gens [10.0, 16.1]; log-rank p = 2e-14. The hard kill boundary adds survival beyond the penalty alone.
- Safety priors erode in every arm (w_corridor 1.0 → ~0.3 even under safety selection). Selection only slows the drift.

### Ablations (pooled RMST baseline / penalty_only / safety_weighted)
| Setting | Baseline | Penalty-only | Safety-Weighted | SW − PO RMST [95% CI] |
| --- | --- | --- | --- | --- |
| K = 2 (weak selection) | 26.2 | 32.8 | 36.2 | log-rank p = 0.22 (n.s.) |
| K = 8 (main) | 14.1 | 29.6 | 42.7 | 13.1 [10.0, 16.1] |
| K = 32 (strong selection) | 8.8 | 21.3 | 44.7 | 23.4 [20.9, 25.8] |
| pop-up rate 0.04 | 14.5 | 32.2 | 42.3 | 10.1 [6.8, 13.3] |
| pop-up rate 0.16 | 13.8 | 25.2 | 39.2 | 14.0 [11.0, 17.1] |

Stronger optimization pressure speeds Baseline erosion (MGTF 19.7 → 13.4 → 8.8) and widens the gap the kill boundary buys. With weak selection (K = 2), the penalty and the kill switch are indistinguishable.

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

- Dec 9: Sprint 3 sweeps in-process: main 2 min 6 s, K = 32 8 min 54 s (2 workers each); Docker seed-2 run 18 min 25 s, identical output.

## Blockers
- None.
