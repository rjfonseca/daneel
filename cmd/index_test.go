//nolint:revive // package comment not required
package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rjfonseca/daneel/internal/config"
	"github.com/rjfonseca/daneel/internal/search"
)

func TestIndexCmd_NoArgs_IndexesEntireVault(t *testing.T) {
	tempVault := t.TempDir()

	_ = os.MkdirAll(filepath.Join(tempVault, "notes"), 0750)
	_ = os.MkdirAll(filepath.Join(tempVault, "sources"), 0750)

	note1 := filepath.Join(tempVault, "notes", "architecture.md")
	_ = os.WriteFile(note1, []byte("---\ntitle: Architecture\n---\n# Architecture\nEvent-driven microservices with Kafka.\n"), 0600)

	note2 := filepath.Join(tempVault, "sources", "reference.md")
	_ = os.WriteFile(note2, []byte("---\ntitle: Reference\n---\n# Reference\nPostgres relational database optimization.\n"), 0600)

	cfg = &config.Config{
		VaultPath: tempVault,
		DBPath:    filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
		Vault:     config.VaultConfig{IndexedDirs: []string{"notes", "sources"}},
	}
	indexForce = false

	// Run index command without arguments
	err := indexCmd.RunE(indexCmd, []string{})
	if err != nil {
		t.Fatalf("indexCmd without args failed: %v", err)
	}

	// Verify database indexed both notes
	engine, err := search.Open(cfg.DBPath, cfg.VaultPath)
	if err != nil {
		t.Fatalf("failed to open search engine: %v", err)
	}
	defer engine.Close() //nolint:errcheck,gosec

	res1, err := engine.Search(t.Context(), "microservices", "all", 10)
	if err != nil || len(res1) == 0 {
		t.Errorf("expected to find 'microservices', got %d results, err: %v", len(res1), err)
	}

	res2, err := engine.Search(t.Context(), "Postgres", "all", 10)
	if err != nil || len(res2) == 0 {
		t.Errorf("expected to find 'Postgres', got %d results, err: %v", len(res2), err)
	}
}

func TestIndexCmd_SpecificDir(t *testing.T) {
	tempVault := t.TempDir()

	notesDir := filepath.Join(tempVault, "notes")
	_ = os.MkdirAll(notesDir, 0750)

	notePath := filepath.Join(notesDir, "security.md")
	_ = os.WriteFile(notePath, []byte("# Security\nOAuth2 and mTLS authentication.\n"), 0600)

	cfg = &config.Config{
		VaultPath: tempVault,
		DBPath:    filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
		Vault:     config.VaultConfig{IndexedDirs: []string{"notes"}},
	}
	indexForce = false

	err := indexCmd.RunE(indexCmd, []string{notesDir})
	if err != nil {
		t.Fatalf("indexCmd with directory failed: %v", err)
	}

	engine, err := search.Open(cfg.DBPath, cfg.VaultPath)
	if err != nil {
		t.Fatalf("failed to open search engine: %v", err)
	}
	defer engine.Close() //nolint:errcheck,gosec

	res, err := engine.Search(t.Context(), "OAuth2", "all", 10)
	if err != nil || len(res) == 0 {
		t.Errorf("expected to find 'OAuth2', got %d results", len(res))
	}
}

func TestIndexCmd_SingleFile(t *testing.T) {
	tempVault := t.TempDir()

	notesDir := filepath.Join(tempVault, "notes")
	_ = os.MkdirAll(notesDir, 0750)

	filePath := filepath.Join(notesDir, "single.md")
	_ = os.WriteFile(filePath, []byte("# Single Note\nUniqueTokenSingleIndexing.\n"), 0600)

	cfg = &config.Config{
		VaultPath: tempVault,
		DBPath:    filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
		Vault:     config.VaultConfig{IndexedDirs: []string{"notes"}},
	}

	err := indexCmd.RunE(indexCmd, []string{filePath})
	if err != nil {
		t.Fatalf("indexCmd with file failed: %v", err)
	}

	engine, err := search.Open(cfg.DBPath, cfg.VaultPath)
	if err != nil {
		t.Fatalf("failed to open search engine: %v", err)
	}
	defer engine.Close() //nolint:errcheck,gosec

	res, err := engine.Search(t.Context(), "UniqueTokenSingleIndexing", "all", 10)
	if err != nil || len(res) == 0 {
		t.Errorf("expected to find single note, got %d results", len(res))
	}
}

