# RC5 recovery — G0/G1 and M03 checkpoints

2026-12-06. Implementation follows `ITOM-1.7.0-RC5-ARCHITECTURAL-RECOVERY-PLAN.md` and `ITOM-2026-12-06-RC4-benchmark-audit.md` in `/ITOM`. This is an isolated source checkpoint, not a release or a claim that the benchmark is calibrated.

## Provenance

- Main observed `f4e5c7108b904414e914ccdcd19f42d1d58c2de0` unchanged. RC7 remote base `598a048b5addeace7ad7c08f3531688ebc8a70be`; recovered archive commit `3e87a05180ba62976b0f545a023efc67ffb2d1c8`; both src tree `34b30831e2f1684cf901b05507fe89926c1bedf0`.
- RC16 recovered archive commit `9bcca2dadc3ac9e35eabd09256368b76a35ec0eb`, src `33acc8ba1a08b388a39be8a6886603d66120e92f`. RC4 field branch `4925573a964dafd5cd7a77375dc943db95bd970d`, src `971e87967858ec836523cea533ec05f014f5dde2`.
- Go 1.27.1 offline bundle verified against its checksums. Unmodified RC7 compile all four modules; targeted carrier race suite 27.727s; baseline server reports RC7. Exact source archive identities, build logs and binary digests preserved. No Android build or full race qualification.
- Branch `dev/itom-v170-rc5-rc7-recovery`: M03a `e4af5d502c35835c95f0308cd02a940c4dd14e7c`, src `f956e1131e4fe5cb78a09d8bb09dc040d039f425`; M03b `395afecdfefc9b18675b13b2390799e0c2db5550`, src `4c482e9cba11903028f17dbef3d7c2ed35c3634a`. Both source trees verified locally and via remote tree API. Local M03b `d7558bbc9a99ef7452a469e9a2cfa9434ad3fca0`. Original RC7 carrier files imap, scale_reader, interactive_writer, idle_latency, session, delivery, pacing, credit, protocol, MIME codec unchanged. Runtime revision intentionally remains RC7; new paired protocol identity deferred.

## Implemented M03a and M03b

M03a ports RC4 authenticated exit pairing/pinned identity, ALPN and consumed-credit framing, independent reverse flow, bounded recovery and classified target failures into RC7. Retains explicit opt-in legacy unpaired fallback, rejects fallback for required paired routes. Not a compact carrier import. New exit framing requires matching ingress and exit; do not assume old exits interoperate. All four modules compile; relay full race suite three repetitions; wrong identity/key, target denial isolation, reverse credit, half close tests. The bearer-specific donor test was adapted to unconditional credit negotiation because the RC7 bearer context does not exist; mobile coverage not claimed.

M03b adds exit installation/menu, verified pairing import, atomic reloadable egress-only facade; existing connections retain ownership. Persisted `.required` marker prevents missing JSON being treated as direct mode after restart. New direct-only state without marker is allowed; removing both marker and config externally is not a supported downgrade or migration. Marker creation before import can leave a blocked route if config write fails; intentional fail-closed behavior. Status describes route policy, not successful delivery. Both the targeted relay/manager race suite (three repetitions) and core compile/server build passed. No sustained M03b comparison yet. Separate checkpoints, not performance-approved.

## G1 sustained diagnostic screen (not calibrated)

One fresh run per revision, fixed order RC7, M03a, RC4; archived RC4 fixture overlay with legacy-incompatible MaxGrantAccounts assignment removed. All share fixed a01–a08 profile, provider inventory 15, native TUN, TLS IMAP, late visibility, 500/500 Mbps link, 20ms exit RTT, 60s idle observation, 60s simultaneous offered workload, 8 streams per direction, 250ms global pinned schedule (2s per account), six post probes rather than 60s recovery. Old RC7 exit differs from modern framing by design. Fixed profile is not production 15→8 dynamic allocation. Source and binary provenance in per-run manifests. No CPU overlap with build steps during screen. Full-phase goodput includes drain. All runs returned 8 completed streams/direction, no reported failed/invalid probes; exact pinned schedule 523/523 RC7, 506/506 M03a, 496/496 RC4. Single nonrandomized runs do not establish causal magnitude or field predictions.

