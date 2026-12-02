package cmd

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/osethoum/gvm/internal/paths"
	"github.com/osethoum/gvm/internal/shim"
)

var envCmd = &cobra.Command{
	Use:   "env",
	Short: "Print environment variables for the active version",
	Run: func(cmd *cobra.Command, args []string) {
		v := shim.ActiveVersion()
		if v == "" {
			fmt.Println("# no active version")
			return
		}
		goroot := paths.VersionDir(v)
		gopath := paths.GopathDir(v)
		gobin := gopath + string(os.PathSeparator) + "bin"
		modcache := paths.ModCacheDir()
		// Include the current PATH so eval'ing this output keeps the rest of
		// the environment intact while prepending the active Go binaries.
		pathValue := strings.Join([]string{
			goroot + string(os.PathSeparator) + "bin",
			gobin,
			os.Getenv("PATH"),
		}, string(os.PathListSeparator))
		fmt.Printf("GOROOT=%s\n", envValue(goroot))
		fmt.Printf("GOPATH=%s\n", envValue(gopath))
		fmt.Printf("GOBIN=%s\n", envValue(gobin))
		fmt.Printf("GOMODCACHE=%s\n", envValue(modcache))
		fmt.Printf("GOTOOLCHAIN=local\n")
		fmt.Printf("PATH=%s\n", envValue(pathValue))
	},
}

// envValue quotes values for POSIX shells so the output can be eval'ed safely.
// Windows consumes KEY=VALUE lines directly, so values stay unquoted there.
func envValue(s string) string {
	if runtime.GOOS == "windows" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func init() {
	rootCmd.AddCommand(envCmd)
}