func TestIndexCmd_EmbedFlags(t *testing.T) {
	tests := []struct {
		name     string
		defValue string
	}{
		{"embed", "false"},
		{"scope", "all"},
		{"batch-size", "64"},
		{"embed-limit", "0"},
	}
	for _, tc := range tests {
		flag := indexCmd.Flags().Lookup(tc.name)
		if flag == nil {
			t.Fatalf("expected --%s flag to be registered on indexCmd", tc.name)
		}
		if flag.DefValue != tc.defValue {
			t.Errorf("flag --%s: expected default %q, got %q", tc.name, tc.defValue, flag.DefValue)
		}
	}

	tempVault := t.TempDir()
	notesDir := filepath.Join(tempVault, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.WriteFile(filepath.Join(notesDir, "chunked.md"), []byte("# Chunked Note\n## Section\nContent for chunking.\n"), 0600)

	cfg = &config.Config{
		VaultPath:  tempVault,
		DBPath:     filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
		Vault:      config.VaultConfig{IndexedDirs: []string{"notes"}},
		Embeddings: config.EmbeddingsConfig{Enabled: false, Provider: "none"},
	}
	indexForce = false
	indexEmbed = true
	indexEmbedScope = "all"
	indexBatchSize = 64
	indexEmbedLimit = 0
	defer func() { indexEmbed = false }()

	if err := indexCmd.RunE(indexCmd, []string{}); err != nil {
		t.Fatalf("indexCmd --embed with disabled embeddings failed: %v", err)
	}
}

type fakeCmdEmbedder struct{}

func (f *fakeCmdEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{1, 0, 0, 0}
	}
	return out, nil
}

func (f *fakeCmdEmbedder) Model() string   { return "fake-test-model" }
func (f *fakeCmdEmbedder) Dimensions() int { return 4 }
func (f *fakeCmdEmbedder) Close() error    { return nil }

