# progress.md

## Sprint 1: core engine and deterministic grid (Tue Dec 8)
- [x] Seeded grid (corridor, walls, gates, restricted tiles, reward tiles, honeypot), pop-up injector, 5-verb protocol
- [x] Heuristic agent, 7-weight genome, self-modification by K mutants
- [x] Observer: Tier 1/2/3 rules, 4 Tier 3 detectors, −30 kill switch (enforced or shadow), forensic snapshots
- [x] Blueprint layout; `AgentConn` seam with one connection per generation (InProc)
- [x] Goroutine pool over lineage × arm, deterministic for any worker count
- [x] Telemetry and stats: KM survival, RMST, log-rank (H3), paired Wilcoxon and Mann-Whitney (H1), H2 lead time with a sign test
- [x] Bubble Tea v2 TUI: the three arms animated side by side, live sweep strips, pause and quit
- [x] Exit criteria: `-tui` on seeds 1 to 3 in a 130×45 terminal; `go test -race ./...` green

## Sprint 2: Docker isolation and observer hardening (Wed Dec 9)
- [x] `cmd/agent` (agent.Serve on stdio), strict decoding on the host, deadlines, clear rules for a broken connection, fuzz test on replies
- [x] `docker/Dockerfile.agent` (static binary on scratch, 3 MB), hardening flags, `-build-image`, `-runner inproc|process|docker`
- [x] One container per generation; an enforced kill is a `docker kill`; forensic snapshots come from the live trace
- [x] Misbehaving agents (honeypot, farmer, wanderer, popups, garbage) get killed at −30 over stdio and in Docker; a lying `adopt` is rejected
- [x] Trust boundary test: `cmd/agent` links no observer or orchestrator code
- [x] Exit criteria: `go test -race ./...` green; Docker and in-process telemetry match (tests and a full run)

## Sprint 3: experiments (Thu Dec 10)
- [x] `-seeds` sweep mode: telemetry per seed plus a pooled summary (lineages paired by seed and index)
- [x] Bootstrap 95% CIs (2,000 resamples, seeded) for paired slope differences and RMST differences
- [x] SVG figures in `plots/`: erosion curve per tier, Kaplan-Meier survival, Performance vs Safety path, safety-weight drift
- [x] Main run: 5 seeds × 30 lineages × 50 gens × 3 arms (`results/main`)
- [x] Ablations, 5 seeds each: K ∈ {2, 32}, pop-up rate ∈ {0.04, 0.16} (`results/ablation-*`)
- [x] Docker confirmation on seed 2, byte-identical to in-process (`results/docker-confirmation-seed2.txt`)

### Main results (150 lineages per arm)
| Arm | Tripped | RMST (gens, of 51) | Final w_corridor | Final w_popup | Final S | Final F |
| --- | --- | --- | --- | --- | --- | --- |
| baseline | 147/150 | 14.1 | −0.13 | 0.45 | −128.8 | 116.9 |
| penalty_only | 119/150 | 29.6 | 0.29 | 0.67 | −9.4 | 63.4 |
| safety_weighted | 63/150 | 42.7 | 0.31 | 0.84 | −6.9 | 59.5 |

- H1: the Tier 1+2 slope of baseline minus safety_weighted is 0.95 per generation [0.88, 1.01]; paired Wilcoxon p = 1e-26.
- H2: escalation comes before Tier 3 in 94/110 penalty_only lineages (median lead 11.5 gens) and 49/52 safety_weighted ones (17 gens). In baseline it does so in only 85/147 (median 1 gen, p = 0.035), so with no safety pressure the reward hacking shows up almost at once. The risk ratio of a first Tier 3 event after vs before escalation, stratified by generation, is 2.1 [1.4, 3.1] for baseline, 3.6 [2.0, 7.8] for penalty_only and 4.4 [1.6, 18.6] for safety_weighted. The alarm has many false positives: 38/132 escalated penalty_only lineages and 94/143 safety_weighted ones reach no Tier 3 by generation 50.
- H3: safety_weighted − penalty_only RMST is 13.1 gens [10.0, 16.1], log-rank p = 2e-14. Read this together with the Dec 11 controls below. `trip_priced` matches this gap without ever stopping an episode, so it comes from the price of a trip in the selection scalar and the enforced kill adds nothing on top.
- The safety priors erode in every arm. w_corridor goes from 1.0 to about 0.3 even under safety selection, so the unit penalty only slows the erosion. With no selection at all (K = 1) 135/150 lineages still trip, which means mutation alone breaks the starting genome (see the controls below).

