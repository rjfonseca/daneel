# ADR 0047: RowID-Indexed FTS5 Schema v2, Fast Incremental Defaults, and Background Embedding Convergence

* Status: accepted
* Date: 2026-12-23

## Context and Problem Statement

Running Daneel against large knowledge vaults (~15,000+ markdown files and a ~1.3 GB `sources_index.db` containing ~135,000 chunks) surfaced two severe indexing bottlenecks and an ergonomics mismatch:

1. **`O(N×M)` FTS5 Delete Scans During Incremental Indexing**:
   Both `notes_fts.rel_path` and `chunks_fts.rel_path` were declared as `UNINDEXED` virtual table columns in schema v1. Every `DELETE FROM notes_fts WHERE rel_path = ?` and `DELETE FROM chunks_fts WHERE rel_path = ?` performed a full virtual-table scan—even unconditionally for brand-new notes that did not exist in the index yet. Indexing a few thousand new or updated notes against 135k chunks scanned hundreds of millions of FTS5 rows.
2. **Foreground Global Embedding Backfill & Forced Directory Reindexing**:
   `daneel index` implicitly enabled batch vector embedding whenever `embeddings.enabled: true` (the default configuration), even when invoked on a single note without `--embed`. Running `daneel index daily/2026-12-23.md` therefore drained the entire global pending chunk backlog across `vault_index.db` and `sources_index.db`. Additionally, `daneel index <dir>` hardcoded `force = true`, and `harvest` / `ingest` re-walked all configured directories instead of only the affected scope.

## Decision Drivers

* **`O(N log M)` Indexing & Zero Duplicate Chunk Text**: Eliminate full FTS5 table scans on updates/deletes and avoid storing chunk text twice on disk.
* **Safe, Zero-Loss Automatic Migration**: Upgrade existing v1 SQLite caches in place while preserving 100% of stored vector embeddings and BM25/hybrid search results.
* **Sub-Second Lexical Foreground CLI**: Keep `daneel index`, `daneel harvest`, and `daneel ingest` strictly incremental and lexical by default; require explicit `--force` for full reindexing and explicit `--embed` for immediate embedding generation.
* **Balanced Semantic Coverage Across All Scopes**: Avoid permanent rank imbalance in Hybrid RRF (`SearchHybrid`) by converging pending vector embeddings automatically in the background across all configured scopes (curated vault prioritized before `sources_index.db`).

## Decision Outcome

### 1. FTS5 Schema v2 (`internal/search/engine.go`)

* **`chunks_fts` as External-Content FTS5**: Migrated to `content='chunks', content_rowid='id'` maintained by SQLite triggers:
  * `chunks_ai` (`AFTER INSERT ON chunks`)
  * `chunks_ad` (`AFTER DELETE ON chunks`)
  * `chunks_au` (`AFTER UPDATE OF rel_path, chunk_idx, scope, heading, content ON chunks`) — column-scoped so embedding updates (`UPDATE chunks SET embedding = ...`) never touch FTS5.
* **`notes_fts` RowID Alignment**: Kept `notes_fts` contentful (since `notes_meta` does not store note bodies), aligned `notes_fts.rowid = notes_meta.rowid` via `INSERT ... ON CONFLICT DO UPDATE ... RETURNING rowid`, and replaced `WHERE rel_path = ?` deletes with `DELETE FROM notes_fts WHERE rowid = ?`.
* **Skip Deletes for Brand-New Notes**: `writeBatchToDB`, `IndexNote`, and `syncNoteChunksTx` skip all `SELECT`/`DELETE` cleanup statements when a note does not already exist in `notes_meta`.
* **Idempotent Migration (`index_metadata.fts_schema_version = '2'`)**: Existing v1 databases automatically realign `notes_fts.rowid` via a deduplicated temporary table and rebuild external-content `chunks_fts` directly from `chunks` in a single transaction, preserving all stored embeddings without re-reading markdown files from disk.

### 2. Fast Incremental Defaults & Scoped `--embed` (`cmd/index.go`, `cmd/harvest.go`, `cmd/ingest.go`, `cmd/serve.go`)

* **`daneel index` is strictly incremental and lexical by default**:
  * `daneel index <dir>` now respects `--force` (default `false`).
  * `daneel index` (vault, directory, or file) never computes vector embeddings unless `--embed` is explicitly passed.
  * When `--embed` is combined with a path argument, `EmbedPendingChunksForPath` restricts embedding generation strictly to that file or directory prefix.
* **`cmd/search.go` retains query-time semantic search precedence** (`embeddings.enabled` / `--semantic`) since embedding a single query string does not scan or backfill vault chunks.
* **Scoped Post-Command Indexing**:
  * `cmd/harvest.go` scopes post-harvest incremental indexing to `[]string{"sources"}`.
  * `cmd/ingest.go` (meeting notes mode) indexes archived meeting files via `IndexNote` and incrementally prunes `[]string{"inbox"}` when originals are removed.
  * `cmd/serve.go` passes configured indexed directories and reports `(indexed, updated)` counts accurately.

### 3. Background Embedding Convergence (`internal/config/config.go`, `internal/search/hybrid.go`, `cmd/routine.go`)

* Added optional `embeddings.scopes` (`[]string`, default `["all"]`) to `EmbeddingsConfig`.
* Updated `EmbedPendingChunksWithOptions` to always process `vault_index.db` (curated notes) before `sources_index.db`, ensuring curated notes converge immediately even during large `sources/` backlogs.
* Added a default `embed` routine in `DefaultRoutinesConfig()` (and `routine exec embed` builtin fallback) running `daneel index --embed --embed-limit 500` every 30 minutes (`*/30 * * * *`) via the existing systemd routine scheduler.

## Consequences

* **Positive**: Incremental indexing scales as `O(N log M)` instead of `O(N×M)`, eliminates duplicate chunk text storage in `chunks_fts`, and keeps foreground CLI commands fast.
* **Positive**: Hybrid RRF search stays balanced across all scopes (including `sources/`) via bounded, resumable background convergence that prioritizes curated knowledge first.
* **Negative**: Existing large v1 databases incur a one-time rebuild of `chunks_fts` on first open after upgrading (pure SQLite sequential scan, preserving all embeddings).