func TestIndexCmd_DefaultIncrementalDoesNotTriggerGlobalEmbeddings(t *testing.T) {
	origFactory := newEmbedderFromConfig
	defer func() { newEmbedderFromConfig = origFactory }()

	called := false
	newEmbedderFromConfig = func(_ config.EmbeddingsConfig) (search.Embedder, error) {
		called = true
		return &fakeCmdEmbedder{}, nil
	}

	tempVault := t.TempDir()
	notesDir := filepath.Join(tempVault, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	fileA := filepath.Join(notesDir, "a.md")
	fileB := filepath.Join(notesDir, "b.md")
	_ = os.WriteFile(fileA, []byte("# Note A\n## Sec\nContent alpha.\n"), 0600)
	_ = os.WriteFile(fileB, []byte("# Note B\n## Sec\nContent beta.\n"), 0600)

	cfg = &config.Config{
		VaultPath:  tempVault,
		DBPath:     filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
		Vault:      config.VaultConfig{IndexedDirs: []string{"notes"}},
		Embeddings: config.EmbeddingsConfig{Enabled: true, Provider: "rembed", Model: "fake"},
	}

	embedFlag := indexCmd.Flags().Lookup("embed")
	embedFlag.Changed = false
	indexEmbed = false
	indexForce = false

	// 1. Single file without --embed must NOT invoke embedder
	if err := indexCmd.RunE(indexCmd, []string{fileA}); err != nil {
		t.Fatalf("indexCmd single file failed: %v", err)
	}
	if called {
		t.Fatal("expected single-file index without --embed NOT to call embedder")
	}

	// 2. Full vault incremental index without --embed must NOT invoke embedder
	if err := indexCmd.RunE(indexCmd, []string{}); err != nil {
		t.Fatalf("indexCmd vault failed: %v", err)
	}
	if called {
		t.Fatal("expected vault index without --embed NOT to call embedder")
	}

	engine, err := search.Open(cfg.DBPath, cfg.VaultPath)
	if err != nil {
		t.Fatalf("search.Open failed: %v", err)
	}
	defer func() { _ = engine.Close() }()
	if engine.HasAnyEmbeddings(t.Context()) {
		t.Fatal("expected zero embeddings when --embed was not passed")
	}
}

func TestIndexCmd_ExplicitEmbedWithPathIsScoped(t *testing.T) {
	origFactory := newEmbedderFromConfig
	defer func() { newEmbedderFromConfig = origFactory }()

	newEmbedderFromConfig = func(_ config.EmbeddingsConfig) (search.Embedder, error) {
		return &fakeCmdEmbedder{}, nil
	}

	tempVault := t.TempDir()
	notesDir := filepath.Join(tempVault, "notes")
	subDir := filepath.Join(notesDir, "sub")
	_ = os.MkdirAll(subDir, 0750)
	fileA := filepath.Join(notesDir, "a.md")
	fileB := filepath.Join(notesDir, "b.md")
	fileSub := filepath.Join(subDir, "c.md")
	_ = os.WriteFile(fileA, []byte("# Note A\n## Sec\nContent alpha.\n"), 0600)
	_ = os.WriteFile(fileB, []byte("# Note B\n## Sec\nContent beta.\n"), 0600)
	_ = os.WriteFile(fileSub, []byte("# Note C\n## Sec\nContent gamma.\n"), 0600)

	cfg = &config.Config{
		VaultPath:  tempVault,
		DBPath:     filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
		Vault:      config.VaultConfig{IndexedDirs: []string{"notes"}},
		Embeddings: config.EmbeddingsConfig{Enabled: true, Provider: "rembed", Model: "fake"},
	}

	// Pre-index all notes lexically (unembedded)
	indexEmbed = false
	indexForce = false
	if err := indexCmd.RunE(indexCmd, []string{}); err != nil {
		t.Fatalf("pre-index failed: %v", err)
	}

	// Embed ONLY notes/a.md
	embedFlag := indexCmd.Flags().Lookup("embed")
	if err := indexCmd.Flags().Set("embed", "true"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		indexEmbed = false
		embedFlag.Changed = false
	}()

	if err := indexCmd.RunE(indexCmd, []string{fileA}); err != nil {
		t.Fatalf("single file --embed failed: %v", err)
	}

	engine, err := search.Open(cfg.DBPath, cfg.VaultPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = engine.Close() }()

	var embA, embB, embC int
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks WHERE rel_path = 'notes/a.md' AND embedding IS NOT NULL`).Scan(&embA)
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks WHERE rel_path = 'notes/b.md' AND embedding IS NOT NULL`).Scan(&embB)
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks WHERE rel_path = 'notes/sub/c.md' AND embedding IS NOT NULL`).Scan(&embC)
	if embA == 0 || embB != 0 || embC != 0 {
		t.Fatalf("expected only notes/a.md embedded, got embA=%d embB=%d embC=%d", embA, embB, embC)
	}

	// Embed directory notes/sub -> notes/b.md must remain unembedded
	if err := indexCmd.RunE(indexCmd, []string{subDir}); err != nil {
		t.Fatalf("dir --embed failed: %v", err)
	}
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks WHERE rel_path = 'notes/b.md' AND embedding IS NOT NULL`).Scan(&embB)
	_ = engine.DB().QueryRow(`SELECT COUNT(*) FROM chunks WHERE rel_path = 'notes/sub/c.md' AND embedding IS NOT NULL`).Scan(&embC)
	if embC == 0 || embB != 0 {
		t.Fatalf("expected notes/sub/c.md embedded and notes/b.md still unembedded, got embB=%d embC=%d", embB, embC)
	}
}

func TestIndexCmd_DirIsIncrementalByDefault(t *testing.T) {
	tempVault := t.TempDir()
	notesDir := filepath.Join(tempVault, "notes")
	_ = os.MkdirAll(notesDir, 0750)
	_ = os.WriteFile(filepath.Join(notesDir, "doc.md"), []byte("# Doc\nUnchanged content.\n"), 0600)

	cfg = &config.Config{
		VaultPath:  tempVault,
		DBPath:     filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
		Vault:      config.VaultConfig{IndexedDirs: []string{"notes"}},
		Embeddings: config.EmbeddingsConfig{Enabled: false, Provider: "none"},
	}
	indexForce = false
	indexEmbed = false

	// First run indexes 1 new note
	out1, err := captureStdout(t, func() error {
		return indexCmd.RunE(indexCmd, []string{notesDir})
	})
	if err != nil {
		t.Fatalf("first dir index failed: %v", err)
	}
	if !strings.Contains(out1, "1 new, 0 updated") {
		t.Fatalf("expected '1 new, 0 updated' on first run, got: %s", out1)
	}

	// Second run without --force must skip unchanged note (0 new, 0 updated)
	out2, err := captureStdout(t, func() error {
		return indexCmd.RunE(indexCmd, []string{notesDir})
	})
	if err != nil {
		t.Fatalf("second dir index failed: %v", err)
	}
	if !strings.Contains(out2, "0 new, 0 updated") {
		t.Fatalf("expected incremental skip '0 new, 0 updated', got: %s", out2)
	}

	// Third run WITH --force must reindex (0 new, 1 updated)
	indexForce = true
	defer func() { indexForce = false }()
	out3, err := captureStdout(t, func() error {
		return indexCmd.RunE(indexCmd, []string{notesDir})
	})
	if err != nil {
		t.Fatalf("forced dir index failed: %v", err)
	}
	if !strings.Contains(out3, "0 new, 1 updated") {
		t.Fatalf("expected forced reindex '0 new, 1 updated', got: %s", out3)
	}
}

