# ITOM 2.0 rewrite — multi-agent playbook

This repo is worked by **multiple coding agents** (via bb / getbb.app): a
**Claude Code** agent and a **Codex** agent. This file is the shared contract so
they build the 2.0 rewrite in parallel without colliding. Read it, then read the
spec, before doing anything.

**Single source of truth:** `docs/ITOM-2.0-PLAN.md`. It is the architecture,
the build order, the acceptance gates, and the ownership split. Do not invent a
different design; propose changes as an edit to that file first.

## Ownership (who builds what)

From the plan's §7 split, mapped to the two agents:

| Track | Agent | Plan ref |
|---|---|---|
| Conductor — stability contract, expansion invariant, epochs | **Claude Code** (design + contract) | §4.2 |
| Compact wire + key/nonce/counter/replay invariants | Codex builds, **Claude Code owns the contract** | §4.5 |
| Multi-device admission & lease ledgers | Codex builds, **Claude Code owns ownership/epoch races** | §4.1 |
| Control-over-DNS + atomic IMAP failover | Codex builds, **Claude Code owns the failover boundary** | §4.3 |
| Passive estimators | Codex builds, Claude Code reviews | §4.7 |
| Classifier + UDP | Codex | §4.4 |
| Trace ring + encoders | Codex | §4.8 |
| Messenger / `rc*_` deletion (inventory + migration) | Codex | §3 |
| Startup parallelization | Codex | §4.9 |
| UI / theme + diagnostic visuals | **Claude Code** | §4.10 |
| Synthetic model + regression fixtures | Codex | §5 |
| Final integration critique on pinned source | **Claude Code** | §7 |

Rule: **never let both agents own the same controller or wire contract at once.**
Builder and reviewer run in **separate threads/worktrees**. One review round per
task, then stop (bb's orchestrate-coding-agents flow).

## Branch & worktree discipline

- Integration branch: **`2.0-rework`** (base for the clean engine).
- Every task runs in its **own bb worktree** on a branch
  `2.0-rework/<track>-<short-desc>` cut from `2.0-rework`.
- **Never commit to `main`, `dev`, or `dns-transport-4.2.3` directly.** The RC41
  engine on `dns-transport-4.2.3` is the shippable rollback — do not modify it;
  build the clean engine under the new `engine/` tree (see plan §2).
- Small, focused commits with conventional messages. Run the relevant tests
  before each commit. Tag checkpoint commits `[skip ci]`.
- **Push** to your own `2.0-rework/*` branch is fine. **Do not** push `main`/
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

## Coordination

- Hand off builder→reviewer through the repo: the reviewer reads the builder's
  `2.0-rework/*` branch, not a copy. Record review outcomes in the PR/branch or a
  short note under `docs/`.
- If the two agents disagree on a contract (Conductor, wire, admission), the
  **Claude Code** owner decides and records the rationale in the plan or a
  `docs/decisions/` note; escalate to the user only if it's expensive to reverse.
