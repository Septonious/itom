# Short phases and missing pinned measurements

[Development decision](queue-horizon.md) · [Native repeats](queue-repeats.md) · [Go experiment](studies/reader/pinned_coverage_test.go)

Both fast local repeats on 4484815c returned all recorded probes yet failed two light-phase observations each. The first run recorded 286 pinned requests in the capture and 103 skipped pinned opportunities. The second recorded 284 requests and 112 skips. No path failure or dropped record appeared. These are capture totals. Skips have no per-attempt timestamp here, so no single refusal reason can be attributed. The affected windows lasted 3.770 and 3.027 seconds in the first run, 3.883 and 3.490 seconds in the repeat.

The [actual scheduler](../../src/core/tunnel/path_probe_scheduler.go) alternates adaptive and pinned turns. With eight active accounts, a particular account normally gets a primary opportunity every two seconds. A refused offer can be offered again on the next pinned turn, 250 ms later. Thus a three-second phase can contain only one primary opportunity on a given account. If it and its retry are refused, the phase can lack any RTT for that account. The reason could be ordinary publisher work, a prior outstanding probe, a grant change or another admission check. This arithmetic cannot distinguish them.

## Experiment

The control uses ideal 250 ms pinned ticks, a fixed eight-line grant and instantaneous success at every unblocked admission. For 3, 3.5, 3.75 and 4 second windows, try all eight starting phases and every single-account refusal interval starting between eight ticks before the window and its last tick. The zero-length case is the healthy control. A miss is a window with at least one uncovered account. Offered and accepted are totals within the window, including any re-offer from the preceding window. The numbers are an exhaustive grid of constructed events, not estimated field probabilities.

The 250 ms row runs the production pinnedSweep. The 0 ms comparison omits the second opportunity. The 500 ms comparison moves the single re-offer to the second later turn. No mode retries a submitted packet. Each checks the existing maximum of two admissions per tick and no more successful submissions than primary slots since initialization. The alternatives run offline only. Normal admission checks, queue reservations and diagnostics have not changed.

~~~sh
tmp=$(mktemp -d)
printf '{"Replace":{"%s/src/core/tunnel/pinned_coverage_test.go":"%s/docs/stage2/studies/reader/pinned_coverage_test.go"}}\n' "$PWD" "$PWD" > "$tmp/pinned.json"
(cd src/core && GOWORK=off go test -mod=readonly -count=1 -overlay "$tmp/pinned.json" -run '^(TestShortPhaseAdmissionStudy|TestRC7CoverBusyPublisherWithoutReplacingNextSample|TestRC7ProbePeakAndLongRunBound)$' -v ./tunnel)
~~~

