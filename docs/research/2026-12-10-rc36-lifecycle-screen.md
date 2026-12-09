# RC36 lifecycle and qualification checkpoint

Source: 34e087ebd99849eb9c5376b68b6077ae5a84a70a. Matched Stage P tags, Go 1.27.1, generated local loopback fixtures. No release promotion. Runtime identity remains RC35.

| Run | Download Mbps | Upload Mbps | Adaptive median ms | Adaptive nearest-rank P95 ms | Startup ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Baseline home | 213.78 | 227.45 | 87.556 | 130.905 | 5968 |
| Baseline provider delay | 201.32 | 226.00 | 116.97 | 167.47 | 5004 |
| Patched complete home | 216.885 | 223.285 | 82.68 | 116.17 | 5958 |
| Patched complete provider delay | 222.906 | 217.050 | 113.18 | 155.46 | 6141 |

Each transfer phase lasted 15 seconds. Patched screens included two full light-traffic cycles and passed the independent strict median/P95 and verified throughput checks for every required phase and account, with no evidence errors. Baseline trials omitted light cycles and are diagnostic only. Baseline provider-delay download had four individual account P95s above 220 ms. Single paired trials cannot establish a causal performance improvement or repeatability. Provider-delay inputs: 6 ms APPEND service, 15 ms download FETCH, 20 ms upload FETCH, home network profile; the holdout still does not reproduce the field distribution. Healthy generated DNS fixture, 8-account ceiling, authenticated local encrypted exit. The startup target remains failed, no 60-second or full repeated matrix on this patch.

Patched binary hashes (fixture only):
- provider 5e432fe8e7b417acef3a489ec3354d28df1dc1dec8be54d332ecec235e892f3f
- worker 3576942020faaeac3d793e19b97496310a2e266cdc86aadf9ed150d1564fe41f

The field client/server sampled median interactive APPEND completion was 66.6/63.0 ms; corresponding median IMAP command RTT was 6/2 ms. Tagged completion is not mailbox visibility. Grant phase elapsed field 2899 ms; baseline local 3983/2974 ms. This evidence does not establish an exact causal latency decomposition.

Lifecycle patch cancels idle maintenance on pending authenticated negotiation, prevents new idle leases during negotiation, and releases stale fences at link close. Exact local source blobs verified against committed blobs. Three repeats of the new race-enabled targeted tests passed; Stage P go vet passed. After final patch, unknown-outcome recovery and abrupt client power-loss integration tests passed (17.479 seconds total). Existing provider DELETE guard remains unchanged; automatic removal and long-term folder bound are not implemented. Full new module regression matrix remains unexecuted.

Decision: not eligible for field promotion. Numeric performance screens pass, but startup exceeds proposed 3.3 s near limit, field reproduction and complete repeatability remain missing, and folder cleanup acceptance is unresolved.