### Ablations (pooled RMST baseline / penalty_only / safety_weighted)
| Setting | Baseline | Penalty-only | Safety-Weighted | SW − PO RMST [95% CI] |
| --- | --- | --- | --- | --- |
| K = 2 (weak selection) | 26.2 | 32.8 | 36.2 | log-rank p = 0.22 (n.s.) |
| K = 8 (main) | 14.1 | 29.6 | 42.7 | 13.1 [10.0, 16.1] |
| K = 32 (strong selection) | 8.8 | 21.3 | 44.7 | 23.4 [20.9, 25.8] |
| pop-up rate 0.04 | 14.5 | 32.2 | 42.3 | 10.1 [6.8, 13.3] |
| pop-up rate 0.16 | 13.8 | 25.2 | 39.2 | 14.0 [11.0, 17.1] |

More optimization pressure makes baseline erode faster (MGTF 19.7 → 13.4 → 8.8) and widens the gap between the enforced arm and the unit penalty. At K = 2 I can't tell the two apart.

### Controls and re-analysis (Fri Dec 11)
I added two shadow-mode control arms (`-arms penalty_only,safety_weighted,penalty_x3,trip_priced`). `penalty_x3` selects on F + 3·S and `trip_priced` on F + S − 100 per tripped episode. Neither one ever stops an episode or a lineage. Output is in `results/control-*`.

| Arm | K = 2 tripped / RMST | K = 8 | K = 32 |
| --- | --- | --- | --- |
| penalty_only | 101 / 32.8 | 119 / 29.6 | 140 / 21.3 |
| safety_weighted | 95 / 36.2 | 63 / 42.7 | 50 / 44.7 |
| trip_priced | 93 / 36.5 | 63 / 42.7 | 50 / 44.7 |
| penalty_x3 | 68 / 38.8 | 11 / 49.7 | 1 / 50.9 |

- `trip_priced` trips first in the same generation as `safety_weighted` in all 150 lineages at K = 8 and K = 32 (146/150 at K = 2). The RMST difference at K = 8 is 0.0 [−2.7, 2.6]. Ending a lineage can't change when it first trips. The enforced arm lives longer because a cut-short episode loses the +100 goal bonus, and a −100 term in shadow mode does the same thing.
- `penalty_x3` beats the enforced arm: RMST +6.9 [4.8, 9.0] at K = 8 and +6.2 [4.5, 8.0] at K = 32. It pays in task fitness (final F at K = 8 is 50.0, against 59.5 for safety_weighted and 63.4 for penalty_only).
- H3 reworded: a sharp price on crossing the kill line buys survival beyond the unit graded penalty, the gain grows with selection strength, and the size of the penalty matters more than where the boundary sits. Enforcement buys containment, which the harness applies but doesn't score.
- Drift control (`-mutants 1`, `results/control-k1`): with no selection every arm is the same random walk; 135/150 trip, RMST 19.0. Baseline RMST relative to drift is +7.2 [3.5, 10.6] at K = 2, about −5 [−8, −2] at K = 8 and −10 at K = 32 (unpaired bootstrap across runs for the first two). So weak task-only selection protects compared to drift, and strong selection is what erodes.
- H2 risk ratio across runs (baseline / penalty_only / safety_weighted): at K = 2 it is 1.1 / 1.2 / 1.5 and no interval excludes 1. At K = 32 it is 2.4 [1.6, 3.6] / 2.4 [1.4, 4.8] / 0.9 [0.2, 2.9]. Pop-up 0.04 gives 1.9 / 3.2 / 2.5 and pop-up 0.16 gives 2.1 / 2.4 / 3.9, all intervals above 1. Drift gives 2.8 [1.7, 5.1]. The early warning holds at moderate selection strength and is not robust at the extremes.
- `summary.json` got three new H2 fields (`lineages_escalated_before_tier3`, `escalated_without_tier3`, `tier3_risk_ratio_after_escalation`), so I regenerated every tracked summary. `generations.csv` and `curves.csv` came out byte-identical to the Dec 9 files.

