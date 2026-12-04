package cmd

import (
	"fmt"
	"os"
	"runtime"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/osethoum/gvm/internal/paths"
	"github.com/osethoum/gvm/internal/shell"
)

var purgeYes bool

var purgeCmd = &cobra.Command{
	Use:   "purge",
	Short: "Uninstall gvm and remove GVM_ROOT",
	RunE: func(cmd *cobra.Command, args []string) error {
		root := paths.Root()
		if !purgeYes {
			fi, _ := os.Stdin.Stat()
			isTTY := (fi.Mode() & os.ModeCharDevice) != 0
			if !isTTY {
				return fmt.Errorf("purge requires confirmation; rerun with --yes")
			}
			var confirm bool
			c := huh.NewConfirm().Title(fmt.Sprintf("Permanently remove gvm root %s and shell integration?", root)).Value(&confirm)
			if err := huh.NewForm(huh.NewGroup(c)).Run(); err != nil {
				return err
			}
			if !confirm {
				fmt.Println("Cancelled.")
				return nil
			}
		}

		// Remove shell snippets
		shells := []string{"bash", "zsh", "fish", "powershell"}
		for _, sh := range shells {
			profile, changed, err := shell.RemoveProfile(sh)
			if err != nil {
				fmt.Fprintf(os.Stderr, "warning: could not update %s profile: %v\n", sh, err)
				continue
			}
			if changed {
				fmt.Printf("Removed gvm snippet from %s\n", profile)
			}
		}

		// On Windows, clear user env vars set by ApplyEnv
		if runtime.GOOS == "windows" {
			for _, k := range []string{"GOROOT", "GOPATH", "GOBIN", "GOMODCACHE", "GOTOOLCHAIN"} {
				_ = shell.ClearUserEnv(k)
			}
			_ = shell.RemoveFromUserPath(paths.ShimsDir())
			_ = shell.RemoveFromUserPath(paths.Root() + "\\bin")
		}

		// Remove root
		if err := os.RemoveAll(root); err != nil {
			return fmt.Errorf("remove %s: %w", root, err)
		}
		fmt.Printf("Removed %s\n", root)

		fmt.Println("If you installed gvm binary outside GVM_ROOT/bin, remove it manually.")
		fmt.Println("Restart your shell to apply PATH/profile changes.")
		return nil
	},
}

func init() {
	purgeCmd.Flags().BoolVar(&purgeYes, "yes", false, "skip confirmation")
	rootCmd.AddCommand(purgeCmd)
}
