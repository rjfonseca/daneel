package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func setupSyncTestRepo(t *testing.T, dir string) {
	t.Helper()
	cmds := [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Test User"},
		{"config", "user.email", "test@example.com"},
		{"config", "commit.gpgsign", "false"},
	}
	for _, args := range cmds {
		if err := exec.Command("git", append([]string{"-C", dir}, args...)...).Run(); err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
	}
}

func TestSyncVault_CleanRepo(t *testing.T) {
	dir := t.TempDir()
	setupSyncTestRepo(t, dir)

	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0600); err != nil {
		t.Fatal(err)
	}
	_ = exec.Command("git", "-C", dir, "add", ".").Run()
	_ = exec.Command("git", "-C", dir, "commit", "-m", "init").Run()

	res, err := SyncVault(context.Background(), dir, VaultSyncOptions{
		Message: "should not commit",
		Push:    false,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Committed {
		t.Fatalf("expected Committed=false on clean repo, got true")
	}
}

func TestSyncVault_ExcludesPublicAndScopesPaths(t *testing.T) {
	dir := t.TempDir()
	setupSyncTestRepo(t, dir)

	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("init"), 0600); err != nil {
		t.Fatal(err)
	}
	_ = exec.Command("git", "-C", dir, "add", ".").Run()
	_ = exec.Command("git", "-C", dir, "commit", "-m", "init").Run()

	// Create files in public/, sources/, and notes/
	for _, sub := range []string{"public", "sources", "notes"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "public", "secret.md"), []byte("do not commit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sources", "jira.md"), []byte("jira"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes", "note.md"), []byte("note"), 0600); err != nil {
		t.Fatal(err)
	}

	// Scoped sync to sources/ only
	res, err := SyncVault(context.Background(), dir, VaultSyncOptions{
		Paths:   []string{"sources"},
		Message: "chore(harvest): sync sources",
		Push:    false,
	})
	if err != nil {
		t.Fatalf("SyncVault scoped failed: %v", err)
	}
	if !res.Committed || res.FilesCount != 1 {
		t.Fatalf("expected 1 committed file, got committed=%v count=%d", res.Committed, res.FilesCount)
	}

	// Verify public/ and notes/ are still untracked
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	statusStr := string(out)
	if !strings.Contains(statusStr, "public/") || !strings.Contains(statusStr, "notes/") {
		t.Fatalf("expected public/ and notes/ to remain untracked, got:\n%s", statusStr)
	}

	// Full vault sync should commit notes/ but still exclude public/
	res2, err := SyncVault(context.Background(), dir, VaultSyncOptions{
		Message: "chore(vault): full sync",
		Push:    false,
	})
	if err != nil {
		t.Fatalf("SyncVault full failed: %v", err)
	}
	if !res2.Committed || res2.FilesCount != 1 {
		t.Fatalf("expected 1 committed file (notes/note.md), got committed=%v count=%d", res2.Committed, res2.FilesCount)
	}

	out2, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if !strings.Contains(string(out2), "public/") || strings.Contains(string(out2), "notes/") {
		t.Fatalf("expected only public/ to remain untracked, got:\n%s", string(out2))
	}
}

func TestSyncVault_PushToBareRemote(t *testing.T) {
	bare := t.TempDir()
	if err := exec.Command("git", "init", "--bare", "-b", "main", bare).Run(); err != nil {
		t.Fatalf("git init --bare failed: %v", err)
	}

	dir := t.TempDir()
	setupSyncTestRepo(t, dir)
	if err := exec.Command("git", "-C", dir, "remote", "add", "origin", bare).Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("init"), 0600); err != nil {
		t.Fatal(err)
	}
	_ = exec.Command("git", "-C", dir, "add", ".").Run()
	_ = exec.Command("git", "-C", dir, "commit", "-m", "init").Run()
	if err := exec.Command("git", "-C", dir, "push", "-u", "origin", "main").Run(); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "daily.md"), []byte("log"), 0600); err != nil {
		t.Fatal(err)
	}

	res, err := SyncVault(context.Background(), dir, VaultSyncOptions{
		Message: "chore(daily): sync",
		Push:    true,
	})
	if err != nil {
		t.Fatalf("SyncVault push failed: %v", err)
	}
	if !res.Committed || !res.Pushed || res.PushWarning != "" {
		t.Fatalf("expected Committed=true Pushed=true no warning, got %+v", res)
	}
}
