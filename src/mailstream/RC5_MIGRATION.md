# ITOM v1.6.0 RC5 migration checkpoint

This checkpoint is deliberately **not a field candidate**. It descends from
48aabd5d5ea752dac9417a85866c9ccf4ca954ec (RC4 plus RC5 routing changes).
The prior RC4 field branch and the RC7 main baseline are untouched.

## Integrated
- Server config generates four-character Base62 IDs with the v160 identity
  allocator and rejects invalid, duplicate and retired IDs.
- Android profile validation, editor, demo and admin authorization use the
  same four-character ASCII alphabet. Legacy eight-digit IDs are rejected.
- Updated known fixtures and added a server config regression.
- The RC4 pre-carrier checkpoint's routing and snackbar changes remain intact.

## Blocking the field branch
- Replace ITM3 routing and 128-bit session IDs with authenticated 32-bit
  per-user session discovery, using the v160 session and record contracts.
- Replace the actual IMAP carrier with DU/DD/CU/CD session-owned 16-character
  folder names, hard 256/512 message caps, independent rotation and durable
  reservations. Do not hash/truncate an old identity to manufacture a user ID.
- Make registry ownership and verified cleanup mandatory on the live
  APPEND/receipt/retirement paths. Never refund uncertain provider mutations.
- Route simultaneous same-user devices independently without replacing a
  currently authenticated device. Ensure shared-account scheduling and
  admission accounting remain correct.
- Adopt the compact authenticated record codec, preserve independent stream
  queues and selective gap repair, remove obsolete code rather than maintain
  dual compatibility paths.
- Consolidate the directional controller, retain RC23 cellular recovery,
  reverse reservation, fairness and emergency one-account behavior.
- Add production-path integration tests (the RC5 workflow names are required
  test entry points, not tests that already exist).
- Run local qualification against the actual direct and encrypted topology.
  Only then update version strings, seal RC5_SOURCE_TREE with HEAD:src,
  and create the field branch. The workflow blocks artifact packaging until
  both native validation and simulated performance pass.

The repository connector does not run Go or Gradle. No local full build or
qualification was performed for this checkpoint. Do not use it for field
testing. Old profiles require replacement; no backwards compatibility is
promised.