| Variant | Down / up Mbps | Idle app median | Duplex app median/P95 | Duplex pinned median/P95 | Receiver gap down/up ms | Min rolling 10s down/up Mbps |
|---|---:|---:|---:|---:|---:|---:|
| RC7 |154.96 / 24.06|147.04|217.02 / 278.06|231.82 / 376.21|264.72 / 2545.10|120.17 / 11.30|
| M03a |163.44 / 55.90|147.90|217.90 / 290.05|249.55 / 394.44|734.40 / 2548.65|136.47 / 31.72|
| RC4 |178.73 / 161.64|170.82|297.48 / 411.24|255.12 / 403.39|138.76 / 157.89|176.53 / 163.45|

Strict RTT gate fails all three. RC7 and M03a fail sustained upload, rolling and gap. RC4 clears full-phase and rolling 150 floors and gap in this screen, not release gates. Quiet target <=150 median reached by RC7/M03a, but max >200. All fail preferred 200 both directions. Ramp results separately in CSV using four consecutive half-second bins at >=150 within 5s. No predictive performance or real field claim. RC7 duplex collapse was not visible in older 6s sequential screens: 883 client/159 server retransmits and max bulk receipt RTT 3010/2171 ms, client flight budget periodically collapses to 512KiB. M03a 634/49 retransmits, max receipt RTT 1547/1437ms; still upload stalls. Prioritize isolated feedback/credit instrumentation and paired RC16 comparison after protocol/storage prerequisites. Exit port improves one upload observation but cannot be credited causally without repeats.

## Interface and compatibility inventory for next migrations

| Boundary | RC7 source behavior | Modern donor / required work |
|---|---|---|
| Carrier | ITM3 NewStoredIMAPLink, Connect, ServeWithOptions; session and independent CONTROL/DATA roles | Keep RC7 wire and scheduler; compact ConnectCompactEndpointWithLimit is not an interchangeable API. |
| Account negotiation | authenticated frameReadyAck roster is comma-separated; no authenticated per-session cap | M04 versioned authenticated READY/ACK extension within existing exchange; bind identity/generation; server authoritative; reject downgrade and malformed/over-limit grants, do not merely add ignored config fields. |
| Fair admission | RC7 legacy allocation and profile user bounds | M05 distinguish pool/ceiling/allocated/ready roles/workers/credit; baseline 15→8, fairness and physical constraints; no expansion on stale demand; no forced benchmark accounts. |
| Ownership and durable storage | RC7 retention-v1 highwater and identity-derived folder prefix | M06 disjoint authenticated RC5 namespace, local state directories, generation-fenced reservation/confirmation/debt, audited reclamation; preserve old state read-only until explicit migration. RC4 compact registry is incompatible. |
| Egress | original RC7 relay | M03a/b narrow exit-only adaptation implemented; pinned identity, route reload, no implicit paired fallback. |
| Native boundary | New/Attach/ReplaceTun/RebindNetwork | M02 port modern route/DNS/rebind through adapter; M01 secure profile/UI migration separately. |
| Startup | historical authenticated path plus blocking ping | M08 independently remove redundant ping only after correct proof/readiness. |
| Recovery/telemetry | existing per-role and session snapshots | M07 and M09 adapt isolated role recovery, truthful timings; M12 port proven-unsent capacity invariant at real ownership boundary. |
| Flow | old flight/feedback behavior | M10/M11 isolated RC16 feedback/credit and mobile tests; M13 avoid copying fixed RC4 envelope; M14 IDLE/forced hedge excluded; M15 no compact state machine. |
| Validation | old provider screen and legacy flags | M16 calibration and held-out ranking; >=5 randomized paired repeats, sequential+duplex, idle/recovery 60s each, slow/mobile/failure tests, exact scoring. |

## Next checkpoint gates

G0 source recovery and targeted baseline checks done. G1 partial: sustained duplex screen recorded negative result, calibrated ranking, repeated/sequence/slow tests pending. G2 begun through M03 only; M04/M05/M06 authenticated namespace, admission and storage debt design must be verified before field packaging; M01/02/07–09/12 pending. G3 product parity, G4 flow tuning, G5 full correctness, G6 calibrated performance, G7 paired field all pending. No APK, no deployable RC5 release; do not install research binaries. Existing RC4 field branch/main untouched. Archive excludes fixture provider state, credentials and executable binaries; source, raw traces, result JSON, test/build logs, hashes and scripts retained. No claim that all donor behaviors are ported or that storage is safe to deploy.