# ADR 0049: English-First Vault Conventions and Legacy Portuguese Fallbacks

* Status: accepted
* Date: 2026-12-24

## Context and Problem Statement

Daneel is an English-first open-source project (`AGENTS.md` §2.2), yet several core generators, default vault layouts, taxonomy IDs, code comments, and tests retained Portuguese strings from the project's early bootstrap phase (for example, `internal/dream/metacognition.go`, `internal/dream/engine.go`, `internal/ops/daily/copilot.go`, `internal/config/config.go`, `web/src/lib/*.ts`, and hardcoded paths such as `notes/pessoas`, `notes/sistemas`, `notes/sinteses`, `sources/reunioes`, `meta/guias/agente-evolucao.md`, `meta/guias/aprendizados-agente.md`, `meta/dashboard-metricas.md`, and `tempo-A_Estrategico`).

Simply renaming every path and key outright would break existing vaults that already store notes, logs, and daily telemetry under those legacy Portuguese names. Conversely, keeping Portuguese defaults violates the open-source English-first invariant and forces `//nolint:misspell` suppressions across production code.

## Decision Drivers

* **English-First Open-Source Invariant**: Every generated note, dashboard, evolution log, MOC, default OKF category, code comment, and test fixture must default to clear English.
* **Transparent Backward Compatibility**: Existing Portuguese vaults must continue to read, index, update, and reconcile without losing data or creating duplicate English/Portuguese folders or files.
* **Single Source of Truth**: Path and taxonomy alias resolution must live in one centralized package (`internal/config/paths.go`) rather than ad-hoc fallbacks scattered across subsystems.
* **Stable Wire Contracts**: Protobuf wire definitions (`api/v1/graph.proto`, generated `.pb.go`, and `graph_pb.ts`) and existing ConnectRPC/JSON field names (e.g., `cargo`, `relacao`, `tempo_a_estrategico`) remain unchanged to avoid breaking downstream clients.
* **Bilingual Content Parsing**: Matchers that inspect user-authored vault content (meeting notes, daily logs, agent transcripts, eval questions, and guard rules) continue accepting both English and Portuguese inputs.

## Decision Outcome

### 1. Centralized Vault Path & Taxonomy Alias Resolver (`internal/config/paths.go`)

Introduce `internal/config/paths.go` with deterministic canonical-first resolution:

* `ResolveExistingOrCanonical(vaultRoot, canonicalRel, legacyRels...)` returns the canonical English relative path if it exists on disk; otherwise the first existing legacy Portuguese path; otherwise the canonical English path (for new vaults).
* `ResolveExistingDirs(vaultRoot, canonicalRel, legacyRels...)` returns all existing absolute directories in priority order (canonical first, then legacy), deduplicated.
* Typed resolvers cover all standard directories and files:
  * `PeopleDir` / `AllPeopleDirs` / `IsPeoplePath` / `IsPeopleMOC` (`notes/people` ← `notes/pessoas`, `meta/pessoas`)
  * `SystemsDir` / `SystemsMOCPath` (`notes/systems` ← `notes/sistemas`)
  * `SynthesesDir` (`notes/syntheses` ← `notes/sinteses`)
  * `ProcessesDir` / `ActiveTicketsMOCPath` (`notes/processes` ← `notes/processos`)
  * `OrganizationDir` / `WorkspaceMOCPath` (`notes/organization` ← `notes/organizacao`)
  * `CareerDir` / `EvaluationsDir` / `WeeklySummaryPath` (`notes/career` ← `notes/carreira`, `meta/carreira`)
  * `MeetingsDir` / `AllMeetingsDirs` (`sources/meetings` ← `sources/reunioes`)
  * `GuidesDir` / `EvolutionLogPath` / `LearningsGuidePath` (`meta/guides` ← `meta/guias`)
  * `MetricsDashboardPath` (`meta/metrics-dashboard.md` ← `meta/dashboard-metricas.md`)
  * `MasterMOCPath` (`notes/moc-master-index.md` ← `notes/moc-indice-geral.md`)
* Archetype helpers (`ArchetypeAliases`, `LookupArchetypeHours`, `LookupArchetypeMetric`) map canonical English IDs and frontmatter keys (`time-A_Strategic`, `time-B_LocalImpact`, `time-C_GlueWork`, `time-D_LowImpact`, `time-E_Overhead`) bidirectionally with legacy Portuguese keys (`tempo-A_Estrategico`, `tempo-B_ImpactoLocal`, etc.) and short codes (`A`–`E`).

### 2. Canonical English Defaults (`internal/config/config.go`)

* `DefaultCategories()` uses English category IDs (`architecture`, `data`, `engineering`, `tools`, `go`, `ai`, `infra`, `languages`, `observability`, `organization`, `people`, `career`, `processes`, `security`, `systems`).
* `DefaultTaxonomyArchetypes()` uses `A_Strategic`, `B_LocalImpact`, `C_GlueWork`, and `E_Overhead` while retaining bilingual keywords.
* `DefaultRadarItems()` uses English item names (`Agent Platform`, `Technical Debt & Friction`) while retaining bilingual keywords.

### 3. English-First Templates, Comments, and Tests

* Dream Cycle (`internal/dream/`), Copilot (`internal/ops/daily/`), Jira Harvester (`internal/harvester/jira.go`), Meetings Processor (`internal/ops/meetings/`), Repository Cloner (`internal/ops/clone/`), Dossier Compiler (`internal/ops/dossier/`), Auditor (`internal/auditor/`), TUI (`internal/tui/`), MCP server descriptions (`internal/mcp/server.go`), and CLI scaffolding (`cmd/init.go`) emit English Markdown by default while reading/updating existing legacy Portuguese structures in place.
* Frontend sector colors (`web/src/components/galaxy/GalaxyController.tsx`) map both canonical English sector keys and legacy Portuguese aliases; JSDoc comments, inline comments, and test suites under `web/` and Go packages are written in English.
* Existing historical ADRs (`0001`–`0046`) remain unchanged as historical records; active documentation and ADR 0048 reflect the canonical English paths.

## Consequences

* **Positive**: Fresh vaults and all Daneel-generated outputs are 100% English, aligning with `AGENTS.md` §2.2 and eliminating most `misspell` suppressions.
* **Positive**: Existing Portuguese vaults continue operating without forced migration or duplicate files; users can migrate folders incrementally whenever convenient.
* **Positive**: Zero wire-breaking changes to `api/v1/graph.proto` or ConnectRPC clients.
* **Negative**: Small maintenance footprint in `internal/config/paths.go` and bilingual parser regexes until legacy Portuguese vault support is formally deprecated in a future major release.
