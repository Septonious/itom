# RC11 idle qualification checkpoint — 2026-11-29

Base: e15d369fe251ce27e784234274b40a2b17bc8b77 (1.6.0 RC10 field).
Status: diagnostics only; no transport change and no field build.

## Field capture

One client session, eight allocated accounts, 32 active lines. Runtime sampled ingress-session-echo RTT every approximately two seconds. Excluding the first six seconds leaves 40 observations. Raw individual probe distributions were not provided.

| Window | n | Mean ms | P95 ms |
|---|---:|---:|---:|
| First | 13 | 155.00 | 179.00 |
| Second | 13 | 163.62 | 176.80 |
| Third | 14 | 167.50 | 205.45 |
| Overall | 40 | 162.18 | 188.75 |

Steady-state min/max 134/210 ms. Startup 3.071 s.
Reader NOOP rates from cumulative counter deltas: client 1433.15/s; server 2924.84/s. FETCH rates 6.11/s and 5.39/s.
CONTROL APPEND tag wait means client 54.19 ms, server 52.28 ms; CONTROL FETCH means 14.81 ms and 10.16 ms.
These aggregated operation timings are not a causal critical-path decomposition. Do not assume tagged APPEND confirmation is necessarily required before peer visibility.

## Source inspection

compact_async_read.go schedules the next attempt two milliseconds after empty reads. Missing peer folders and unsuccessful SELECT/STATUS operations also merit examination. The high command rate is measured, but causation for RTT remains unverified.

## Qualification

Offline gate was tested locally on the paired captures: rejects at 100 ms (exit 1), accepts a relaxed 210 ms control (exit 0), rejects swapped inputs (exit 2), produces identical JSON on repeated input. The three windows are not three independent runs. No throughput claim can be made from these captures.

The actual source checkout and Go qualification were blocked by DNS failure in the working environment and a disconnected remote terminal. Do not accept this checkpoint as RC11, publish binaries, or change the field branch. Preserve RC10 startup behavior. Require raw probe distributions and three independent runs before accepting any transport change; compare idle, light load, sustained upload/download and throughput with the same baseline and fixture.