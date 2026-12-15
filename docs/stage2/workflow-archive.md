# Stage II workflow index

**Packaging is frozen. RC18 was rejected.** The [active Stage II workflow](../../.github/workflows/itom-2-stage2.yml) on `work-2.0-stage2-development` has no automatic or manual packaging job. Passing offline checks cannot authorize an RC, field test or release. The [Stage I UI workflow](../../.github/workflows/itom-2-ui.yml) and the frozen application tree are unchanged.

The owner requested [RC19](rc19.md) for controlled field testing. The [temporary workflow](https://github.com/Septonious/itom/blob/6a9da13b11d0ab5dc44a7f23cb6cf6750280e0c2/.github/workflows/itom-170-field.yml) checked out the reviewed source at 8378ce1d in both jobs. It was retired after that run. Routine packaging remains suspended.

## Current checks

On a relevant push or pull request, the shared standalone suite and transport tests start independently. After transport checks pass, two runners measure Full and Direct separately. Each runs both 15 s and 60 s per direction on LITERAL−. These are distinct workloads. Stability requires repeated matched trials, including the reverse source order on the same runner. A newer run on the same ref cancels obsolete work. Treat interrupted or missing results as incomplete. Download evidence before the 30-day artifact expiry.

Paired runs wait for a successful server-side CONTROL body FETCH on all 15 live account readers before starting the client. The wait shares the 45 s readiness budget. `control_readiness` records it separately from client startup. The ordinary cold-start fixture and production grant negotiation are unchanged. A different ordered grant on any source invalidates the comparison.

Each native trial uses one provider and the same candidate qualification code for [RC17](https://github.com/Septonious/itom/commit/be9ee8cf56d425053d15997ed81d883e8f5fc857), the candidate and [rejected RC18](https://github.com/Septonious/itom/commit/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d), in that order on one runner. The worker resolves local Go modules against each clean source tree in temporary directories. The qualification tree ID and provider digest must match. The worker digest, source commit, transport marker and eight negotiated accounts are recorded separately. A slow, complete control can be compared. A missing phase, lost reply, dirty checkout or mismatched fixture blocks the comparison.

- Full adds 21 ms RTT to the encrypted exit. Each direction needs at least 100 Mbps over the complete transfer and every post-ramp sliding 10 s window, with the existing 5 s ramp and verified-byte checks.
- Application and adaptive RTT each need median ≤150 ms and p95 <200 ms for idle, download, upload, recovery and every light interval. Any unrounded p95 increase against either control fails that phase. No averaging across directions, repetitions or sources.
- Pinned probes keep the same-account coverage and 400 ms veto. The eight-account sweep takes 4 s, so coverage for each 3 s light phase name spans both repetitions. Direct uses zero added delay and keeps its historical strict and latency verdicts. The `p95_increases` list shows each pinned and Direct p95 increase against each control with the prior and current values and sample counts. Review the small pinned counts before interpreting their tails.
- Select `extended` on manual dispatch or put `[extended-home]` in the head commit message of a matching source push. Documentation-only pushes outside the tested paths stay excluded. This adds LITERAL+ at both durations, a 15 s delayed-provider holdout, all six cellular cases and paired mixed replays with built-in public timings. Mobile and mixed results are diagnostics only.
- Each mixed replay requires complete native and paired evidence, the TLS and UDP workloads and the 400 ms veto. The `rc22-cell` fixture caps both directions at 40 Mbps. It retains the full home assessment in `home_exit_failures` as information. All Full application and adaptive p95 increases still block, including on this capped fixture. The other Full replays also enforce the home thresholds.
- Paired `direct` and `exit` timing envelopes bind to the eight negotiated accounts in order and rotate three ranks per bin (`grant-ordinal-v1`). The earlier alias calculation could collide on nonconsecutive grants. Standalone historical runs keep that calculation. Observed-service tables keep their original fixed ordinals (`observed-ordinal-v1`). Any change to a bound grant fails the replay.

Application echoes have a 3 s deadline. Native idle and recovery each require 24 replies. Replays with a longer idle observation must also cover the requested time. Each light interval needs 3 s of evidence. The checks include time spent waiting for replies and the 250 ms pauses between them, allowing one boundary tick. Loaded echoes use a 250 ms ticker that may coalesce during a slow reply. All loaded samples must reconcile with the directional series. Receiver buckets may cover drain only through the actual end of the transfer.

The 500 ms adaptive schedule allows one missing boundary tick per phase. Count distinct launches and check their span separately for each interval, including each light repetition. A 3 s light interval needs at least five replies with launch times spanning at least 2 s. Idle and recovery use the duration implied by their application replies and pauses. At least 95% of observed adaptive opportunities, including skips, must return valid replies. Pinned skips include retries and remain separate.

For local comparison use Go 1.27.1, a clean candidate checkout, sibling checkouts at the two exact commits above and a fresh output directory outside all three. Run from the candidate root. Set the expected protocol marker explicitly, even when two revisions share it.

```bash
export GOWORK=off GOTOOLCHAIN=local PYTHONDONTWRITEBYTECODE=1 GOMAXPROCS=2 GOMEMLIMIT=768MiB
(cd src/qualification && go mod download)
out=$(mktemp -d)
python3 src/qualification/compare_native.py "$out/full-15" \
  --candidate "$(git rev-parse HEAD)" --revision itom-2-0-rc19 \
  --rc17 ../rc17 --rc18 ../rc18 --route full --seconds 15
```

Repeat with distinct output paths for 60 s and Direct. Before any stability claim, rerun each workload on the same runner with `--reverse` and fresh output paths. The actual order appears in `comparison.json` as `order`. Keep both verdicts and every interruption. Ordinary CI measures one order only. Each output contains a `screen.json` per source and a `comparison.json` with failures and p95 values. The native command returns nonzero on any failed decision. For interrupted or missing results, inspect `comparison.json` and the affected source’s `failure.json` for the stage and sanitized error class. The runner continues other feasible measurements. Use `--replay rc16-a` in place of `--seconds 15` for a separate diagnostic with `replay.json` per source. Only summarized local evidence is uploaded. Private field captures stay outside CI.

## Retired definitions

The [complete workflow directory at d70f19e0](https://github.com/Septonious/itom/tree/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows) preserves all 76 definitions. This branch retired 66 ITOM 1.x definitions (30 versioned RC workflows, 32 RC35–37 studies and four v1.5.1 workflows) and the eight Stage II entries below. Other branches and historical Actions runs are unaffected.

| Archived source | Purpose and original outputs |
|---|---|
| [Field 1 pair](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-stage2-field.yml) | Target of the old field link in the frozen UI9 README. Android ARM64 test APK and Linux amd64 measurement peer in `itom-stage2-field-<sha>`, plus build reports. |
| [Integrated field pair](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-integrated.yml) | Rejected RC18 Android ARM64 APK and Linux amd64 server. Combined `itom-rc18-arm64-amd64`, separate `itom-rc18-android-arm64` and `itom-rc18-linux-amd64`, optional split volumes, source, signatures, hashes and emulator checks. |
| [ARM launch](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-arm-smoke.yml) | Standalone launch of a historical Field 1 artifact. |
| [Native home](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-native-home.yml) | Independent home, transport and mobile jobs. |
| [Mail replay](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-mail-replay.yml) | Thirty sensitivity cases and four comparisons. |
| [RC22 comparison](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-compare-rc22.yml) | Historical version matrix. |
| [RC17 comparison](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-rc17-comparison.yml) | RC16 and RC17 paired replays. |
| [RC18 comparison](https://github.com/Septonious/itom/blob/d70f19e09315e9c2dd3c6f3d4332b1d255eeed5d/.github/workflows/itom-2-rc18-comparison.yml) | RC17 and RC18 paired replays. |

Historical build scripts remain available for source review. No active Stage II job invokes them. Keep packaging on hold through repeated clean comparative testing and independent review.
