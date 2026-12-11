# CLAUDE.md

This repo is worked by multiple coding agents. **Read `AGENTS.md` first** — it is
the shared multi-agent playbook for the ITOM 2.0 rewrite — then
`docs/ITOM-2.0-PLAN.md`, which is the single source of truth for the
architecture, build order, acceptance gates and ownership split.

Non-negotiables (full detail in `AGENTS.md`):
- Work in your own `2.0-rework/<track>` worktree branch; never commit to `main`,
  `dev`, or `dns-transport-4.2.3` (the RC41 rollback engine) directly.
- Build the clean engine under the new `engine/` tree; reuse the proven cores
  (go-imap, Noise, multidns Rev4, exit relay), don't rewrite them.
- Go + Kotlin only — **no Rust**. Keep the reclamation safety contract intact.
- Push your own branch if you like; no PRs, no merges, no `main`/`dev` pushes
  unless the user asks. Checkpoint commits use `[skip ci]`.
- Gate each phase on the RC12/19/41 regression fixtures + the hostile-network
  model before any field build.
