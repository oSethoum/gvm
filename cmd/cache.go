package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/osethoum/gvm/internal/paths"
)

var cacheCmd = &cobra.Command{
	Use:   "cache",
	Short: "Manage gvm cache",
}

var cacheClearYes bool

var cacheClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear gvm download and metadata cache",
	RunE: func(cmd *cobra.Command, args []string) error {
		cacheDir := paths.CacheDir()
		entries, err := os.ReadDir(cacheDir)
		if err != nil {
			if os.IsNotExist(err) {
				fmt.Println("Cache is already empty.")
				return nil
			}
			return err
		}
		if len(entries) == 0 {
			fmt.Println("Cache is already empty.")
			return nil
		}

		var total int64
		for _, e := range entries {
			info, err := e.Info()
			if err == nil {
				total += info.Size()
			}
		}

		if !cacheClearYes {
			fi, _ := os.Stdin.Stat()
			isTTY := (fi.Mode() & os.ModeCharDevice) != 0
			if !isTTY {
				return fmt.Errorf("cache clear requires confirmation; rerun with --yes")
			}
			var confirm bool
			c := huh.NewConfirm().Title(fmt.Sprintf("Clear %d cache item(s) (%s)?", len(entries), formatBytes(total))).Value(&confirm)
			if err := huh.NewForm(huh.NewGroup(c)).Run(); err != nil {
				return err
			}
			if !confirm {
				fmt.Println("Cancelled.")
				return nil
			}
		}

		removed := 0
		for _, e := range entries {
			p := filepath.Join(cacheDir, e.Name())
			if err := os.RemoveAll(p); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
			removed++
		}
		fmt.Printf("Cleared %d cache item(s) from %s\n", removed, cacheDir)
		return nil
	},
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func init() {
	cacheClearCmd.Flags().BoolVar(&cacheClearYes, "yes", false, "skip confirmation")
	cacheCmd.AddCommand(cacheClearCmd)
	rootCmd.AddCommand(cacheCmd)
}
