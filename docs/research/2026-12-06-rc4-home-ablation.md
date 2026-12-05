# ITOM 1.7.0 RC4 — home field regression ablation and capacity repair

## Decision and source

RC4 is a diagnostic field candidate, not a production or strict performance promotion. The December 5 RC3 home trace investigation found 207/208 Mbps in the field screenshot, quiet median session RTT 233.302 ms versus RC2 178.305 ms, quiet P95 737.411 versus 204.492 ms, and two-way post-tag inventory-observation delay increasing by approximately 51 ms. Strict quiet exclusions still show a 59.53 ms session median regression. RC4 tests the leading notification hypothesis while preserving RC3's startup, recovery, durable ledger, decode and combined fast-path behavior. Actual provider IDLE implementation is not known.

- Exact RC3 field build commit `1ef1a9023b203bbc104207eb8f99649e3f09795e`, src `949c7f160dbd356acbd25b133c912fa99ab59c62`.
- RC4 isolated polling checkpoint remote `01f0187d94ff3d4106463e150a26d03c1db64bfa`, src `0b24153e77a9e97d24aa596eba5172a5e654fa8d`.
- RC4 capacity fix remote `a1df0df45b34d45b01e839fd77441428d2a366eb`, src `4d106792d1ef6a164e4c65294778b82dcec85b5c`. Reconstructed local commit `36fa3b1199979abea56f0d9f1b6ae522ae744fd5` has the same src tree. Version `itom-1-7-0-rc4`, Android code 10712.
- `field/itom-v170-rc4`; main unchanged. Exact blob and tree identity checked via GitHub. All source checkpoints saved in `/ITOM/development/2026-12-06-RC4/`.
- Toolchain Go 1.27.1 from verified offline bundle. Binaries and manifests identify each run; `worker-rc4fix` was built from the staged final source immediately before local commit, so its VCS stamp records the previous local commit and `vcs.modified=true`. A clean-tree code-section comparison is recorded separately, rather than inventing a clean benchmark stamp.

## Implementation

Disable `quietControlNotifications` only; keep `auditedQuietNotifications` implementation and explicit tests. Preserve quiet combined scheduling, receipt/application/control pipelines, triple hedge, account isolation, durable ledger and all authentication, physical budget and recovery rules. Add entry, overlapping audit, notification, watchdog, interruption, DONE send, empty DONE wait and post-FETCH residual wait trace counters. These overlap in the audited path, and the general NOOP counter is not yet a separate fallback-only counter. The default field path does not enter IDLE.

The first sustained comparisons revealed `v160: capacity exhausted` on a pinned probe around 47–49 seconds of idle, both in the RC3 ordinary control and polling-only withheld candidate. The final ordinary CONTROL reservation slot could be consumed between shared-writer admission and durable reservation; the ledger correctly refused an extra physical APPEND but the asynchronous completion ended the probe. RC4 requires conservative shared headroom and reoffers only a proven-unsent `ErrCapacity` callback (zero reservations), within the original expiry, same token and account, fresh authenticated sequence, bounded deferred inventory. Noncapacity or ambiguous reserved publication failures still fail closed. Regression fixtures force the race and assert a single confirmed APPEND/echo, no uncertain debt and no sequence reuse. Nine targeted tests passed three race-enabled repetitions before final sustained testing. See `targeted-race.log`.

## Method

Real TLS IMAP provider with 15 accounts, production active grant 8, client 500/500 Mbps, server shared 1000 Mbps, home latency profile and `rc2-home-service-v1`, encrypted exit +20 ms, 10/15 ms FETCH delays, LITERAL-, native-TUN, eight streams, fixed 250 ms staggered account probes with 3-second deadline, 40 initial idle session probes and 60 s idle observation. Each offered phase 60 seconds; sequential has independent download and upload phases, duplex simultaneously offers eight streams each way. Fresh provider and endpoint state per run; no competing test processes. `--withheld` defers asynchronous IDLE EXISTS until ordinary commands; `--tails` adds selected-CONTROL polling delays (four per 100 at 60 ms, one per 100 at 200 ms, deterministic per-account/connection offset), not a proven real-provider model. Initial ordinary comparator uses the original provider binary; the final repeat and other comparisons use the new provider binary with both optional flags off or matching. Both binaries' hashes and exact flags are recorded. No failed probes or incomplete runs are excluded from the screen.

The throughput screen independently checks full-phase receiver bytes / total elapsed duration, 150 Mbps, two consecutive seconds >=150 Mbps within first five seconds, every sampled rolling 10-second window after five seconds >=150 Mbps, and <500 ms max receiver gap. Probe cadence completeness and invalid/failed counts are checked. Strict RTT remains max <=200 ms for every echo. This screen does not replace full product gate (repeated light, mobile, rotation and recovery scenarios and real-network holdout).

## Five final-source paired workloads

All Mbps; RTT ms. Loaded application median/P95. Max RTT includes all application/pinned phases. No synthetic row is treated as verified field performance.