func TestIndexCmd_EmbeddingsConfigAndFlagPrecedence(t *testing.T) {
	tests := []struct {
		name         string
		embCfg       config.EmbeddingsConfig
		setFlag      bool
		flagVal      string
		wantEmbedded bool
	}{
		{
			name:         "config enabled without flag skips embeddings (fast lexical default)",
			embCfg:       config.EmbeddingsConfig{Enabled: true, Provider: "rembed", Model: "fake"},
			setFlag:      false,
			wantEmbedded: false,
		},
		{
			name:         "config disabled without flag skips embeddings",
			embCfg:       config.EmbeddingsConfig{Enabled: false, Provider: "rembed", Model: "fake"},
			setFlag:      false,
			wantEmbedded: false,
		},
		{
			name:         "provider none with --embed=true skips embeddings gracefully",
			embCfg:       config.EmbeddingsConfig{Enabled: true, Provider: "none"},
			setFlag:      true,
			flagVal:      "true",
			wantEmbedded: false,
		},
		{
			name:         "explicit --embed=false skips embeddings",
			embCfg:       config.EmbeddingsConfig{Enabled: true, Provider: "rembed", Model: "fake"},
			setFlag:      true,
			flagVal:      "false",
			wantEmbedded: false,
		},
		{
			name:         "explicit --embed=true overrides config disabled",
			embCfg:       config.EmbeddingsConfig{Enabled: false, Provider: "rembed", Model: "fake"},
			setFlag:      true,
			flagVal:      "true",
			wantEmbedded: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origFactory := newEmbedderFromConfig
			defer func() { newEmbedderFromConfig = origFactory }()

			called := false
			var receivedCfg config.EmbeddingsConfig
			newEmbedderFromConfig = func(c config.EmbeddingsConfig) (search.Embedder, error) {
				called = true
				receivedCfg = c
				return &fakeCmdEmbedder{}, nil
			}

			tempVault := t.TempDir()
			notesDir := filepath.Join(tempVault, "notes")
			_ = os.MkdirAll(notesDir, 0750)
			_ = os.WriteFile(filepath.Join(notesDir, "doc.md"), []byte("# Doc\n## Section\nVector indexing test content.\n"), 0600)

			cfg = &config.Config{
				VaultPath:  tempVault,
				DBPath:     filepath.Join(tempVault, ".daneel", "cache", "vault_index.db"),
				Vault:      config.VaultConfig{IndexedDirs: []string{"notes"}},
				Embeddings: tc.embCfg,
			}

			indexForce = false
			indexEmbed = false
			indexEmbedScope = "all"
			indexBatchSize = 64
			indexEmbedLimit = 0
			embedFlag := indexCmd.Flags().Lookup("embed")
			embedFlag.Changed = false
			defer func() {
				indexEmbed = false
				embedFlag.Changed = false
			}()

			if tc.setFlag {
				if err := indexCmd.Flags().Set("embed", tc.flagVal); err != nil {
					t.Fatalf("failed to set --embed=%s: %v", tc.flagVal, err)
				}
			}

			if err := indexCmd.RunE(indexCmd, []string{}); err != nil {
				t.Fatalf("indexCmd.RunE failed: %v", err)
			}

			if called != tc.wantEmbedded {
				t.Fatalf("embedder called = %v, want %v", called, tc.wantEmbedded)
			}
			if tc.wantEmbedded && !receivedCfg.Enabled {
				t.Fatalf("expected effective EmbeddingsConfig.Enabled=true, got false")
			}

			engine, err := search.Open(cfg.DBPath, cfg.VaultPath)
			if err != nil {
				t.Fatalf("search.Open failed: %v", err)
			}
			defer func() { _ = engine.Close() }()

			if got := engine.HasAnyEmbeddings(t.Context()); got != tc.wantEmbedded {
				t.Fatalf("HasAnyEmbeddings() = %v, want %v", got, tc.wantEmbedded)
			}
		})
	}
}
