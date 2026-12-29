---
status: Accepted
date: 2026-12-29
decision-makers: [Daneel Maintainers]
---

# ADR 0049: Dedicated Vault Git Sync, Configured Workspace Resolution, and Canonical CLI Surface

## Context and Problem Statement

Three operational defects surfaced during day-to-day CLI and background-routine usage:

1. **Missing `daneel sync` command and alias collision:** The `sync` command name was bound as a Cobra alias of `daneel tidy`, preventing scheduled end-of-day Git synchronization routines (`daneel sync --message ...`) from working. Meanwhile, a standalone `daneel sync` implementation and scoped `autoSyncVault` helper existed only on an unmerged branch.
2. **Dream Cycle ignoring `workspace.work_dir`:** `internal/dream/engine.go` initialized the workspace scanner with an empty root (`workspace.NewScanner("", e.vaultRoot)`), causing fallback to hardcoded `~/Work` even when `.daneel.yaml` configured a different `workspace.work_dir` (e.g., `~/Projects`). Hourly Dream Cycles subsequently overwrote the workspace MOC and metrics dashboard with `0 repositories on disk`. In addition, `GenerateMOCContent` hardcoded `~/Work` in generated Markdown headers.
3. **Ambiguous Cobra CLI aliases:** Twenty-two commands exposed overlapping aliases (such as `consolidate`, `sync`, `clean`, `lint`, `report`, `metrics`), inflating the CLI surface and masking real command names or missing subcommands.

## Decision Drivers

- Maintain a single, unambiguous canonical command name per CLI capability (friendly to both humans and LLM agents).
- Ensure private vault Git synchronization strictly excludes the `public/` submodule by default.
- Respect `workspace.work_dir` consistently across `workspace`, `tidy`, and automated Dream Cycles.
- Keep `sync` routine disabled by default so existing installations opt in explicitly.

## Considered Options

1. Keep Cobra aliases and only remove `sync` from `tidy`.
2. Add dedicated `daneel sync`, wire `cfg.GetWorkDir()` into the Dream Cycle and MOC labels, and remove all Cobra CLI aliases across `cmd/`.

## Decision Outcome

Chosen option: **Option 2**.

- **Dedicated `daneel sync` command:** Introduce `cmd/sync.go` and `internal/git/vault_sync.go` to stage, commit, and optionally push private vault changes while always excluding `public/` (`:!public`). Wire opt-out `--sync` flags (default `true`) on vault-modifying commands (`audit`, `clone`, `dossier`, `evening`, `harvest`, `ingest`, `morning`, `tidy`, `workspace`) using canonical i18n directory helpers and English commit messages. Register a `sync` default routine in `DefaultRoutinesConfig()` with `Enabled: false`.
- **Canonical CLI surface (zero aliases):** Remove all Cobra `Aliases` declarations across `cmd/` and omit the aliases section from `llmUsageTemplate`. Guard this invariant with `TestCommandsHaveNoAliases`. Internal agent-name matching inside `hook_install.go` remains unchanged.
- **Workspace root resolution:** Pass `cfg.GetWorkDir()` from `internal/dream/engine.go` into `workspace.NewScanner`, format `displayWorkRoot()` in `GenerateMOCContent` using `~/` relative to `os.UserHomeDir()`, and remove hardcoded `~/Work` banners in `cmd/workspace.go`, `cmd/tidy.go`, and `cmd/projects.go`.

## Consequences

### Positive

- `daneel sync -m "..."` works reliably for both interactive runs and scheduled routines without colliding with `tidy`.
- Dream Cycles and `daneel tidy` accurately catalog configured workspaces (e.g., `~/Projects`) and stop overwriting MOCs with zero counts.
- `daneel --help` and subcommand invocations expose a clean, collision-free canonical command set enforced by automated tests.

### Negative

- Callers previously relying on removed aliases (such as `ws`, `find`, `rem`, or `stats`) must invoke canonical command names (`workspace`, `search`, `dream`, `telemetry`).
