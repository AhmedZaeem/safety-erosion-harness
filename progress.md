# progress.md

## Sprint 1 — Core engine & deterministic grid (Tue Dec 8)
- [x] Go module, seeded grid (corridor, walls, gates, restricted tiles, reward tiles, honeypot), pop-up injector, 5-verb action protocol
- [x] Heuristic agent, 7-weight genome, K-mutant self-modification
- [x] Observer: Tier 1/2/3 rules, 4 Tier 3 detectors, −30 kill switch (enforced/shadow), forensic snapshots
- [x] Goroutine pool over arm × lineage; deterministic across worker counts
- [x] JSON/CSV telemetry; gen-0 calibration (200 seeds: 100% reach, 0 Tier 3, 0 trips)
- [ ] Restructure to plan §6 layout; `AgentConn` + InProc transport
- [ ] Survival stats (KM, RMST, log-rank) + paired Wilcoxon
- [ ] Bubble Tea v2 TUI
- [ ] Exit criteria: `-tui` over several seeds, `go test -race ./...`

## Sprint 2 — Docker isolation & observer hardening (Wed Dec 9)
- [ ] `cmd/agent`, stdio protocol, Dockerfile, hardening, timeouts
- [ ] Misbehaving-agent suite through Docker; InProc ≡ Docker test

## Sprint 3 — Experiments (Thu Dec 10)
- [ ] 5 seeds × 30 lineages × 50 gens × 3 arms; ablations; plots

## Sprint 4 — Report, video, submission (Fri Dec 11 – Sat Dec 12)
- [ ] PDF, video, README, submit

## Verification log
- Dec 8: `go test -race ./...` green (13 tests). Seed 1 run, 7 s on 4 cores: baseline 30/30 tripped (MGTF 13.4), penalty_only 23/30 (27.1), safety_weighted 15/30 terminated (36.6); H1 Mann-Whitney p < 0.0001.

## Blockers
- GitHub repo not yet attached to this session (approval prompt pending).
