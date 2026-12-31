//nolint:revive // package comment not required
package search

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSearchEngine(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)

	note1 := filepath.Join(notesDir, "redis.md")
	content1 := `---
type: tecnologia
description: Guia de arquitetura e cache com Redis.
tags:
  - database
---
# Redis In-Memory Cache

Redis é um banco de dados em memória chave-valor de altíssimo desempenho.
`
	_ = os.WriteFile(note1, []byte(content1), 0600)

	dbPath := filepath.Join(tempDir, "cache.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer engine.Close() //nolint:errcheck,gosec // fully read or safe to ignore

	indexed, updated, err := engine.IndexVault(ctx, []string{"notes"}, true)
	if err != nil {
		t.Fatalf("IndexVault failed: %v", err)
	}
	if indexed != 1 || updated != 0 {
		t.Errorf("expected 1 indexed note, got indexed=%d, updated=%d", indexed, updated)
	}

	results, err := engine.Search(ctx, "Redis", "all", 10)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 search result, got %d", len(results))
	}
	if results[0].Title != "Redis In-Memory Cache" {
		t.Errorf("expected title 'Redis In-Memory Cache', got '%s'", results[0].Title)
	}
}

func TestSearchEngine_NilIndexedDirs_AndScopedPruning(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	sourcesDir := filepath.Join(tempDir, "sources")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.MkdirAll(sourcesDir, 0750)

	note1 := filepath.Join(notesDir, "note1.md")
	note2 := filepath.Join(sourcesDir, "note2.md")
	_ = os.WriteFile(note1, []byte("# Note 1\nAlpha content in notes.\n"), 0600)
	_ = os.WriteFile(note2, []byte("# Note 2\nBeta content in sources.\n"), 0600)

	dbPath := filepath.Join(tempDir, "cache.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer engine.Close() //nolint:errcheck,gosec

	// 1. Index entire vault passing nil indexedDirs
	indexed, updated, err := engine.IndexVault(ctx, nil, true)
	if err != nil {
		t.Fatalf("IndexVault with nil failed: %v", err)
	}
	if indexed != 2 {
		t.Errorf("expected 2 indexed notes, got %d (updated: %d)", indexed, updated)
	}

	// 2. Scoped index of only "notes" directory should NOT prune note2 in "sources"
	_, _, err = engine.IndexVault(ctx, []string{"notes"}, false)
	if err != nil {
		t.Fatalf("IndexVault notes failed: %v", err)
	}

	resBeta, err := engine.Search(ctx, "Beta", "all", 10)
	if err != nil || len(resBeta) != 1 {
		t.Fatalf("expected note2 to survive scoped indexing, got %d results, err: %v", len(resBeta), err)
	}

	// 3. Delete note1 in "notes", run scoped index on "notes": note1 should be pruned, note2 preserved
	_ = os.Remove(note1)
	_, _, err = engine.IndexVault(ctx, []string{"notes"}, false)
	if err != nil {
		t.Fatalf("IndexVault notes after delete failed: %v", err)
	}

	resAlpha, err := engine.Search(ctx, "Alpha", "all", 10)
	if err != nil || len(resAlpha) != 0 {
		t.Errorf("expected note1 to be pruned, got %d results", len(resAlpha))
	}

	resBetaAfter, err := engine.Search(ctx, "Beta", "all", 10)
	if err != nil || len(resBetaAfter) != 1 {
		t.Errorf("expected note2 to remain intact, got %d results", len(resBetaAfter))
	}
}

func TestIndexVault_MissingVaultRoot_SafetyGuard(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	// 1. Setup valid vault with 1 note
	vaultDir := filepath.Join(tempDir, "vault")
	notesDir := filepath.Join(vaultDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	notePath := filepath.Join(notesDir, "system.md")
	_ = os.WriteFile(notePath, []byte("# Identity System\nIMP architecture note.\n"), 0600)

	dbPath := filepath.Join(tempDir, "index.db")
	engine, err := Open(dbPath, vaultDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	indexed, _, err := engine.IndexVault(ctx, []string{"notes"}, false)
	if err != nil || indexed != 1 {
		t.Fatalf("IndexVault failed: %v, indexed: %d", err, indexed)
	}

	// 2. Point engine to a non-existent vault directory
	engine.vaultRoot = filepath.Join(tempDir, "non_existent_vault")

	// 3. Attempting to index non-existent vault must error out and NEVER wipe the existing index
	_, _, err = engine.IndexVault(ctx, []string{"notes"}, false)
	if err == nil {
		t.Fatal("expected error when vaultRoot does not exist, got nil")
	}

	// 4. Verify existing notes remain intact in the index
	res, err := engine.Search(ctx, "Identity", "all", 10)
	if err != nil || len(res) != 1 {
		t.Fatalf("expected existing note to be preserved, got %d results, err: %v", len(res), err)
	}
}

func TestMigrateLegacySources_PurgesEvenWhenFlagAlreadySet(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	dbPath := filepath.Join(tempDir, "vault_index.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if err := engine.setMetadata(ctx, engine.db, metaKeySourcesMigrated, "1"); err != nil {
		t.Fatalf("setMetadata failed: %v", err)
	}

	var rowID int64
	err = engine.db.QueryRowContext(ctx, `
		INSERT INTO notes_meta(rel_path, title, category, scope, note_type, description, tags, headings, aliases, mtime)
		VALUES ('sources/legacy/doc.md', 'Legacy Doc', 'legacy', 'sources', 'source', 'desc', '', '', '', 1.0)
		RETURNING rowid
	`).Scan(&rowID)
	if err != nil {
		t.Fatalf("insert notes_meta failed: %v", err)
	}
	if _, err := engine.db.ExecContext(ctx, `
		INSERT INTO notes_fts(rowid, rel_path, title, category, scope, note_type, description, tags, headings, content)
		VALUES (?, 'sources/legacy/doc.md', 'Legacy Doc', 'legacy', 'sources', 'source', 'desc', '', '', 'legacy body')
	`, rowID); err != nil {
		t.Fatalf("insert notes_fts failed: %v", err)
	}
	if _, err := engine.db.ExecContext(ctx, `
		INSERT INTO chunks(rel_path, chunk_idx, scope, heading, content, content_hash, mtime)
		VALUES ('sources/legacy/doc.md', 0, 'sources', '', 'legacy body', 'hash1', 1.0)
	`); err != nil {
		t.Fatalf("insert chunks failed: %v", err)
	}
	if _, err := engine.db.ExecContext(ctx, `
		INSERT INTO note_links(source_rel_path, target_rel_path, link_text)
		VALUES ('sources/legacy/doc.md', 'notes/target.md', 'target')
	`); err != nil {
		t.Fatalf("insert note_links failed: %v", err)
	}

	if err := engine.migrateSourcesFromMainDB(ctx); err != nil {
		t.Fatalf("migrateSourcesFromMainDB failed: %v", err)
	}

	for _, check := range []struct {
		name  string
		query string
	}{
		{"notes_meta", "SELECT COUNT(*) FROM notes_meta WHERE scope = 'sources'"},
		{"notes_fts", "SELECT COUNT(*) FROM notes_fts WHERE scope = 'sources'"},
		{"chunks", "SELECT COUNT(*) FROM chunks WHERE scope = 'sources'"},
		{"note_links", "SELECT COUNT(*) FROM note_links WHERE source_rel_path = 'sources/legacy/doc.md'"},
	} {
		var cnt int
		if err := engine.db.QueryRowContext(ctx, check.query).Scan(&cnt); err != nil {
			t.Fatalf("check %s failed: %v", check.name, err)
		}
		if cnt != 0 {
			t.Errorf("expected 0 residual rows in %s, got %d", check.name, cnt)
		}
	}
}

func TestEngine_CompactReclaimsFreelistAndCheckpointsWAL(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	sourcesDir := filepath.Join(tempDir, "sources")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.MkdirAll(sourcesDir, 0750)

	bigBody := strings.Repeat("architecture performance sqlite compaction ", 120)
	for i := 0; i < 40; i++ {
		_ = os.WriteFile(filepath.Join(notesDir, fmt.Sprintf("n%d.md", i)), []byte("# Note\n"+bigBody), 0600)
		_ = os.WriteFile(filepath.Join(sourcesDir, fmt.Sprintf("s%d.md", i)), []byte("# Source\n"+bigBody), 0600)
	}

	dbPath := filepath.Join(tempDir, "vault_index.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if _, _, err := engine.IndexVault(ctx, []string{"notes", "sources"}, true); err != nil {
		t.Fatalf("IndexVault failed: %v", err)
	}

	// Delete most files and reindex to create dead freelist pages.
	for i := 0; i < 38; i++ {
		_ = os.Remove(filepath.Join(notesDir, fmt.Sprintf("n%d.md", i)))
		_ = os.Remove(filepath.Join(sourcesDir, fmt.Sprintf("s%d.md", i)))
	}
	if _, _, err := engine.IndexVault(ctx, []string{"notes", "sources"}, false); err != nil {
		t.Fatalf("second IndexVault failed: %v", err)
	}

	rep, err := engine.Compact(ctx, 0.0)
	if err != nil {
		t.Fatalf("Compact failed: %v", err)
	}
	if !rep.MainVacuumed || !rep.SourcesVacuumed {
		t.Errorf("expected both DBs to be vacuumed, got %+v", rep)
	}
	if rep.FreedBytes <= 0 {
		t.Errorf("expected positive FreedBytes, got %d (%+v)", rep.FreedBytes, rep)
	}

	var mainFree, sourcesFree int
	if err := engine.db.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&mainFree); err != nil {
		t.Fatalf("main freelist_count failed: %v", err)
	}
	sdb, err := engine.ensureSourcesDB()
	if err != nil {
		t.Fatalf("ensureSourcesDB failed: %v", err)
	}
	if err := sdb.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&sourcesFree); err != nil {
		t.Fatalf("sources freelist_count failed: %v", err)
	}
	if mainFree != 0 || sourcesFree != 0 {
		t.Errorf("expected 0 freelist pages after compact, got main=%d sources=%d", mainFree, sourcesFree)
	}
}

func TestEngine_CompactThresholdSkipsVacuumOnCleanDB(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.WriteFile(filepath.Join(notesDir, "clean.md"), []byte("# Clean\nsimple note\n"), 0600)

	dbPath := filepath.Join(tempDir, "vault_index.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if _, _, err := engine.IndexVault(ctx, []string{"notes"}, true); err != nil {
		t.Fatalf("IndexVault failed: %v", err)
	}

	// Clean DB has 0 freelist pages; ratio 0.15 should skip VACUUM but succeed.
	rep, err := engine.Compact(ctx, 0.15)
	if err != nil {
		t.Fatalf("Compact(0.15) failed: %v", err)
	}
	if rep.MainVacuumed {
		t.Errorf("expected MainVacuumed=false on clean DB with ratio 0.15, got %+v", rep)
	}

	// Explicit ratio 0.0 always runs FTS5 optimize + VACUUM.
	repForce, err := engine.Compact(ctx, 0.0)
	if err != nil {
		t.Fatalf("Compact(0.0) failed: %v", err)
	}
	if !repForce.MainVacuumed {
		t.Errorf("expected MainVacuumed=true when minFreelistRatio == 0.0, got %+v", repForce)
	}
}

func BenchmarkSearch(b *testing.B) {
	tempDir := b.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)

	for i := 0; i < 100; i++ {
		notePath := filepath.Join(notesDir, fmt.Sprintf("note_%d.md", i))
		content := fmt.Sprintf("# Note %d\nThis is a benchmark note about microservices, databases, and golang architecture %d.\n", i, i)
		_ = os.WriteFile(notePath, []byte(content), 0600)
	}

	dbPath := filepath.Join(tempDir, "bench.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		b.Fatalf("failed to open engine: %v", err)
	}
	defer engine.Close() //nolint:errcheck,gosec // fully read or safe to ignore

	_, _, _ = engine.IndexVault(ctx, []string{"notes"}, true)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = engine.Search(ctx, "microservices AND golang", "all", 10)
	}
}

