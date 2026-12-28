# ADR 0048: Jira Flagged Impediment Tracking and In Review Aging Alerts

* Status: accepted
* Date: 2026-12-23

## Context and Problem Statement

Active Jira issues harvested into `sources/jira/` and indexed in `notes/processes/moc-active-tickets.md` (or legacy `notes/processos/moc-tickets-ativos.md`) previously captured only basic metadata (`status`, `assignee`, `reporter`, `created`, `updated`). Two operational blind spots caused completed or blocked work to linger silently on the board:

1. **Invisible Impediments (`Flagged`)**: Jira Cloud exposes the `Flagged` field (`Impediment`) via a dynamic custom field ID (e.g. `customfield_10021`), which was neither discovered nor persisted in harvested frontmatter.
2. **Stale `In Review` Tickets Without MR/PR Context**: Tickets whose Merge Requests or Pull Requests had already been merged remained in `In Review` across weekends or sprints without surfacing business-day aging alerts or direct MR/PR links during daily morning/evening check-ins.

## Decision Drivers

* **Zero Extra LLM Calls**: Hygiene alerts must be 100% deterministic, derived directly from harvested Markdown frontmatter and `moc-active-tickets.md`.
* **Safe Jira Cloud Compatibility**: Discover the `Flagged` custom field dynamically via `/rest/api/3/field` with optional configuration override (`harvester.jira.flagged_field_id`) and graceful fallback when permissions are restricted.
* **Non-Disruptive Upgrade**: Version `jira_harvest_cache.json` (`__schema_version__: "2"`) to force a one-time enrichment refresh of already-cached active issues, while keeping alert parsing backward-compatible with legacy ticket notes lacking the new fields.
* **Isolated Surface**: Reuse the shared `internal/ops/daily` pipeline feeding `daneel morning`, `daneel handoff summary`, and `daneel evening` without modifying search indexing or spooler continuity code.

## Decision Outcome

### 1. Jira Configuration (`internal/config/config.go`)

* Extended `JiraConfig` with optional `flagged_field_id` and `in_review_max_business_days` (default `2` via `Config.GetInReviewMaxBusinessDays()`).

### 2. Jira Harvester Enrichment & Cache Versioning (`internal/harvester/jira.go`)

* Discovers `Flagged` field ID via `GET /rest/api/3/field` (or uses `flagged_field_id` override), falling back safely on HTTP errors or missing permissions.
* Requests both `statuscategorychangedate` and the discovered `Flagged` field in `POST /rest/api/3/search/jql`.
* Extracts, deduplicates, and deterministically sorts GitLab (`/-/merge_requests/<id>`) and GitHub (`/pull/<id>`) URLs from rendered descriptions and comments.
* Persists `flagged: true|false`, `status_changed: YYYY-MM-DD` (or `""`), and `mr_urls:` (when non-empty) in ticket YAML frontmatter.
* Annotates `notes/processes/moc-active-tickets.md` (or legacy `notes/processos/moc-tickets-ativos.md`) with `🚩` (flagged) and `⏳ <N>bd` (stale `In Review`).
* Versions `jira_harvest_cache.json` with `__schema_version__: "2"` and fingerprints each cached entry by `updated|flagged|status_changed` so flag or status transitions always refresh the note.

### 3. Deterministic Daily & Handoff Alerts (`internal/ops/daily/jira_alerts.go`, `copilot.go`, `cmd/evening.go`)

* Added `BusinessDaysBetween(from, to)` (Mon–Fri transitions only) and `ScanActiveJiraAlerts(vaultRoot, cfg, now)` scoping strictly to `## ... My Active Tickets` (or legacy `## ... Meus Tickets Ativos`) in `notes/processes/moc-active-tickets.md` (or legacy path).
* Prioritizes `Flagged` tickets first, followed by `In Review` tickets exceeding the business-day threshold (using `status_changed` with fallback to `updated`).
* Prepends formatted alerts (including Jira URL and `mr_urls`) to `MorningReport.Alerts` (serving both `daneel morning` and `daneel handoff summary`) and adds backward-compatible `jira_alerts,omitempty` to both `MorningReport` and `EveningReport`.
* Displays an objective end-of-day Jira board hygiene reminder in `daneel evening` whenever alerts are present.

## Consequences

* **Positive**: Blocked and stale `In Review` tickets surface automatically at start-of-day (`morning` / `handoff summary`) and end-of-day (`evening`) with direct links to Jira and linked MRs/PRs.
* **Positive**: Zero schema changes to SQLite/FTS5 and full backward compatibility for existing ticket notes and JSON consumers.
* **Negative**: First `daneel harvest jira` after upgrading re-downloads active tickets once due to cache schema version `2`.
