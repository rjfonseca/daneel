# ADR 0043: Hybrid RAG Chunking and Pure-Go Embeddings

* Status: accepted
* Date: 2026-11-16

## Context and Problem Statement

While SQLite FTS5 (`notes_fts`) provides fast lexical matching with BM25 ranking, note-level full-text indexing has two structural limitations for Retrieval-Augmented Generation (RAG) and semantic discovery:

1. **Coarse Document Granularity**: Long notes covering multiple topics dilute BM25 term frequencies and return broad document snippets rather than the specific section that answers a query.
2. **Lexical Vocabulary Mismatch**: Pure keyword matching misses conceptually related notes when terminology differs (e.g., querying `"distributed consensus"` when a note discusses `"leader election"` and `"raft"`).

At the same time, Daneel strictly requires **Pure Go / Zero CGO** (`CGO_ENABLED=0`) portability across Linux, macOS, and Windows without requiring external ONNX Runtime shared libraries or Python sidecars.

## Decision Drivers

* **Pure Go / Zero CGO**: Maintain `CGO_ENABLED=0` static binaries using `modernc.org/sqlite` and `github.com/rostamlabs/rembed`.
* **Structural Markdown Coherence**: Split notes along Markdown heading boundaries (`#`..`####`) without breaking fenced code blocks (` ``` ` / `~~~`), enriching each chunk with hierarchical context (`title > heading_breadcrumb`).
* **Incremental & Resumable Embedding**: Preserve existing vector embeddings for unchanged sections (`content_hash`) when a note is edited, and commit embedding batches incrementally so interrupted runs resume cleanly.
* **Fast Default CLI & Graceful Fallback**: Keep `daneel search` sub-10ms by default, opt into semantic fusion via `--semantic` (or automatically in MCP `search_vault` when embeddings exist), and fall back seamlessly to `chunks_fts` / `notes_fts` when embeddings are absent or disabled.
* **Isolated `sources_index.db` Compatibility**: Replicate `chunks` and `chunks_fts` across both `vault_index.db` and `sources_index.db`, preserving `tech > meta > daily > other > sources` priority in global searches.

## Considered Options

* **Option 1: External sidecar / Python embedding service (e.g., Ollama / sentence-transformers HTTP server)**:
  * *Disadvantages*: Introduces external runtime dependencies, network/IPC overhead, and breaks Daneel's single-binary local-first guarantees.
* **Option 2: Structural Markdown Chunker + `rembed` Pure-Go Embeddings + RRF (`k = 60`) in SQLite (Chosen)**:
  * Embeds chunks locally in pure Go using `github.com/rostamlabs/rembed v0.3.0` (`sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2` by default).
  * Stores chunk text, SHA-256 `content_hash`, FTS5 index (`chunks_fts`), and little-endian `float32` L2-normalized vectors (`chunks.embedding`) directly in SQLite.

## Decision Outcome

Chosen option: **Option 2: Structural Markdown Chunker + `rembed` Pure-Go Embeddings + RRF (`k = 60`) in SQLite**.

### 1. Structural Markdown Chunker (`internal/search/chunker.go`)

* `ChunkMarkdown(relPath, title, content, maxWords, overlapWords)` splits Markdown by headings (`#`, `##`, `###`, `####`) while tracking fenced code blocks (` ``` ` and `~~~`) so `#` comments inside code are never treated as section splits.
* Sections exceeding `maxWords` (default `350`) are split on paragraph boundaries with `overlapWords` (`40`) word overlap.
* Each chunk is prefixed with `title > heading_breadcrumb` and hashed with SHA-256 (`ContentHash`).

### 2. SQLite Schema & Hash-Preserving Sync (`internal/search/engine.go`)

* Added `chunks` and `chunks_fts` (`porter unicode61`) to both `vault_index.db` and `sources_index.db`, with `idx_chunks_rel_path` and partial index `idx_chunks_pending_embed ON chunks(model) WHERE embedding IS NULL`.
* `IndexVault`, `IndexNote`, and pruning keep `chunks` and `chunks_fts` synchronized and preserve `(embedding, model, dim)` for any chunk whose `content_hash` is unchanged.

### 3. `Embedder` Interface & `RembedEmbedder` (`internal/search/embedder.go`, `embedder_rembed.go`, `internal/config/config.go`)

* Added `EmbeddingsConfig` (updated 2026-12-24 to `Enabled: true`, `Provider: "rembed"`, `Model: "intfloat/multilingual-e5-base"`, `Int8: true`, `QueryPrefix: "query: "`, `DocPrefix: "passage: "`; originally `paraphrase-multilingual-MiniLM-L12-v2` with `Int8: false`).
* `RembedEmbedder` wraps `*rembed.Embedder`, applies configured prefixes, and explicitly L2-normalizes every output vector (`normalizeL2`) so dot product equals cosine similarity.

### 4. Resumable Vector Indexing & Hybrid RRF Search (`internal/search/hybrid.go`)

* `EmbedPendingChunks` processes chunks where `embedding IS NULL OR model != embedder.Model()` in batches (default `64`), committing each batch independently for 100% resumability.
* `SearchHybrid` executes Top-50 lexical search (`chunks_fts`), Top-50 concurrent vector dot-product search (when `embedder != nil` and embeddings exist), and fuses ranks via Reciprocal Rank Fusion (`1/(60+rank_bm25) + 1/(60+rank_vec)`), deduplicating by `rel_path` and preserving `tech > meta > daily > other > sources` priority for `scope="all"`.

### 5. CLI & MCP Integration (`cmd/index.go`, `cmd/search.go`, `internal/mcp/server.go`)

* `daneel index` adds `--embed`, `--scope`, `--batch-size`, and `--embed-limit`.
* `daneel search` adds `--semantic` (default `false` for fast lexical hot path).
* MCP `search_vault` lazily initializes the `Embedder` once per server instance (only when embeddings exist in the database) and routes queries through `SearchHybrid`.

## Consequences

* **Positive**: Section-level hybrid retrieval resolves both exact technical tokens and conceptual/cross-lingual queries in pure Go with zero CGO or external services.
* **Positive**: Unchanged sections retain their embeddings across incremental note edits, avoiding redundant inference.
* **Negative**: Vector scanning performs an in-process linear scan over stored chunk blobs in the target scope, which is fast for thousands of personal/team chunks but may warrant approximate nearest-neighbor indexing if vaults grow to hundreds of thousands of chunks.

## Amendment (2026-12-24): Migration to `intfloat/multilingual-e5-base` (`int8`) & Model-Space Isolation

An empirical 100%-local retrieval benchmark on the real `second-brain` vault (`scope=tech`, 3,411 chunks, 40 queries: 20 `conceptual_pt`, 10 `cross_lingual`, 10 `exact_tech`, pure-Go `rembed v0.3.0`) replaced the initial `paraphrase-multilingual-MiniLM-L12-v2` default with `intfloat/multilingual-e5-base` (`int8: true`, `query_prefix: "query: "`, `doc_prefix: "passage: "`, 768d):

| Mode | Hit@1 | Hit@3 | Hit@5 | Hit@10 | MRR@10 | `conceptual_pt` | `cross_lingual` | `exact_tech` | p50 | p95 |
|---|---|---|---|---|---|---|---|---|---|---|
| `BM25 (full)` | 25/40 (62.5%) | 30/40 (75.0%) | 31/40 (77.5%) | 33/40 (82.5%) | **0.687** | 0.557 | 0.700 | 0.933 | 51ms | 101ms |
| `BM25 + MiniLM (full)` | 25/40 (62.5%) | **33/40 (82.5%)** | **35/40 (87.5%)** | **37/40 (92.5%)** | **0.730** | 0.595 | **0.729** | **1.000** | 65ms | 117ms |
| `BM25 + e5-small int8 (full)` | 27/40 (67.5%) | 30/40 (75.0%) | 30/40 (75.0%) | 33/40 (82.5%) | **0.722** | 0.637 | 0.613 | **1.000** | 92ms | 218ms |
| **`BM25 + e5-base int8 (full)`** | **29/40 (72.5%)** | 32/40 (80.0%) | 33/40 (82.5%) | 35/40 (87.5%) | **0.776** | **0.739** | 0.625 | **1.000** | 107ms | 231ms |

### Rationale & Other Candidates Evaluated
* **`intfloat/multilingual-e5-base` (`int8`, 768d, 1.1 GB, MIT)** delivered the highest MRR@10 (`0.776`, +0.046 vs MiniLM, +0.089 vs BM25) and Hit@1 (`72.5%`), driven by a large gain in conceptual PT-BR queries (`0.739` vs `0.595`) while keeping `VectorCache` RAM for curated scopes (5,855 chunks) at ~17.2 MB (~433.5 MB for 142k `sources` chunks).
* **`paraphrase-multilingual-MiniLM-L12-v2` (fp32, 384d, 454 MB)** remains slightly stronger on PT→EN recall for ultra-short English-only notes (`cross_lingual` `0.729` vs `0.625`).
* **`Qwen/Qwen3-Embedding-0.6B` (`int8`, 1024d, 1.2 GB)** measured ~2.55 chunks/s on laptop CPU (~22 min for 3.4k chunks, ~15.5h for `sources`) and hit OOM pressure under parallel load on 14 GB RAM.
* **`BAAI/bge-m3`** lacked `model.safetensors` / shard index on Hugging Face and failed to load in `rembed v0.3.0`.
* **`google/embeddinggemma-300m`** returned HTTP 401 (gated without `HF_TOKEN`).

### Guardrails Added Alongside Migration
* **Model-space isolation**: `dbHasEmbeddings`, `queryChunksVector`, and `VectorCache` filter by `model = ?` in addition to `dim = ?` (backed by `idx_chunks_model_scope_dim`), so incremental migrations never mix incompatible vector spaces.
* **Explicit prefix overrides**: `applyEmbeddingsYAML` uses `*string` for `query_prefix` and `doc_prefix`, clearing stale default prefixes automatically when switching models without specifying prefixes.
