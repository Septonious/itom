# ITOM 2.0 development

ChatGPT through Codex owns the entire rewrite, including design, Go, Kotlin,
UI, testing, review and release preparation. Read [the development plan](docs/ITOM-2.0-PLAN.md)
before changing a contract. Keep a single writer for each contract and
review the pinned result in a separate context. Record the test evidence
and open field gates with each handoff. See §7 for review responsibilities.

## Branch & worktree discipline

- Integration branch: **`2.0-rework`** (base for the clean engine).
- Every task runs in its **own worktree** on a branch
  `work-2.0-<track>-<short-desc>` cut from `2.0-rework`.
- **Never commit to `main`, `dev`, or `dns-transport-4.2.3` directly.** The RC41
  engine on `dns-transport-4.2.3` is the shippable rollback — do not modify it;
  build the clean engine under the new `engine/` tree (see plan §2).
- Small, focused commits with conventional messages. Run the relevant tests
  before each commit. Tag checkpoint commits `[skip ci]`.
- **Push** to your own `work-2.0-*` branch is fine. **Do not** push `main`/
  `dev`, **do not** open pull requests, and **do not** merge, unless the user
  asks. Merges to `2.0-rework` are the user's call (or a reviewer sign-off the
  user approves).

## Build order (gate each before the next)

Phase 0 harness + fixtures + energy baseline → 1 engine core (session /
conductor / carrier / crypto / compact wire / passive estimate) → 2 classifier +
UDP → 3 control-over-DNS + folder lifecycle → 4 multi-device admission → 5
startup + diagnostics → 6 UI. Each phase must pass the **RC12 / RC19 / RC41
regression fixtures** and the **hostile-network model** (plan §5) before any
field build. A green synthetic run is *not* qualification until a matched field
capture agrees.

## Hard guardrails (do not violate without the user's say-so)

- **Language:** Go engine + Kotlin app, one JNI boundary. **No Rust**, not even an
  isolated unit. (Plan §8.)
- **Safety contracts are not minimization targets:** the reclamation /
  verified-before-reuse contract (`src/mailstream/REWRITE.md`) and no automatic
  folder DELETE stay intact. (Plan §4.6.)
- **Reuse, don't rewrite** the proven cores (go-imap, Noise, multidns Rev4, exit
  relay) behind clean interfaces. (Plan §3.)
- **Flag-day wire is allowed** (matched ≤5-user/≤20-device fleet); a stale client
  must fail closed, never silently misparse.
- Keep diagnostics **off = zero overhead**; estimators generate **zero** extra
  network traffic.