| Phase ms | Refusal ms | Retry ms | Cases | Missing coverage | Offered | Accepted |
|---:|---:|---:|---:|---:|---:|---:|
| 3000 | 0 | 0 | 1280 | 0 | 15360 | 15360 |
| 3000 | 0 | 250 | 1280 | 0 | 15360 | 15360 |
| 3000 | 0 | 500 | 1280 | 0 | 15360 | 15360 |
| 3000 | 250 | 0 | 1280 | 32 | 15360 | 15264 |
| 3000 | 250 | 250 | 1280 | 0 | 15456 | 15360 |
| 3000 | 250 | 500 | 1280 | 0 | 15456 | 15360 |
| 3000 | 500 | 0 | 1280 | 64 | 15360 | 15168 |
| 3000 | 500 | 250 | 1280 | 32 | 15552 | 15264 |
| 3000 | 500 | 500 | 1280 | 0 | 15552 | 15360 |
| 3000 | 750 | 0 | 1280 | 96 | 15360 | 15072 |
| 3000 | 750 | 250 | 1280 | 64 | 15648 | 15168 |
| 3000 | 750 | 500 | 1280 | 32 | 15648 | 15264 |
| 3000 | 1000 | 0 | 1280 | 128 | 15360 | 14976 |
| 3000 | 1000 | 250 | 1280 | 96 | 15744 | 15072 |
| 3000 | 1000 | 500 | 1280 | 64 | 15744 | 15168 |
| 3000 | 2000 | 0 | 1280 | 256 | 15360 | 14592 |
| 3000 | 2000 | 250 | 1280 | 224 | 16128 | 14688 |
| 3000 | 2000 | 500 | 1280 | 192 | 16120 | 14776 |
| 3500 | 0 | 0 | 1408 | 0 | 19712 | 19712 |
| 3500 | 0 | 250 | 1408 | 0 | 19712 | 19712 |
| 3500 | 0 | 500 | 1408 | 0 | 19712 | 19712 |
| 3500 | 250 | 0 | 1408 | 16 | 19712 | 19600 |
| 3500 | 250 | 250 | 1408 | 0 | 19824 | 19712 |
| 3500 | 250 | 500 | 1408 | 0 | 19824 | 19712 |
| 3500 | 500 | 0 | 1408 | 32 | 19712 | 19488 |
| 3500 | 500 | 250 | 1408 | 16 | 19936 | 19600 |
| 3500 | 500 | 500 | 1408 | 0 | 19936 | 19712 |
| 3500 | 750 | 0 | 1408 | 48 | 19712 | 19376 |
| 3500 | 750 | 250 | 1408 | 32 | 20048 | 19488 |
| 3500 | 750 | 500 | 1408 | 16 | 20048 | 19600 |
| 3500 | 1000 | 0 | 1408 | 64 | 19712 | 19264 |
| 3500 | 1000 | 250 | 1408 | 48 | 20160 | 19376 |
| 3500 | 1000 | 500 | 1408 | 32 | 20160 | 19488 |
| 3500 | 2000 | 0 | 1408 | 128 | 19712 | 18816 |
| 3500 | 2000 | 250 | 1408 | 112 | 20608 | 18928 |
| 3500 | 2000 | 500 | 1408 | 96 | 20600 | 19032 |
| 3750 | 0 | 0 | 1472 | 0 | 22080 | 22080 |
| 3750 | 0 | 250 | 1472 | 0 | 22080 | 22080 |
| 3750 | 0 | 500 | 1472 | 0 | 22080 | 22080 |
| 3750 | 250 | 0 | 1472 | 8 | 22080 | 21960 |
| 3750 | 250 | 250 | 1472 | 0 | 22200 | 22080 |
| 3750 | 250 | 500 | 1472 | 0 | 22200 | 22080 |
| 3750 | 500 | 0 | 1472 | 16 | 22080 | 21840 |
| 3750 | 500 | 250 | 1472 | 8 | 22320 | 21960 |
| 3750 | 500 | 500 | 1472 | 0 | 22320 | 22080 |
| 3750 | 750 | 0 | 1472 | 24 | 22080 | 21720 |
| 3750 | 750 | 250 | 1472 | 16 | 22440 | 21840 |
| 3750 | 750 | 500 | 1472 | 8 | 22440 | 21960 |
| 3750 | 1000 | 0 | 1472 | 32 | 22080 | 21600 |
| 3750 | 1000 | 250 | 1472 | 24 | 22560 | 21720 |
| 3750 | 1000 | 500 | 1472 | 16 | 22560 | 21840 |
| 3750 | 2000 | 0 | 1472 | 64 | 22080 | 21120 |
| 3750 | 2000 | 250 | 1472 | 56 | 23040 | 21240 |
| 3750 | 2000 | 500 | 1472 | 48 | 23032 | 21352 |
| 4000 | 0 | 0 | 1536 | 0 | 24576 | 24576 |
| 4000 | 0 | 250 | 1536 | 0 | 24576 | 24576 |
| 4000 | 0 | 500 | 1536 | 0 | 24576 | 24576 |
| 4000 | 250 | 0 | 1536 | 0 | 24576 | 24448 |
| 4000 | 250 | 250 | 1536 | 0 | 24704 | 24576 |
| 4000 | 250 | 500 | 1536 | 0 | 24704 | 24576 |
| 4000 | 500 | 0 | 1536 | 0 | 24576 | 24320 |
| 4000 | 500 | 250 | 1536 | 0 | 24832 | 24448 |
| 4000 | 500 | 500 | 1536 | 0 | 24832 | 24576 |
| 4000 | 750 | 0 | 1536 | 0 | 24576 | 24192 |
| 4000 | 750 | 250 | 1536 | 0 | 24960 | 24320 |
| 4000 | 750 | 500 | 1536 | 0 | 24960 | 24448 |
| 4000 | 1000 | 0 | 1536 | 0 | 24576 | 24064 |
| 4000 | 1000 | 250 | 1536 | 0 | 25088 | 24192 |
| 4000 | 1000 | 500 | 1536 | 0 | 25088 | 24320 |
| 4000 | 2000 | 0 | 1536 | 0 | 24576 | 23552 |
| 4000 | 2000 | 250 | 1536 | 0 | 25600 | 23680 |
| 4000 | 2000 | 500 | 1536 | 0 | 25592 | 23800 |

## Why the live schedule stayed unchanged

With one 500 ms refusal interval, ordinary admission misses coverage in 32 of the 1,280 three-second arrangements. Omitting the re-offer misses 64. Delaying the one re-offer to 500 ms misses zero in this grid. A second test rejects every even slot for account a. That periodic case misses at 500 ms and succeeds at 250 ms. The two comparisons go in opposite directions. A single fixed delay cannot be justified from aggregate skip counts. The production scheduler and the rule that missing evidence vetoes qualification remain unchanged.
