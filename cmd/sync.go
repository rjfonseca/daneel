//nolint:revive // package comment not required
package cmd

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/rjfonseca/daneel/internal/git"
)

var (
	syncMessage string
	syncNoPush  bool
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Commits and pushes private vault changes (always excluding public/)",
	Long:  "Stages all modified and untracked private vault files (strictly excluding the public/ submodule), creates a signed commit if changes exist, and pushes to origin.",
	RunE: func(cmd *cobra.Command, args []string) error { //nolint:revive
		if cfg == nil || cfg.VaultPath == "" {
			return fmt.Errorf("vault path is not configured")
		}

		res, err := git.SyncVault(cmd.Context(), cfg.VaultPath, git.VaultSyncOptions{
			Message: syncMessage,
			Push:    !syncNoPush,
		})
		if err != nil {
			return err
		}

		if jsonOut {
			data, err := json.MarshalIndent(res, "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		}

		passStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("82"))
		warnStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
		dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("244"))

		if !res.Committed {
			if res.SkippedReason != "" {
				fmt.Printf("%s %s\n", dimStyle.Render("⏭️"), res.SkippedReason)
			} else {
				fmt.Println(dimStyle.Render("✨ Vault working tree is already clean (excluding public/)."))
			}
			return nil
		}

		fmt.Printf("%s Committed %d file(s): %s\n", passStyle.Render("📦 [Git Sync]"), res.FilesCount, res.CommitMessage)
		if res.Pushed {
			fmt.Printf("%s Pushed to origin.\n", passStyle.Render("🚀 [Git Push]"))
		} else if res.PushWarning != "" {
			fmt.Printf("%s %s\n", warnStyle.Render("⚠️"), res.PushWarning)
		}
		return nil
	},
}

// autoSyncVault commits and pushes changes produced by a command when enabled.
func autoSyncVault(ctx context.Context, paths []string, message string, enabled bool) {
	if !enabled || cfg == nil || cfg.VaultPath == "" {
		return
	}
	res, err := git.SyncVault(ctx, cfg.VaultPath, git.VaultSyncOptions{
		Paths:   paths,
		Message: message,
		Push:    true,
	})
	if jsonOut || toonOut {
		return
	}
	if err != nil {
		fmt.Printf("⚠️ Auto-sync failed: %v\n", err)
		return
	}
	if !res.Committed {
		return
	}
	if res.Pushed {
		fmt.Printf("📦 Auto-committed & pushed %d file(s): %s\n", res.FilesCount, res.CommitMessage)
	} else if res.PushWarning != "" {
		fmt.Printf("📦 Auto-committed %d file(s) (%s)\n", res.FilesCount, res.PushWarning)
	} else {
		fmt.Printf("📦 Auto-committed %d file(s): %s\n", res.FilesCount, res.CommitMessage)
	}
}

func init() {
	syncCmd.Flags().StringVarP(&syncMessage, "message", "m", "", "Custom commit message")
	syncCmd.Flags().BoolVar(&syncNoPush, "no-push", false, "Commit locally without pulling/pushing to origin")
	RootCmd.AddCommand(syncCmd)
}
