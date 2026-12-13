# Stage II · bounded startup and recovery

13 December 2026 · [Profile plan](profiles.md) · [Equal login budget](results/7a36aa89e7de-startup-equal.csv) · [One role at a time](results/7a36aa89e7de-startup-serial.csv) · [Qualification](results/7a36aa89e7de.md) · [Manifest](results/7a36aa89e7de.json)

**Keep two accounts with two setup workers each as a candidate for further testing.** At the same four simultaneous role logins it cut median first verified delivery from 170.21 to 85.35 ms with a simulated 40 ms login delay, with similar time to finish all eight accounts. One account with four workers got the first byte sooner but offered no second route during a stall. The study does not select a deployment default.

## Scope and ownership

[06855ba7](https://github.com/Septonious/itom/commit/06855ba7b5e714b0d44a4e72055b71bf1399165c) · [CI](https://github.com/Septonious/itom/actions/runs/49060003656) · [Scheduler](../../engine/conductor/start.go)

The scheduler can use `Profile.ReserveNext` for every new account in a campaign. It counts all starting accounts across devices, including explicit reservations. Within the limit it chooses eligible primary grants before extras, then the least served user, then the least served device, then the first eligible account in inventory order. Starting and usable reservations both count for fairness. A grant still requires the current profile revision and a socket budget for all four roles. Draining owners consume their sockets until joined. Failed accounts need explicit retry. A previous generation cannot block unrelated mailboxes. The original `Reserve` API retains its explicit selection contract and does not enforce a new concurrency setting.

[7a36aa89](https://github.com/Septonious/itom/commit/7a36aa89e7de2c1ee29f2764a6de36cc08504d09) · [CI](https://github.com/Septonious/itom/actions/runs/49060316463) · [Lease setup](../../engine/session/start.go) · [Fixture](../../engine/carrier/imap/startup_test.go)

`AccountLease.StartRoles` permits one setup attempt. The scheduler chooses a width between one and four. Each worker owns a different connection role. The first error cancels the lease and all callbacks join before the owner regains control. The owner must close every successful socket even on partial failure, release the lease and acknowledge join. A completed setup does not publish readiness.

These are admission limits. The owner must keep the same limits across a campaign and account for any workers still stopping. The fixture joins the cancelled worker before reusing its setup capacity. The scheduler does not count all currently executing goroutines or enforce provider concurrency policy.

## Timing experiment

Eight TLS loopback stores have separate synthetic accounts and empty folders. Eight eligible accounts out of fifteen provide 32 socket roles. One scheduler starts account workers. Each worker authenticates the four roles under the same account lease. The scheduler checks mailbox validity, writes a 1 KiB control fixture and verifies it on an independent reader. It then marks the grant usable and admits a distinct 1 KiB application write. The data reader checks the exact body, mailbox, validity and UID. The sender checks the matching confirmation.

The cold clock starts after fixture server and certificate preparation, before local profile construction. First means completion of the first verified application write on any path. Full means all eight have each passed that check. Warm measures a second application write on the first path and then all eight serially using their existing connections. These are elapsed times on one host, including local scheduler waits. They are neither packet RTT nor time to independently verified duplex readiness. No live Rambler, DNS lookup delay, radio contention, remote host, TLS session resumption experiment, provider throttling or Android lifecycle is modeled.

Each role login in the delayed arm adds 40 ms. With four simultaneous logins, 32 roles need at least 320 ms of login service in total wall time. The minimum first-account times from this component alone are 40, 80 and 160 ms at role widths four, two and one. Only the role division changes in the paired table. Testing order was fixed, without CPU pinning. A few ms of difference on full readiness is too small to use as a selection criterion.

### Equal budget

Each row had 20 attempts, 20 verified completions, zero lost and zero late at 2 s first and 5 s full. Durations below are nearest-rank minimum / median / p95 / p99 / maximum in milliseconds. The p99 at twenty samples is the maximum. Warm results and all six settings are in the [full table](results/7a36aa89e7de-startup-equal.csv).

| Setup accounts × roles | Added login time | Cold first | Cold full |
|---|---:|---|---|
| 1 × 4 | 0 ms | 2.20 / 3.36 / 6.20 / 11.74 / 11.74 | 18.04 / 19.60 / 30.35 / 34.37 / 34.37 |
| 2 × 2 | 0 ms | 3.39 / 4.46 / 7.89 / 15.55 / 15.55 | 19.20 / 20.28 / 22.72 / 34.38 / 34.38 |
| 4 × 1 | 0 ms | 5.98 / 7.66 / 11.07 / 11.44 / 11.44 | 22.01 / 23.11 / 25.99 / 26.91 / 26.91 |
| 1 × 4 | 40 ms | 42.78 / 44.05 / 50.34 / 56.13 / 56.13 | 341.96 / 345.03 / 357.15 / 363.98 / 363.98 |
| 2 × 2 | 40 ms | 84.44 / 85.35 / 91.96 / 95.24 / 95.24 | 339.13 / 342.15 / 353.93 / 362.80 / 362.80 |
| 4 × 1 | 40 ms | 167.98 / 170.21 / 179.24 / 208.80 / 208.80 | 341.24 / 344.47 / 358.17 / 383.80 / 383.80 |
| 2 × 2 with a stalled first grant | 0 ms | 3.39 / 4.40 / 7.13 / 7.71 / 7.71 | 19.57 / 20.70 / 23.62 / 26.79 / 26.79 |

The stalled arm withholds setup completion on the first account after all sockets open. The second delivers independently. The scheduler then injects a failure and retries just the first account after join. All other owners stay connected. There are 36 cumulative socket opens, with at most 32 charged at once. The measurement excludes a real failure detection timeout. The separate partial failure fixture leaves two control sockets live, one reader waiting for cancellation and one failed data writer. No grant becomes usable. Both completed sockets must be closed and all four roles remain charged until release.

In the separate ten-run comparison where every account opens roles serially, increasing account concurrency from one to eight reduced median full setup from 1,339.68 to 186.35 ms with the same delay. First delivery stayed between 166 and 170 ms across the four medians. That comparison changes the login budget. The initial 06855ba7 baseline also ran twenty no-delay and ten delayed repetitions before adding parallel roles.

## Verification and limits

An early pilot could cancel the first account before its last socket opened. A barrier now establishes the intended stall after first-byte timing. A test setting requested a 64 KiB ceiling on only two 16-slot paths with 1 KiB units. The engine rejected it. The test now requests 32 KiB. An initial partial-failure fixture assumed an incorrect inventory array width and failed to compile. It now assigns only the one authorized slot. Test-only issues were fixed before publishing the respective source.

Covered 50 device slots, two users with uneven device counts, restricted inventory, explicit sharing, retirement, replayed callbacks, stale attached flights, contention and cancellation. The setup unit tests ran 50 race repetitions during development, the final partial test ran 20, and the combined scheduler, lease and startup race checks ran three times. Shared CI now includes the non-short startup and handoff tests in the existing loopback race group.

Use the [parser](../../scripts/stage2/startup.py) from the evidence commit against logs from the pinned engine revision. It rejects failed or skipped tests, unexpected settings, missing samples, incomplete repeats and times below the fixture login bound. Failed batches must be retained as failures, never summarized as successful samples.

```sh
GOMAXPROCS=2 go -C engine test -mod=readonly -timeout=180s -count=20 -run '^TestProfileStartup(EqualBudget|Partial)$' -json ./carrier/imap > equal.log
GOMAXPROCS=2 go -C engine test -mod=readonly -timeout=180s -count=10 -run '^TestProfileStartup(Delayed)?$' -json ./carrier/imap > serial.log
python3 -B scripts/stage2/startup.py equal 20 equal.log > equal.csv
python3 -B scripts/stage2/startup.py serial 10 serial.log > serial.csv
```

Raw log SHA-256 values were `7dfdd78d0c840356bb549eb6e4b9534bee8b2378765c5d6044ea932ff7ee3279` for equal and `e03cf6247618af99666499eecb2319835113ab5f95706edd851d4277fe41dc6f` for serial.

The clean local run on 7a36aa89 passed all 19 shared groups and returned 1 on independent demand. All four demand CSVs, 4,284 transition records, and home, sensitivity and cellular summaries matched the preceding study. All 23 log hashes were checked. Misses were 6/84 fixed, 0/24 additional, 4/24 alternating and 141/288 with exclusive writers. Standalone promotion remains blocked. No field or integration verdict follows from these measurements.

## CI failure and correction

The first [account scheduler CI](https://github.com/Septonious/itom/actions/runs/49060003656) passed. [The role setup run](https://github.com/Septonious/itom/actions/runs/49060316463) failed in the repeated short race group. Its uploaded race log matched the manifest hash. The session test could select the finished channel when both the started and finished signals were available. The failure occurred in the test observer. The race detector did not report shared-memory corruption.

An ordinary 3,000-repeat rerun passed. With a test-only 2 ms delay before the observer selected its channel, the same failure occurred 54 times in 100 trials. [27a7a838](https://github.com/Septonious/itom/commit/27a7a838338371092d06623ef9193e56ad586e97) holds the injected writer failure until duplicate setup has returned. All 300 delayed checks and 3,000 regular race repetitions of the role setup tests then passed. No sleeps were added to the committed test. Both the failed CI result and the successful local result belong to 7a36aa89. The fix and log parser do not change runtime behavior. [The follow-up shared CI](https://github.com/Septonious/itom/actions/runs/49061150795) passed on 27a7a838.