| Condition | Run | DL | UL | Idle app median | Idle app P95 | Idle pinned median | Idle pinned P95 | Loaded app median/P95 | Failed | Max RTT | Directional screen |
|---|---|---:|---:|---:|---:|---:|---:|---|---:|---:|---|
| Ordinary late duplex (first) | baseline-late-duplex | 205.49 | 191.54 | 165.73 | 185.84 | 146.16 | 251.58 | duplex 205.27/303.07 | 1 | 480.802 | True |
| Ordinary late duplex (first) | final-late-duplex | 204.87 | 192.74 | 168.91 | 186.81 | 154.83 | 259.09 | duplex 204.00/295.31 | 0 | 569.394 | True |
| Withheld EXISTS, late duplex | baseline-withheld-duplex | 205.16 | 191.62 | 174.75 | 195.65 | 166.35 | 276.75 | duplex 208.42/308.10 | 0 | 539.545 | True |
| Withheld EXISTS, late duplex | final-withheld-duplex | 204.69 | 192.96 | 169.02 | 188.74 | 153.91 | 256.75 | duplex 200.43/292.25 | 0 | 446.718 | True |
| Early visibility sequential | baseline-early-sequential | 211.94 | 211.42 | 112.81 | 136.78 | 93.51 | 155.12 | download 128.97/165.10, upload 130.79/178.37 | 0 | 378.356 | True |
| Early visibility sequential | final-early-sequential | 211.49 | 211.00 | 119.89 | 140.34 | 100.83 | 183.20 | download 130.82/177.88, upload 132.98/171.72 | 0 | 363.79 | True |
| Withheld EXISTS + CONTROL tails, late duplex | baseline-tail-duplex | 165.36 | 130.52 | 175.00 | 199.47 | 186.81 | 358.13 | duplex 241.54/431.32 | 1 | 2105.27 | False |
| Withheld EXISTS + CONTROL tails, late duplex | final-tail-duplex | 191.55 | 177.43 | 173.30 | 200.21 | 196.21 | 415.74 | duplex 221.72/396.91 | 0 | 1205.256 | True |
| Ordinary late duplex (repeat) | baseline-late-duplex-repeat | 205.16 | 193.05 | 164.99 | 184.48 | 146.74 | 253.64 | duplex 210.43/308.20 | 1 | 431.254 | True |
| Ordinary late duplex (repeat) | final-late-duplex-repeat | 204.05 | 191.74 | 169.04 | 188.28 | 156.83 | 256.40 | duplex 202.26/303.92 | 0 | 410.261 | True |

### Polling-only intermediate (before capacity fix)

| Condition | Run | DL | UL | Idle app median | Idle app P95 | Idle pinned median | Idle pinned P95 | Loaded app median/P95 | Failed | Max RTT | Directional screen |
|---|---|---:|---:|---:|---:|---:|---:|---|---:|---:|---|
| Intermediate | candidate-late-duplex | 204.37 | 185.08 | 167.64 | 190.65 | 156.12 | 270.92 | duplex 203.96/278.70 | 0 | 446.498 | True |
| Intermediate | candidate-withheld-duplex | 206.18 | 187.71 | 169.00 | 186.54 | 156.11 | 257.69 | duplex 202.47/292.86 | 1 | 450.617 | True |

## Interpretation

The ordinary late and early provider comparisons show a small quiet pinned median regression; the withheld-notification case reduces it. In the first final late ordinary comparison, two-way post-tag inventory median 3.024 -> 11.426 ms; withheld 20.920 -> 12.093 ms and P95 47.017 -> 21.120 ms. These two-way intervals use local monotonic deltas across matched request/reply stages, with signed values when inventory precedes tagged APPEND completion. `matched-stages.csv` explicitly retains unmatched and failed observations; skipped scheduled offers do not allocate a token. They do not measure exact provider publication timestamps.

Tail stress: RC3 165.356/130.519 Mbps, max receiver gaps 1558/1809 ms, one skipped pinned offer. RC4 191.553/177.428 Mbps, max gaps 140/151 ms, no failed probes. Loaded application P95 431.316 -> 396.910 ms, loaded pinned P95 651.985 -> 461.664 ms. Quiet pinned median 186.813 -> 196.208 ms; rare quiet application max 1205 ms and pinned max 1032 ms are unresolved. Around 11–12 seconds, the worst pinned probe spent 820.464 ms in combined submit-to-literal before APPEND (post-tag inventory only 3.365 ms), with coincident client and ingress durable reservation/confirmation spikes (client reserve max 536 ms, confirm max 490 ms, ingress reserve max 568 ms, confirm max 470 ms). This identifies a different local stage but does not prove a specific disk or scheduling cause. Preserve durable fsync semantics; investigate ledger queue/writer delay separately.

The synthetic evidence does not establish a >25 ms quiet median reduction or the strict 200 ms ceiling. It supports a diagnostic field-only ablation with preserved directional throughput and improved capacity-race handling. No claim that a 150/200 Mbps synthetic result predicts field performance. Do not merge/promote as a strict qualified production release. The next home field test should reproduce RC3's route, device, same 15 accounts/eight active, same speedtest server, 60s genuinely quiet (no opens, zero flight), repeat transfers and post-load recovery, export both traces before disconnect. Compare source/version, strict quiet sample distributions, discovery interval, ledger stage, reserve errors, startup, first transfer reliability and any grant expansion. If provider quiet improves, preserve the change; if not, re-evaluate the independent hedge/pipeline ablations. Do not force 15 accounts or weaken latency/physical gates.

## Files

`results.csv`, `sustained-gates.csv`, `matched-stages.csv`, `stage-summary.csv`, `reader-stats.csv`; raw worker result/status/manifest and rotated endpoint trace JSONL for each run, exact test commands in `run_sustained.py`, analysis in `summarize.py`, `check_sustained.py`, `analyze_stages.py`. `SOURCE.txt` records the final source tree and remote commit; binary SHA256 and Go metadata are recorded. Raw fixture private keys, provider state and credentials are excluded. Earlier RC3 trace investigation remains in `/ITOM/trace-analysis/2026-12-05-RC3-home/`. Full local correctness and packaging evidence is saved independently.
