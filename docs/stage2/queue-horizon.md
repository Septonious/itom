# Stage II variable-delay correction

14 December 2026 · [4484815c](https://github.com/Septonious/itom/commit/4484815c5f0a20b59cbe9eaa5026e6756376a479) · Generated mailboxes · Development branch

[Initial sender and reader study](queue-study.md) · [Variation and regressions](queue-variation.md) · [Local mobile repeats](queue-repeats.md) · [GitHub trial results](queue-ci.md) · [Earlier transport comparison](reader-rebuild.md)

## Development decision

Continue testing on the dedicated branch. RC7 remains the previous field package. All of these experiments use the RC7 label internally. Check source identities when comparing them. The work changes neither the protocol nor the acceptance criteria. No live mail service was accessed.

## What changed

1. A DATA reader waits up to the existing 100 ms limit before auditing a quiet mailbox. An IDLE notification still wakes it at once. The [silent-tail test](../../src/mailstream/data_audit_test.go) removes even the command-boundary notification. The isolated RC22 home replay issued 9,379 SELECT commands versus 23,045. Control FETCH polling remained essentially unchanged.
2. Observed-service replay now reserves time for its requested idle period. It rejects a missing runtime capture on either side. An [interrupted early trial](queue-study.md#deadlines-and-evidence) exposed the issue. Per-request deadlines and production trace lifetime are unchanged.
3. The sender checks fresh control and DATA clocks before allowing a new full burst. It can temporarily limit new data while the longer-lived shared queue guard gathers evidence. Guarded, intermediate-rate pacing allows two framed records. The learned rate, debt, grant, application credit and four-record slow-link floor remain separate.
4. Reducing the guarded horizon unconditionally cost more than half of fast mobile throughput in one comparison. The [final calculation](../../src/mailstream/publication.go) uses the slower of the two minimum RTTs. With both known, its floor ranges from 500 ms when both minima are at most 100 ms to 300 ms when either reaches 200 ms. Each 1 ms of additional minimum in that range reduces the floor by 2 ms. Preserve at least one measured full DATA round plus 50 ms, subject to the existing persistent cap. The rule only uses authenticated measurements already present. It adds no polling, timers or persistent queues.

## What worked and what still fails

| Workload | Useful downstream / upstream Mbps | Decision |
|---|---|---|
| Ordinary home on Actions | 231.42 / 207.08, 228.44 / 228.81, 218.65 / 225.09, 223.44 / 203.80 | Four of four above 200 each way. Both full policies passed 0/4. |
| RC22 home replay on Actions | 116.30 / 126.87 | Two pinned download medians above 400 ms |
| RC22 cellular replay on Actions | 21.91 / 29.91 | One pinned upload median above 400 ms |
| Variable 170/88 encrypted, local | 37.21 / 46.80 and 37.26 / 50.48 | Complete transfer phases. Two missing light-phase observations per run |
| Variable 170/88 encrypted, Actions | 36.71 / 53.10 | Missing pinned observation after the 2 Mbps burst |
| Variable 20/10 direct, local | 9.20 / 5.43 | The diagnostic screen passed. The earlier reader-only build delivered 11.57 / 6.75. |

The full home gates are stricter than aggregate application rate. The encrypted runs each failed just one strict condition. Download in trial 3 and upload in trial 4 took 6.0 seconds to sustain 200 Mbps against a five-second limit. Trial 1 also had an upload ramp of 7.5 seconds and pinned tails. Trial 2 missed adaptive recovery p95 and maximum. The alternative requires near-100 ms medians and 150 ms p95 on individual paths. The previous 323014ae build passed that option once. The result did not repeat on this build. All four final home trials and every sample summary are linked in the [CI register](queue-ci.md#4484815c).

The [mobile comparison](queue-variation.md) identifies a concrete regression and a partial recovery. Only compare like workloads. In the 170/88 timed exit case, 323014ae achieved 20.47/16.94 locally and 21.34/26.32 on Actions. The correction more than doubled upload on both. Download still falls short of bea35ac8's 47.64 Mbps locally and 44.42 on Actions. The higher observed rate in some later tests cannot be assigned solely to a code change. Grants, phase alignment and runner service vary.

The [RC22 cellular replay](queue-ci.md#rc22-cell) is a separate 40/40 stress workload. In the order bea35ac8, 323014ae, 4484815c, the application upload medians were 409.91, 326.98 and 278.65 ms. The latest run gave 176.60 / 278.65 / 552.72 / 652.55 ms (70 replies, none lost). The adaptive upload gave 204.81 / 313.24 / 485.51 / 644.59 ms (87 replies). The sixth pinned account returned 214.58 / 509.91 / 919.70 / 919.70 ms (6 replies). It is still a failure. Download median changed in the opposite direction, from 233.74 to 248.53 to 264.04 ms.

The two RC16 captures still missed on the first pinned line. On RC22 home, a04 and a05 gave 233.68 / 437.61 / 733.13 / 733.13 and 324.86 / 468.86 / 649.42 / 649.42 ms (six replies each) under download. Application download gave 105.48 / 189.69 / 332.33 / 437.65 ms (69 replies). No evidence here identifies a bad public endpoint or proves a home ISP fault. [Earlier visibility](queue-followup.md#earlier-visibility) reduced some medians in a deliberately altered sensitivity test. Keep normal visibility as the primary comparison.

## Verification and reproduction

The sender comparison uses a byte-accounted FIFO, independent delayed receipt clocks and controlled access delay changes. In the 30 original cases, 7/30 exceeded 400 ms before the combined sender changes. The first combined checkpoint and the final one both cleared the 30 checks. The [extended delay study](queue-variation.md) then varied the first 500 ms step, capacity and probe phase. Across 144 such combinations, 50 before the change and one after it exceeded the 400 ms median ceiling. The 5 Mbps miss remains a failure. Rates in this narrow model describe tail delivery through one sender. They cannot qualify native application throughput.

The new variable-delay regression selects the 72 combinations for the 40, 88 and 170 Mbps inputs. With only the test applied on 323014ae, four cases fell below the 75% delivery requirement, at 29.989, 65.955, 126.825 and 126.091 Mbps respectively. All 72 cleared both requirements on 4484815c. Every final rate and control distribution matched the corresponding floor row in [the study](queue-rotations.csv). The [Go tests](../../src/mailstream/delivery_fifo_test.go) log each minimum, median, p95 and maximum with its count. Run the following in a fresh checkout with the pinned Go toolchain.

~~~sh
export GOWORK=off GOMAXPROCS=2
(cd src/mailstream && go test -mod=readonly -count=1 -v -run 'TestDeliveryWithDelayedControl|TestFastDeliveryWithVariableLatency|TestQueueHorizonNeedsTwoMeasuredMinima' .)
(cd src/mailstream && go test -mod=readonly -race -count=3 -shuffle=on -run 'Test.*(WithVariableLatency|DeliveryWithDelayedControl|QueueHorizon|SlowPublication|PublicationGuard|Radio|ControlHold|Pacing|QueueGuard|Guard|DataIdleSelection|IncomingGenerationCarries)' .)
(cd src/mailstream && go test -mod=readonly -count=1 -p 1 ./...)
(cd src/qualification && go test -mod=readonly -count=1 ./... && go vet ./... && python3 -m unittest discover)
python3 scripts/stage2/qualify.py
~~~

For native workloads and paired replays use the [reproduction commands](queue-study.md#reproduction-on-a-clean-revision) in a fresh directory for each run. Keep eight actually granted accounts. Serialize network workloads and use the exact source identity, fixture identity, route, offered load and launch order. [All three clean local mobile runs](queue-repeats.md) include all short phases and both attempted failures and skipped opportunities.

### Recorded checks on 4484815c

- The local full Go package run took 392.212 seconds, with 388 passed test and subtest events and six opt-in RC35 experiments skipped. Both qualification Go packages passed, along with vet and 24 Python tests. The three shuffled race repetitions ran on the identical candidate files using a Go overlay before commit. The tests on the submitted source reproduced all 72 distributions. [Transport regression on Actions](https://github.com/Septonious/itom/actions/runs/49340017381/job/151832370907) passed too.
- [Shared qualification](https://github.com/Septonious/itom/actions/runs/49340017555) passed 19/19. [Integrated Android build and launch](https://github.com/Septonious/itom/actions/runs/49340017359) both passed. The separate [standalone studies](queue-study.md#verification) still have known failures and were repeated on 323014ae. The standalone engine did not change.
- [Native home and mobile](https://github.com/Septonious/itom/actions/runs/49340017381) and [field sensitivity](https://github.com/Septonious/itom/actions/runs/49340017431) both failed overall. All six mobile CI diagnostics missed. The 5/5 Mbps drain still lacked a verified upload. The 30 field sensitivity jobs include historical controls, so the 24 successful jobs cannot be counted as 24 successful current builds. Zero of the four observed-service jobs cleared the diagnostic screen.

## Next decision

The [short-phase study](queue-coverage.md) reproduces a coverage failure under a single refusal interval without losing a sent packet. Moving a re-offer from 250 to 500 ms helped one pattern and failed a periodic counterexample. Do not equate aggregate skips with loss. The next comparison needs time and reason at a declined admission, measured separately from command occupancy, with unchanged workload and the same maximum probe rate.

Keep slow unbounded drain, 200 Mbps ramp and slow pinned paths as independent problems. Check the first five seconds of delivery against the actual number of credited bytes, delayed receipts and verified sink progress. Retain all burst phases and the original visibility assumption. Separate both clocks when interpreting future field captures. The results here do not warrant a release or a change to the user's acceptance criteria.
