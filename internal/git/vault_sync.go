//nolint:revive // package comment not required
package git

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// VaultSyncOptions configures how SyncVault stages, commits, and pushes vault changes.
type VaultSyncOptions struct {
	// Paths restricts staging to specific relative paths (empty means entire vault).
	// The public/ submodule is always excluded regardless of Paths.
	Paths []string
	// Message is the commit message used when staged changes exist.
	Message string
	// Push enables pull --rebase --autostash and push to origin after committing.
	Push bool
}

// VaultSyncResult summarizes the outcome of a SyncVault run.
type VaultSyncResult struct {
	Committed     bool   `json:"committed"`
	Pushed        bool   `json:"pushed"`
	FilesCount    int    `json:"files_count"`
	CommitMessage string `json:"commit_message,omitempty"`
	PushWarning   string `json:"push_warning,omitempty"`
	SkippedReason string `json:"skipped_reason,omitempty"`
}

// SyncVault stages private vault changes (always excluding the public/ submodule),
// commits them if any exist, and optionally pulls/pushes to origin.
func SyncVault(ctx context.Context, vaultPath string, opts VaultSyncOptions) (VaultSyncResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if vaultPath == "" {
		return VaultSyncResult{SkippedReason: "empty vault path"}, nil
	}

	if err := runGit(ctx, vaultPath, "rev-parse", "--is-inside-work-tree"); err != nil {
		return VaultSyncResult{SkippedReason: "not a git repository"}, nil //nolint:nilerr // non-git vaults skip sync gracefully
	}

	addArgs := []string{"add", "-A", "--"}
	for _, p := range opts.Paths {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" && trimmed != "public" && !strings.HasPrefix(trimmed, "public/") {
			addArgs = append(addArgs, trimmed)
		}
	}
	addArgs = append(addArgs, ":!public")

	if err := runGit(ctx, vaultPath, addArgs...); err != nil {
		return VaultSyncResult{}, fmt.Errorf("git add failed: %w", err)
	}

	// Exit code 0 means nothing is staged; non-zero means staged diff exists.
	if err := runGit(ctx, vaultPath, "diff", "--cached", "--quiet"); err == nil {
		return VaultSyncResult{Committed: false}, nil
	}

	nameOut, err := outputGit(ctx, vaultPath, "diff", "--cached", "--name-only")
	if err != nil {
		return VaultSyncResult{}, fmt.Errorf("git diff --cached --name-only failed: %w", err)
	}
	filesCount := countNonEmptyLines(nameOut)

	msg := strings.TrimSpace(opts.Message)
	if msg == "" {
		msg = "chore(vault): auto-sync"
	}

	if err := runGit(ctx, vaultPath, "commit", "-m", msg); err != nil {
		return VaultSyncResult{}, fmt.Errorf("git commit failed: %w", err)
	}

	res := VaultSyncResult{
		Committed:     true,
		FilesCount:    filesCount,
		CommitMessage: msg,
	}

	if !opts.Push {
		return res, nil
	}

	if err := runGit(ctx, vaultPath, "remote", "get-url", "origin"); err != nil {
		res.PushWarning = "no origin remote configured; local commit preserved"
		return res, nil //nolint:nilerr // local commit succeeds even without origin remote
	}

	branch := CurrentBranch(vaultPath)
	if branch == "HEAD" || branch == "unknown" || branch == "" {
		res.PushWarning = fmt.Sprintf("cannot push from branch %q; local commit preserved", branch)
		return res, nil
	}

	if out, err := combinedGit(ctx, vaultPath, "pull", "--rebase", "--autostash", "origin", branch); err != nil {
		res.PushWarning = fmt.Sprintf("git pull --rebase failed (%v: %s); local commit preserved", err, strings.TrimSpace(out))
		return res, nil
	}

	if out, err := combinedGit(ctx, vaultPath, "push", "origin", "HEAD"); err != nil {
		res.PushWarning = fmt.Sprintf("git push failed (%v: %s); local commit preserved", err, strings.TrimSpace(out))
		return res, nil
	}

	res.Pushed = true
	return res, nil
}

func runGit(ctx context.Context, repoPath string, args ...string) error {
	fullArgs := append([]string{"-C", repoPath}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...) //nolint:gosec // controlled git arguments
	return cmd.Run()
}

func outputGit(ctx context.Context, repoPath string, args ...string) (string, error) {
	fullArgs := append([]string{"-C", repoPath}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...) //nolint:gosec // controlled git arguments
	out, err := cmd.Output()
	return string(out), err
}

func combinedGit(ctx context.Context, repoPath string, args ...string) (string, error) {
	fullArgs := append([]string{"-C", repoPath}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...) //nolint:gosec // controlled git arguments
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func countNonEmptyLines(s string) int {
	count := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}
