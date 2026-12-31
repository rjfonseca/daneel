package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPerformanceBudgets(t *testing.T) {
	tempVault := t.TempDir()
	cacheDir := filepath.Join(tempVault, ".daneel", "cache")
	metaDir := filepath.Join(tempVault, "meta", "guides")
	if err := os.MkdirAll(cacheDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(metaDir, 0750); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(cacheDir, "vault_index.db")
	walPath := filepath.Join(cacheDir, "sources_index.db-wal")
	evoPath := filepath.Join(metaDir, "agent-evolution.md")

	if err := os.WriteFile(dbPath, bytes.Repeat([]byte("a"), 2048), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(walPath, bytes.Repeat([]byte("b"), 1024), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evoPath, bytes.Repeat([]byte("c"), 512), 0600); err != nil {
		t.Fatal(err)
	}

	tight := perfBudgets{
		MaxMainDBBytes:       1024,
		MaxWALBytes:          512,
		MaxEvolutionLogBytes: 256,
	}
	issues := checkPerformanceBudgets(tempVault, dbPath, tight)
	if len(issues) != 3 {
		t.Fatalf("expected 3 perf budget warnings, got %d: %+v", len(issues), issues)
	}
	joined := issues[0].Message + " | " + issues[1].Message + " | " + issues[2].Message
	for _, want := range []string{"vault_index.db", "sources_index.db-wal", "budget"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected warning mentioning %q, got %q", want, joined)
		}
	}

	// Generous budgets -> zero warnings.
	generous := perfBudgets{
		MaxMainDBBytes:       10 * 1024,
		MaxWALBytes:          10 * 1024,
		MaxEvolutionLogBytes: 10 * 1024,
	}
	if got := checkPerformanceBudgets(tempVault, dbPath, generous); len(got) != 0 {
		t.Errorf("expected 0 warnings with generous budgets, got %+v", got)
	}
}