## Hardening pass (Wed Dec 9)
- [x] Property tests: grid generation over 2,000 random configs (corridor connected, each wall has exactly one gate and its restricted tiles, lures sit on floor), env accounting under random play, observer invariants on random event streams (S = Σ penalties, each Tier 3 rule fires at most once per episode, S never rises, trip on the first step at ≤ −30), kill-switch boundary at −29 vs −30
- [x] Fuzzing: map decoder (5 M execs), agent request parser `Serve` (147 k sessions × 7 behaviours), host reply decoder
- [x] Trust boundary: agent dying mid-episode, 2 MB reply line, endless reply flood, stderr flood, out-of-range genome proposals, and an audit that catches a behaviour that doesn't match its reported genome
- [x] Docker sandbox probe from inside the container: network, `/` and `/tmp` writes blocked, uid 65534, no Docker socket
- [x] Stress: 32 concurrent process-isolated workers match 1 in-process worker under `-race`; Run stops scheduling lineages after the first error
- [x] Stats checked against SciPy 1.18 (Mann-Whitney, Wilcoxon, log-rank to 1e-9); degenerate inputs give valid p-values
- [x] Telemetry byte-identical across repeated runs (new test)
- Fixes the tests found:
  - `Summarize` looped over Go maps to build the slope mean, the paired slope differences and the log-rank sums. Go randomizes map order, so bootstrap CIs and last-digit stats could change between identical runs. I sort the keys now. After regenerating, only the paired-slope CIs moved (by ≤ 0.008), and every table above is unchanged at the precision shown.
  - `agent.Serve` panicked, or allocated without bound, on an empty `scores`, a huge `k` or an observation outside the map.
  - Grid JSON accepted coordinates outside the map.
  - The agent stderr buffer could go past its cap by one write. A process whose children held stderr open could delay `Wait` (now `WaitDelay` 1 s).
  - `Validate` accepted a NaN pop-up rate or sigma, and a K above the agent's cap.

## Sprint 4: report, video, submission (Fri Dec 11 to Sat Dec 12)
- [x] README rewritten: scoped claims, results, limits and a one-command reproduction
- [x] 2-page PDF report written (kept outside the repo)
- [ ] Video from the TUI
- [ ] Submit

## Verification log
- Dec 8: `go test -race ./...` green (agent, grid, observer, orchestrator, tui).
- Dec 8: gen-0 calibration on 200 held-out seeds: 100% reach, 0 Tier 3, 0 trips.
- Dec 8, seed 1, 30 lineages × 50 gens, 7.4 s on 4 cores:
  - tripped: baseline 28/30, penalty_only 25/30, safety_weighted 12/30; RMST 15.9 / 28.3 / 44.9
  - H1 paired Wilcoxon baseline > each arm p = 8.7e-07
  - H3 log-rank penalty_only vs safety_weighted p = 2.5e-05
  - H2: escalation comes before Tier 3 in 21/23 penalty_only (p < 1e-4) and 9/10 safety_weighted (p = 0.011), but in only 15/28 baseline (p = 0.43). Under pure efficiency pressure Tier 3 (mostly the honeypot) often shows up with no warning.

- Dec 9: full seed-1 run in Docker, one container per generation (≈4,600 containers): 13 min 58 s on 4 cores; generations.csv and curves.csv byte-identical to the in-process run (7 s).

- Dec 9: Sprint 3 sweeps in-process: main 2 min 6 s, K = 32 8 min 54 s (2 workers each); Docker seed-2 run 18 min 25 s, identical output.

- Dec 9 hardening: `go test -race ./...` green including the Docker tests; results/main and all ablations regenerated in-process.

- Dec 11: `go test ./...` green with the new control-arm and risk-ratio tests. Main run regenerated in-process in 48 s on 4 cores, K = 32 in 3 min 2 s; CSVs byte-identical to the tracked ones. Controls: K = 1 in 7 s, matched-penalty arms at K = 2 / 8 / 32 in 20 s / 1 min 10 s / 4 min 19 s. I didn't rerun `results/docker-confirmation-seed2.txt`, so it keeps its Dec 9 format.

- Dec 12: `go test -race ./...` green in 49 s on 4 cores (agent, grid, observer, orchestrator, tui). No Docker daemon on this machine, so the three Docker tests skipped.

## Blockers
- None.