func TestIndexVaultIfStale_And_ShouldSync(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.WriteFile(filepath.Join(notesDir, "consensus.md"), []byte("# Raft Consensus\nLeader election and log replication.\n"), 0600)

	dbPath := filepath.Join(tempDir, "vault_index.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	// Never synced -> ShouldSync must be true
	should, _, err := engine.ShouldSync(ctx, 2*time.Hour+30*time.Minute)
	if err != nil {
		t.Fatalf("ShouldSync failed: %v", err)
	}
	if !should {
		t.Fatal("expected ShouldSync=true on fresh database")
	}

	// First IndexVaultIfStale should run indexing
	idx, upd, skipped, err := engine.IndexVaultIfStale(ctx, []string{"notes"}, 2*time.Hour+30*time.Minute)
	if err != nil {
		t.Fatalf("IndexVaultIfStale failed: %v", err)
	}
	if skipped || idx != 1 || upd != 0 {
		t.Fatalf("expected indexed=1, updated=0, skipped=false; got indexed=%d updated=%d skipped=%v", idx, upd, skipped)
	}

	// Immediately calling ShouldSync with 2h30m should return false
	should, age, err := engine.ShouldSync(ctx, 2*time.Hour+30*time.Minute)
	if err != nil {
		t.Fatalf("ShouldSync failed: %v", err)
	}
	if should {
		t.Fatalf("expected ShouldSync=false immediately after sync, got true (age=%v)", age)
	}

	// Add a second note; IndexVaultIfStale with 2h30m should skip
	_ = os.WriteFile(filepath.Join(notesDir, "paxos.md"), []byte("# Paxos\nMulti-decree consensus protocol.\n"), 0600)
	idx, _, skipped, err = engine.IndexVaultIfStale(ctx, []string{"notes"}, 2*time.Hour+30*time.Minute)
	if err != nil {
		t.Fatalf("IndexVaultIfStale failed: %v", err)
	}
	if !skipped || idx != 0 {
		t.Fatalf("expected skipped=true and idx=0, got skipped=%v idx=%d", skipped, idx)
	}

	// With minAge=0, IndexVaultIfStale should run and pick up the second note
	idx, _, skipped, err = engine.IndexVaultIfStale(ctx, []string{"notes"}, 0)
	if err != nil {
		t.Fatalf("IndexVaultIfStale(0) failed: %v", err)
	}
	if skipped || idx != 1 {
		t.Fatalf("expected skipped=false and idx=1, got skipped=%v idx=%d", skipped, idx)
	}
}

func TestSourcesDBIsolation(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	sourcesDir := filepath.Join(tempDir, "sources")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.MkdirAll(sourcesDir, 0750)

	_ = os.WriteFile(filepath.Join(notesDir, "gateway.md"), []byte("# API Gateway\nRouting and rate limiting for distributed services.\n"), 0600)
	_ = os.WriteFile(filepath.Join(sourcesDir, "external-rfc.md"), []byte("# External RFC\nDistributed services specification from upstream.\n"), 0600)

	dbPath := filepath.Join(tempDir, "vault_index.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	if _, _, err := engine.IndexVault(ctx, []string{"notes", "sources"}, true); err != nil {
		t.Fatalf("IndexVault failed: %v", err)
	}

	// Verify sources_index.db was created in the same directory
	expectedSourcesPath := filepath.Join(tempDir, "sources_index.db")
	if engine.SourcesDBPath() != expectedSourcesPath {
		t.Fatalf("expected SourcesDBPath=%s, got %s", expectedSourcesPath, engine.SourcesDBPath())
	}
	if _, err := os.Stat(expectedSourcesPath); err != nil {
		t.Fatalf("expected sources_index.db to exist on disk: %v", err)
	}

	// Verify primary DB contains only curated note, not sources
	var mainCount, sourcesInMain int
	_ = engine.DB().QueryRow("SELECT COUNT(*) FROM notes_meta").Scan(&mainCount)
	_ = engine.DB().QueryRow("SELECT COUNT(*) FROM notes_meta WHERE scope = 'sources'").Scan(&sourcesInMain)
	if mainCount != 1 || sourcesInMain != 0 {
		t.Fatalf("expected mainCount=1 and sourcesInMain=0, got mainCount=%d sourcesInMain=%d", mainCount, sourcesInMain)
	}
	_ = engine.Close()

	// Reopen fresh engine to verify lazy opening of sources_index.db
	fresh, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer func() { _ = fresh.Close() }()

	// 1. scope=tech must NOT open sources_index.db
	techRes, err := fresh.SearchFaceted(ctx, SearchOptions{Query: "distributed", Scope: "tech", Limit: 10})
	if err != nil {
		t.Fatalf("SearchFaceted(tech) failed: %v", err)
	}
	if len(techRes) != 1 || techRes[0].RelPath != "notes/gateway.md" {
		t.Fatalf("unexpected tech results: %+v", techRes)
	}
	if fresh.sourcesDB != nil {
		t.Fatal("expected sourcesDB to remain unopened for scope=tech")
	}

	// 2. scope=all with limit=1 satisfied by primary DB must NOT open sources_index.db
	limitedRes, err := fresh.SearchFaceted(ctx, SearchOptions{Query: "distributed", Scope: "all", Limit: 1})
	if err != nil {
		t.Fatalf("SearchFaceted(all, limit=1) failed: %v", err)
	}
	if len(limitedRes) != 1 || limitedRes[0].RelPath != "notes/gateway.md" {
		t.Fatalf("unexpected limited all results: %+v", limitedRes)
	}
	if fresh.sourcesDB != nil {
		t.Fatal("expected sourcesDB to remain unopened when primary DB satisfies limit")
	}

	// 3. scope=all with limit=5 falls back to sources_index.db and prioritizes curated notes first
	allRes, err := fresh.SearchFaceted(ctx, SearchOptions{Query: "distributed", Scope: "all", Limit: 5})
	if err != nil {
		t.Fatalf("SearchFaceted(all, limit=5) failed: %v", err)
	}
	if len(allRes) != 2 {
		t.Fatalf("expected 2 results for scope=all, got %d", len(allRes))
	}
	if allRes[0].RelPath != "notes/gateway.md" || allRes[1].RelPath != "sources/external-rfc.md" {
		t.Fatalf("unexpected ordering for scope=all: %+v", allRes)
	}

	// 4. scope=sources queries only sourcesDB
	srcRes, err := fresh.SearchFaceted(ctx, SearchOptions{Query: "distributed", Scope: "sources", Limit: 10})
	if err != nil {
		t.Fatalf("SearchFaceted(sources) failed: %v", err)
	}
	if len(srcRes) != 1 || srcRes[0].RelPath != "sources/external-rfc.md" {
		t.Fatalf("unexpected sources results: %+v", srcRes)
	}
}

func TestSourcesMigrationHygiene(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.WriteFile(filepath.Join(notesDir, "curated.md"), []byte("# Curated Note\nClean architecture.\n"), 0600)

	dbPath := filepath.Join(tempDir, "vault_index.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	// Simulate legacy rows with scope='sources' in primary DB
	_, err = engine.DB().Exec(`
		INSERT INTO notes_meta(rel_path, title, category, scope, note_type, description, tags, headings, aliases, mtime)
		VALUES ('sources/legacy.md', 'Legacy Source', 'sources', 'sources', 'doc', 'Legacy', '', '', '', 1.0);
		INSERT INTO notes_fts(rel_path, title, category, scope, note_type, description, tags, headings, content)
		VALUES ('sources/legacy.md', 'Legacy Source', 'sources', 'sources', 'doc', 'Legacy', '', '', 'Legacy content');
		INSERT INTO note_links(source_rel_path, target_rel_path, link_text)
		VALUES ('sources/legacy.md', 'notes/curated.md', 'Curated');
	`)
	if err != nil {
		t.Fatalf("failed to seed legacy rows: %v", err)
	}

	if _, _, err := engine.IndexVault(ctx, []string{"notes"}, false); err != nil {
		t.Fatalf("IndexVault failed: %v", err)
	}

	var metaCnt, ftsCnt, linkCnt int
	_ = engine.DB().QueryRow("SELECT COUNT(*) FROM notes_meta WHERE scope = 'sources'").Scan(&metaCnt)
	_ = engine.DB().QueryRow("SELECT COUNT(*) FROM notes_fts WHERE rel_path = 'sources/legacy.md'").Scan(&ftsCnt)
	_ = engine.DB().QueryRow("SELECT COUNT(*) FROM note_links WHERE source_rel_path = 'sources/legacy.md'").Scan(&linkCnt)
	if metaCnt != 0 || ftsCnt != 0 || linkCnt != 0 {
		t.Fatalf("expected legacy sources rows to be purged, got meta=%d fts=%d links=%d", metaCnt, ftsCnt, linkCnt)
	}

	var migrated string
	if err := engine.DB().QueryRow("SELECT value FROM index_metadata WHERE key = 'sources_migrated'").Scan(&migrated); err != nil || migrated != "1" {
		t.Fatalf("expected sources_migrated='1', got '%s' (err=%v)", migrated, err)
	}
}

func TestOpen_InMemoryDB(t *testing.T) {
	tempDir := t.TempDir()
	engine, err := Open(":memory:", tempDir)
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if engine.SourcesDBPath() != ":memory:" {
		t.Fatalf("expected SourcesDBPath=':memory:', got %q", engine.SourcesDBPath())
	}
}

func TestFTS5SchemaV2Migration_PreservesSearchAndEmbeddings(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	notePath := filepath.Join(notesDir, "raft.md")
	_ = os.WriteFile(notePath, []byte("# Raft Consensus\n## Election\nLeader election protocol.\n"), 0600)

	dbPath := filepath.Join(tempDir, "legacy_v1.db")

	// Build a legacy v1 SQLite database manually (standalone chunks_fts, mismatched notes_fts rowid)
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("raw sql.Open failed: %v", err)
	}
	legacyDDL := []string{
		`CREATE TABLE index_metadata (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`CREATE TABLE notes_meta (
			rel_path TEXT PRIMARY KEY, title TEXT, category TEXT, scope TEXT,
			note_type TEXT, description TEXT, tags TEXT, headings TEXT, aliases TEXT, mtime REAL
		);`,
		`CREATE VIRTUAL TABLE notes_fts USING fts5(
			rel_path UNINDEXED, title, category, scope, note_type,
			description, tags, headings, content, tokenize="porter unicode61"
		);`,
		`CREATE TABLE chunks (
			id INTEGER PRIMARY KEY AUTOINCREMENT, rel_path TEXT NOT NULL, chunk_idx INTEGER NOT NULL,
			scope TEXT NOT NULL, heading TEXT NOT NULL DEFAULT '', content TEXT NOT NULL,
			content_hash TEXT NOT NULL, embedding BLOB, model TEXT NOT NULL DEFAULT '',
			dim INTEGER NOT NULL DEFAULT 0, mtime REAL NOT NULL, UNIQUE(rel_path, chunk_idx)
		);`,
		`CREATE VIRTUAL TABLE chunks_fts USING fts5(
			rel_path UNINDEXED, chunk_idx UNINDEXED, scope UNINDEXED,
			heading, content, tokenize="porter unicode61"
		);`,
	}
	for _, q := range legacyDDL {
		if _, err := rawDB.Exec(q); err != nil {
			t.Fatalf("legacy DDL failed: %v", err)
		}
	}

	// Insert dummy note_meta row then delete it to force rowid mismatch
	_, _ = rawDB.Exec(`INSERT INTO notes_meta(rel_path, title, category, scope, note_type, description, tags, headings, aliases, mtime)
		VALUES ('notes/dummy.md', 'Dummy', 'notes', 'tech', 'note', '', '', '', '', 1.0)`)
	_, _ = rawDB.Exec(`DELETE FROM notes_meta WHERE rel_path = 'notes/dummy.md'`)
	// Insert real note in notes_meta (gets rowid 2) and notes_fts (gets rowid 1 -> mismatched!)
	_, err = rawDB.Exec(`INSERT INTO notes_meta(rel_path, title, category, scope, note_type, description, tags, headings, aliases, mtime)
		VALUES ('notes/raft.md', 'Raft Consensus', 'notes', 'tech', 'note', 'Consensus note', '', 'Election', '', 1.0)`)
	if err != nil {
		t.Fatalf("seed notes_meta failed: %v", err)
	}
	_, err = rawDB.Exec(`INSERT INTO notes_fts(rel_path, title, category, scope, note_type, description, tags, headings, content)
		VALUES ('notes/raft.md', 'Raft Consensus', 'notes', 'tech', 'note', 'Consensus note', '', 'Election', 'Leader election protocol.')`)
	if err != nil {
		t.Fatalf("seed notes_fts failed: %v", err)
	}

	embVec := normalizeL2([]float32{1, 0, 0, 0})
	embBlob := encodeVector(embVec)
	_, err = rawDB.Exec(`INSERT INTO chunks(rel_path, chunk_idx, scope, heading, content, content_hash, embedding, model, dim, mtime)
		VALUES ('notes/raft.md', 0, 'tech', 'Election', 'Leader election protocol.', 'abc123', ?, 'mock-model', 4, 1.0)`, embBlob)
	if err != nil {
		t.Fatalf("seed chunks failed: %v", err)
	}
	_, err = rawDB.Exec(`INSERT INTO chunks_fts(rel_path, chunk_idx, scope, heading, content)
		VALUES ('notes/raft.md', 0, 'tech', 'Election', 'Leader election protocol.')`)
	if err != nil {
		t.Fatalf("seed chunks_fts failed: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close rawDB failed: %v", err)
	}

	// Open with search.Open -> must migrate to schema v2 seamlessly
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		t.Fatalf("Open(legacy_v1) failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	// 1. Verify schema version metadata
	var schemaVer string
	if err := engine.DB().QueryRow(`SELECT value FROM index_metadata WHERE key = 'fts_schema_version'`).Scan(&schemaVer); err != nil || schemaVer != "2" {
		t.Fatalf("expected fts_schema_version='2', got %q (err=%v)", schemaVer, err)
	}

	// 2. Verify chunks_fts is external-content FTS5
	var chunksFTSSQL string
	if err := engine.DB().QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='chunks_fts'`).Scan(&chunksFTSSQL); err != nil {
		t.Fatalf("failed to read chunks_fts DDL: %v", err)
	}
	if !strings.Contains(strings.ToLower(chunksFTSSQL), "content='chunks'") {
		t.Fatalf("expected external-content chunks_fts, got DDL: %s", chunksFTSSQL)
	}

	// 3. Verify triggers exist
	for _, trig := range []string{"chunks_ai", "chunks_ad", "chunks_au"} {
		var name string
		if err := engine.DB().QueryRow(`SELECT name FROM sqlite_master WHERE type='trigger' AND name=?`, trig).Scan(&name); err != nil {
			t.Fatalf("expected trigger %s to exist, err=%v", trig, err)
		}
	}

	// 4. Verify notes_fts.rowid == notes_meta.rowid
	var metaRowID, ftsRowID int64
	if err := engine.DB().QueryRow(`SELECT rowid FROM notes_meta WHERE rel_path = 'notes/raft.md'`).Scan(&metaRowID); err != nil {
		t.Fatalf("read meta rowid failed: %v", err)
	}
	if err := engine.DB().QueryRow(`SELECT rowid FROM notes_fts WHERE rel_path = 'notes/raft.md'`).Scan(&ftsRowID); err != nil {
		t.Fatalf("read fts rowid failed: %v", err)
	}
	if metaRowID != ftsRowID {
		t.Fatalf("expected aligned rowids, got notes_meta=%d notes_fts=%d", metaRowID, ftsRowID)
	}

	// 5. Verify existing embedding preserved
	var preservedModel string
	var preservedDim int
	if err := engine.DB().QueryRow(`SELECT model, dim FROM chunks WHERE rel_path = 'notes/raft.md'`).Scan(&preservedModel, &preservedDim); err != nil {
		t.Fatalf("failed to read preserved embedding: %v", err)
	}
	if preservedModel != "mock-model" || preservedDim != 4 {
		t.Fatalf("expected preserved embedding mock-model/4, got %s/%d", preservedModel, preservedDim)
	}

	// 6. Verify BM25 Search and SearchHybrid still find migrated rows
	res, err := engine.Search(ctx, "Leader election", "tech", 10)
	if err != nil || len(res) != 1 {
		t.Fatalf("expected 1 BM25 search hit after migration, got %d (err=%v)", len(res), err)
	}
	hybRes, err := engine.SearchHybrid(ctx, SearchOptions{Query: "Leader election", Scope: "tech", Limit: 10}, nil)
	if err != nil || len(hybRes) != 1 {
		t.Fatalf("expected 1 hybrid search hit after migration, got %d (err=%v)", len(hybRes), err)
	}

	// 7. Update note and verify zero duplicate/orphan FTS rows
	_ = os.WriteFile(notePath, []byte("# Raft Consensus\n## Election\nUpdated quorum heartbeat protocol.\n"), 0600)
	if err := engine.IndexNote(ctx, "notes/raft.md"); err != nil {
		t.Fatalf("IndexNote after migration failed: %v", err)
	}
	var notesFTSCount, chunksFTSCount int
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM notes_fts`).Scan(&notesFTSCount)
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks_fts`).Scan(&chunksFTSCount)
	if notesFTSCount != 1 || chunksFTSCount != 1 {
		t.Fatalf("expected 1 row in notes_fts and chunks_fts after update, got notes=%d chunks=%d", notesFTSCount, chunksFTSCount)
	}

	// Old term must be gone, new term must match
	oldRes, _ := engine.Search(ctx, "Leader", "tech", 10)
	newRes, _ := engine.Search(ctx, "quorum", "tech", 10)
	if len(oldRes) != 0 || len(newRes) != 1 {
		t.Fatalf("expected old=0 and new=1 after update, got old=%d new=%d", len(oldRes), len(newRes))
	}

	// 8. Delete note and re-index -> zero orphan rows anywhere
	_ = os.Remove(notePath)
	if _, _, err := engine.IndexVault(ctx, []string{"notes"}, false); err != nil {
		t.Fatalf("IndexVault prune failed: %v", err)
	}
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM notes_fts`).Scan(&notesFTSCount)
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks_fts`).Scan(&chunksFTSCount)
	var chunksCount int
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks`).Scan(&chunksCount)
	if notesFTSCount != 0 || chunksFTSCount != 0 || chunksCount != 0 {
		t.Fatalf("expected all rows pruned, got notes_fts=%d chunks_fts=%d chunks=%d", notesFTSCount, chunksFTSCount, chunksCount)
	}
}

func TestFTS5DeletesUseRowIDAndSkipNewFiles(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.WriteFile(filepath.Join(notesDir, "a.md"), []byte("# Alpha\n## One\nFirst unique alpha term.\n"), 0600)
	_ = os.WriteFile(filepath.Join(notesDir, "b.md"), []byte("# Beta\n## Two\nSecond unique beta term.\n"), 0600)

	engine, err := Open(filepath.Join(tempDir, "vault_index.db"), tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if _, _, err := engine.IndexVault(ctx, []string{"notes"}, false); err != nil {
		t.Fatalf("IndexVault failed: %v", err)
	}

	// Add a third note via IndexNote
	_ = os.WriteFile(filepath.Join(notesDir, "c.md"), []byte("# Gamma\n## Three\nThird unique gamma term.\n"), 0600)
	if err := engine.IndexNote(ctx, "notes/c.md"); err != nil {
		t.Fatalf("IndexNote failed: %v", err)
	}

	// Verify rowid alignment across all notes
	rows, err := engine.DB().Query(`
		SELECT m.rel_path, m.rowid, f.rowid
		FROM notes_meta m
		JOIN notes_fts f ON f.rel_path = m.rel_path
	`)
	if err != nil {
		t.Fatalf("rowid alignment query failed: %v", err)
	}
	defer rows.Close() //nolint:errcheck
	aligned := 0
	for rows.Next() {
		var p string
		var mID, fID int64
		if err := rows.Scan(&p, &mID, &fID); err != nil {
			t.Fatal(err)
		}
		if mID != fID {
			t.Fatalf("misaligned rowid for %s: notes_meta=%d notes_fts=%d", p, mID, fID)
		}
		aligned++
	}
	if aligned != 3 {
		t.Fatalf("expected 3 aligned notes, got %d", aligned)
	}

	// Updating embeddings must NOT corrupt or desync chunks_fts
	emb := newSemanticMockEmbedder()
	embedded, err := engine.EmbedPendingChunks(ctx, emb, "all", 64, 0, nil)
	if err != nil || embedded != 3 {
		t.Fatalf("expected 3 embedded chunks, got %d (err=%v)", embedded, err)
	}

	// Run FTS5 integrity check on chunks_fts
	if _, err := engine.DB().Exec(`INSERT INTO chunks_fts(chunks_fts) VALUES('integrity-check')`); err != nil {
		t.Fatalf("chunks_fts integrity check failed after embedding update: %v", err)
	}
}

func TestIndexNoteBumpsWriteSeqWithoutMutatingLastSyncAt(t *testing.T) {
	tempDir := t.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	if err := os.MkdirAll(notesDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notesDir, "a.md"), []byte("# Alpha\nFirst note.\n"), 0600); err != nil {
		t.Fatal(err)
	}

	engine, err := Open(filepath.Join(tempDir, "vault_index.db"), tempDir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if _, _, err := engine.IndexVault(ctx, []string{"notes"}, false); err != nil {
		t.Fatalf("IndexVault failed: %v", err)
	}

	var syncBefore, seqBefore string
	if err := engine.DB().QueryRowContext(ctx, "SELECT value FROM index_metadata WHERE key = 'last_sync_at'").Scan(&syncBefore); err != nil {
		t.Fatalf("expected last_sync_at after IndexVault: %v", err)
	}
	if syncBefore == "" {
		t.Fatal("expected non-empty last_sync_at after IndexVault")
	}
	if err := engine.DB().QueryRowContext(ctx, "SELECT value FROM index_metadata WHERE key = 'write_seq'").Scan(&seqBefore); err != nil {
		t.Fatalf("expected write_seq after IndexVault: %v", err)
	}

	if err := os.WriteFile(filepath.Join(notesDir, "b.md"), []byte("# Beta\nSecond note.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := engine.IndexNote(ctx, "notes/b.md"); err != nil {
		t.Fatalf("first IndexNote failed: %v", err)
	}

	var syncAfter1, seqAfter1 string
	if err := engine.DB().QueryRowContext(ctx, "SELECT value FROM index_metadata WHERE key = 'last_sync_at'").Scan(&syncAfter1); err != nil {
		t.Fatalf("query last_sync_at failed: %v", err)
	}
	if err := engine.DB().QueryRowContext(ctx, "SELECT value FROM index_metadata WHERE key = 'write_seq'").Scan(&seqAfter1); err != nil {
		t.Fatalf("query write_seq failed: %v", err)
	}
	if syncAfter1 != syncBefore {
		t.Fatalf("expected last_sync_at unchanged after IndexNote: %q -> %q", syncBefore, syncAfter1)
	}
	if seqAfter1 == seqBefore {
		t.Fatalf("expected write_seq to increment after IndexNote, stayed %q", seqAfter1)
	}

	if err := os.WriteFile(filepath.Join(notesDir, "b.md"), []byte("# Beta\nUpdated body.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := engine.IndexNote(ctx, "notes/b.md"); err != nil {
		t.Fatalf("second IndexNote failed: %v", err)
	}

	var syncAfter2, seqAfter2 string
	if err := engine.DB().QueryRowContext(ctx, "SELECT value FROM index_metadata WHERE key = 'last_sync_at'").Scan(&syncAfter2); err != nil {
		t.Fatalf("query last_sync_at failed: %v", err)
	}
	if err := engine.DB().QueryRowContext(ctx, "SELECT value FROM index_metadata WHERE key = 'write_seq'").Scan(&seqAfter2); err != nil {
		t.Fatalf("query write_seq failed: %v", err)
	}
	if syncAfter2 != syncBefore {
		t.Fatalf("expected last_sync_at unchanged after second IndexNote: %q -> %q", syncBefore, syncAfter2)
	}
	if seqAfter2 == seqAfter1 {
		t.Fatalf("expected write_seq to increment monotonically after second IndexNote, stayed %q", seqAfter2)
	}
}

func BenchmarkIncrementalIndexOnLargeCorpus(b *testing.B) {
	tempDir := b.TempDir()
	ctx := context.Background()

	notesDir := filepath.Join(tempDir, "notes")
	_ = os.MkdirAll(notesDir, 0750)

	const baseNotes = 1500
	for i := 0; i < baseNotes; i++ {
		p := filepath.Join(notesDir, fmt.Sprintf("doc_%04d.md", i))
		content := fmt.Sprintf("# Document %d\n## Overview\nArchitecture notes about distributed systems and indexing %d.\n## Details\nAdditional payload section for chunk volume %d.\n", i, i, i)
		_ = os.WriteFile(p, []byte(content), 0600)
	}

	dbPath := filepath.Join(tempDir, "bench_large.db")
	engine, err := Open(dbPath, tempDir)
	if err != nil {
		b.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()

	if _, _, err := engine.IndexVault(ctx, []string{"notes"}, true); err != nil {
		b.Fatalf("seed IndexVault failed: %v", err)
	}

	b.ResetTimer()
	for iter := 0; iter < b.N; iter++ {
		b.StopTimer()
		for j := 0; j < 20; j++ {
			modPath := filepath.Join(notesDir, fmt.Sprintf("doc_%04d.md", j))
			content := fmt.Sprintf("# Document %d\n## Overview\nUpdated iteration %d distributed systems %d.\n## Details\nUpdated details %d.\n", j, iter, j, iter)
			_ = os.WriteFile(modPath, []byte(content), 0600)
			newPath := filepath.Join(notesDir, fmt.Sprintf("new_%d_%02d.md", iter, j))
			newContent := fmt.Sprintf("# New Doc %d-%d\n## Section\nFresh content %d.\n", iter, j, j)
			_ = os.WriteFile(newPath, []byte(newContent), 0600)
		}
		b.StartTimer()
		if _, _, err := engine.IndexVault(ctx, []string{"notes"}, false); err != nil {
			b.Fatalf("incremental IndexVault failed: %v", err)
		}
	}
}
