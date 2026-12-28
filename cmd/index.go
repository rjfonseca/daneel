//nolint:revive // package comment not required
package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/rjfonseca/daneel/internal/daemon"
	"github.com/rjfonseca/daneel/internal/search"
)

var newEmbedderFromConfig = search.NewEmbedderFromConfig

var (
	indexForce      bool
	indexEmbed      bool
	indexEmbedScope string
	indexBatchSize  int
	indexEmbedLimit int
)

var indexCmd = &cobra.Command{
	Use:   "index [path]",
	Short: "Incrementally indexes the vault, or a specific file or directory (lexical FTS5 by default)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		engine, err := search.Open(cfg.DBPath, cfg.VaultPath)
		if err != nil {
			return fmt.Errorf("failed to open search engine: %w", err)
		}
		defer engine.Close() //nolint:errcheck,gosec // fully read or safe to ignore

		var (
			hasPathArg    bool
			targetRelPath string
			targetIsDir   bool
		)

		if len(args) == 0 {
			if verbose {
				if indexForce {
					fmt.Println("🔄 Reindexing entire Vault (force=true)...")
				} else {
					fmt.Println("🔄 Incrementally indexing Vault...")
				}
			}
			dirs := cfg.GetIndexedDirs()
			idx, upd, err := engine.IndexVault(cmd.Context(), dirs, indexForce)
			if err != nil {
				return fmt.Errorf("failed to index vault: %w", err)
			}
			if verbose {
				fmt.Printf("✅ Indexing complete: %d new notes, %d updated.\n", idx, upd)
			} else {
				fmt.Printf("Indexed Vault: %d new notes, %d updated.\n", idx, upd)
			}
		} else {
			hasPathArg = true
			targetPath := args[0]
			absPath, err := filepath.Abs(targetPath)
			if err != nil {
				return err
			}

			relPath, err := filepath.Rel(cfg.VaultPath, absPath)
			if err != nil {
				relPath = targetPath // fallback
			}
			relPath = filepath.ToSlash(relPath)
			targetRelPath = relPath

			info, err := os.Stat(absPath)
			if err != nil {
				return fmt.Errorf("path not found: %w", err)
			}

			if info.IsDir() {
				targetIsDir = true
				if verbose {
					fmt.Printf("🔄 Indexing directory %s (force=%v)...\n", relPath, indexForce)
				}
				idx, upd, err := engine.IndexVault(cmd.Context(), []string{relPath}, indexForce)
				if err != nil {
					return err
				}
				if verbose {
					fmt.Printf("✅ Indexing complete for %s: %d new notes, %d updated.\n", relPath, idx, upd)
				} else {
					fmt.Printf("Indexed directory: %s (%d new, %d updated)\n", relPath, idx, upd)
				}
			} else {
				if !strings.HasSuffix(strings.ToLower(info.Name()), ".md") {
					return fmt.Errorf("only .md files are supported for single file indexing")
				}
				if verbose {
					fmt.Printf("🔄 Indexing file %s...\n", relPath)
				}
				err := engine.IndexNote(cmd.Context(), relPath)
				if err != nil {
					return err
				}
				if verbose {
					fmt.Printf("✅ Indexing complete for %s\n", relPath)
				} else {
					fmt.Printf("Indexed file: %s\n", relPath)
				}
			}
		}

		// Embeddings generation is strictly opt-in via --embed so day-to-day CLI indexing stays fast and lexical.
		if indexEmbed {
			if cfg == nil || strings.EqualFold(strings.TrimSpace(cfg.Embeddings.Provider), "none") {
				fmt.Fprintln(os.Stderr, "Embeddings provider is 'none'; skipping vector indexing.")
			} else {
				embCfg := cfg.Embeddings
				embCfg.Enabled = true
				embedder, err := newEmbedderFromConfig(embCfg)
				if err != nil {
					return fmt.Errorf("failed to initialize embedder: %w", err)
				}
				if embedder == nil {
					fmt.Fprintln(os.Stderr, "Embeddings are disabled in configuration; skipping vector indexing.")
				} else {
					defer embedder.Close() //nolint:errcheck,gosec
					progress := func(done, total int) {
						fmt.Fprintf(os.Stderr, "\r🧠 Embedding chunks: %d/%d", done, total)
					}
					var embeddedCount int
					if hasPathArg {
						embeddedCount, err = engine.EmbedPendingChunksForPath(
							cmd.Context(),
							embedder,
							targetRelPath,
							targetIsDir,
							indexBatchSize,
							indexEmbedLimit,
							progress,
						)
					} else {
						scopes := cfg.GetEmbeddingScopes()
						if cmd.Flags().Changed("scope") {
							scopes = []string{indexEmbedScope}
						}
						embeddedCount, err = engine.EmbedPendingChunksWithOptions(
							cmd.Context(),
							embedder,
							search.EmbedOptions{
								Scopes:     scopes,
								BatchSize:  indexBatchSize,
								Limit:      indexEmbedLimit,
								ProgressFn: progress,
							},
						)
					}
					if embeddedCount > 0 {
						fmt.Fprintln(os.Stderr)
					}
					if err != nil {
						return fmt.Errorf("failed to embed pending chunks: %w", err)
					}
					fmt.Printf("Embedded %d chunks (%s).\n", embeddedCount, embedder.Model())
				}
			}
		}

		if cli, err := daemon.NewClient(); err == nil {
			_ = cli.PublishUIEvent(4, "", "")
			_ = cli.Close()
		}

		return nil
	},
}

func init() {
	indexCmd.Flags().BoolVarP(&indexForce, "force", "f", false, "Force full reindexing regardless of modification timestamp")
	indexCmd.Flags().BoolVar(&indexEmbed, "embed", false, "Explicitly compute vector embeddings for pending chunks (scoped to path if provided)")
	indexCmd.Flags().StringVar(&indexEmbedScope, "scope", "all", "Scope filter for batch chunk embedding when no path is given (all, tech, meta, daily, inbox, sources, public)")
	indexCmd.Flags().IntVar(&indexBatchSize, "batch-size", 64, "Batch size for vector embedding generation")
	indexCmd.Flags().IntVar(&indexEmbedLimit, "embed-limit", 0, "Maximum number of pending chunks to embed per run (0 = unlimited)")
	RootCmd.AddCommand(indexCmd)
}
