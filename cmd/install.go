package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/osethoum/gvm/internal/config"
	"github.com/osethoum/gvm/internal/install"
	"github.com/osethoum/gvm/internal/paths"
	"github.com/osethoum/gvm/internal/remote"
	"github.com/osethoum/gvm/internal/shell"
	"github.com/osethoum/gvm/internal/shim"
	"github.com/osethoum/gvm/internal/tui"
	"github.com/osethoum/gvm/internal/version"
)

var installPre bool
var installDefault bool
var installDist string

var installCmd = &cobra.Command{
	Use:   "install [version]",
	Short: "Install a Go version",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.Load()
		paths.EnsureDirs()
		source := installDist
		if source == "" {
			source = "go"
		}
		var chosen string
		if len(args) == 0 {
			var vs []remote.GoVersion
			var fetchErr error
			if source == "win7" {
				fetchErr = tui.RunSpinner("Fetching win7 versions...", func() error {
					v, e := remote.FetchWin7(false)
					vs = v
					return e
				})
			} else {
				fetchErr = tui.RunSpinner("Fetching versions...", func() error {
					v, e := remote.FetchAll(false)
					vs = v
					return e
				})
			}
			if fetchErr != nil {
				return fetchErr
			}
			entries, _ := os.ReadDir(paths.VersionsDir())
			installed := map[string]bool{}
			for _, e := range entries {
				if e.IsDir() {
					installed[e.Name()] = true
				}
			}
			items := []tui.VersionListItem{}
			for _, v := range vs {
				if !v.Stable && !installPre && !cfg.PreRelease {
					continue
				}
				if _, ok := remote.ArchiveFor(v); !ok {
					continue
				}
				ver := version.Normalize(v.Version)
				if installed[ver] || installed[v.Version] {
					continue
				}
				status := "available"
				if version.DistOf(ver) == "win7" {
					status = "win7"
				}
				items = append(items, tui.VersionListItem{Version: ver, Status: status})
			}
			sel, err := tui.RunVersionList(items)
			if err != nil {
				return err
			}
			if sel == "" {
				return nil
			}
			chosen = sel
		} else {
			chosen = version.Normalize(args[0])
		}

		// resolve and find remote entry
		var (
			rv    remote.GoVersion
			ver   string
			found bool
		)
		if version.DistOf(chosen) == "win7" {
			var vs []remote.GoVersion
			err := tui.RunSpinner("Fetching win7 versions...", func() error {
				v, e := remote.FetchWin7(false)
				vs = v
				return e
			})
			if err != nil {
				return err
			}
			rv, found = resolveWin7(chosen, vs)
			if !found {
				return fmt.Errorf("version %s not found", chosen)
			}
			ver = version.Normalize(rv.Version)
		} else {
			vs, err := remote.Fetch(false)
			if err != nil {
				return err
			}
			var candidates []string
			for _, v := range vs {
				if !v.Stable && !installPre && !cfg.PreRelease {
					continue
				}
				candidates = append(candidates, version.Normalize(v.Version))
			}
			resolved, ok := version.MatchLatest(chosen, candidates)
			if !ok {
				resolved = chosen
			}
			for _, v := range vs {
				if version.Normalize(v.Version) == resolved {
					rv = v
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("version %s not found", chosen)
			}
			ver = version.Normalize(rv.Version)
		}
		af, ok := remote.ArchiveFor(rv)
		if !ok {
			return fmt.Errorf("no archive for %s/%s", "current os/arch", ver)
		}

		dest := paths.VersionDir(ver)
		if _, err := os.Stat(dest); err == nil {
			// already installed
			var reinstall bool
			confirm := huh.NewConfirm().Title(fmt.Sprintf("%s already installed. Reinstall?", ver)).Value(&reinstall)
			if err := huh.NewForm(huh.NewGroup(confirm)).Run(); err != nil {
				return err
			}
			if !reinstall {
				fmt.Println("Skipped.")
				return nil
			}
			os.RemoveAll(dest)
		}

		url := af.URL
		if url == "" {
			url = install.MirrorURL(af.Filename)
		}
		cacheFile := filepath.Join(paths.CacheDir(), af.Filename)
		fmt.Printf("Installing %s...\n", ver)
		fi, _ := os.Stdout.Stat()
		isTTY := (fi.Mode() & os.ModeCharDevice) != 0
		if isTTY {
			p := tea.NewProgram(tui.NewDownloadModel())
			go func() {
				err := install.DownloadFile(url, cacheFile, func(d, t int64) {
					p.Send(tui.DownloadProgressMsg{Downloaded: d, Total: af.Size})
				})
				if err == nil {
					err = install.VerifySHA256(cacheFile, af.SHA256)
				}
				p.Send(tui.DownloadDoneMsg{Err: err})
			}()
			m, err := p.Run()
			if err != nil {
				return err
			}
			dm := m.(tui.DownloadModel)
			if dm.Err != nil {
				return dm.Err
			}
		} else {
			err := install.DownloadFile(url, cacheFile, func(_, _ int64) {
				fmt.Fprint(os.Stderr, "\rDownloading...")
			})
			fmt.Fprintln(os.Stderr)
			if err != nil {
				return err
			}
			if err := install.VerifySHA256(cacheFile, af.SHA256); err != nil {
				return err
			}
		}
		// extract
		fmt.Println("Extracting...")
		os.RemoveAll(dest)
		if err := os.MkdirAll(dest, 0755); err != nil {
			return err
		}
		if err := install.Extract(cacheFile, dest); err != nil {
			return err
		}
		// gopath
		gp := paths.GopathDir(ver)
		os.MkdirAll(filepath.Join(gp, "bin"), 0755)
		os.MkdirAll(filepath.Join(gp, "src"), 0755)
		os.MkdirAll(filepath.Join(gp, "pkg"), 0755)

		fmt.Printf("Installed %s\n", ver)

		// auto-set active if none
		if installDefault || shim.ActiveVersion() == "" {
			if err := shim.SetActive(ver); err != nil {
				return err
			}
			if err := shell.ApplyEnv(ver); err != nil {
				fmt.Fprintf(os.Stderr, "warning: could not update shell profile: %v\n", err)
			}
			fmt.Printf("Set as active: %s\n", ver)
			fmt.Println("Restart terminals/IDEs for PATH changes to take effect.")
		} else {
			fmt.Printf("Run 'gvm use %s' to switch.\n", ver)
		}
		return nil
	},
}

func resolveWin7(chosen string, vs []remote.GoVersion) (remote.GoVersion, bool) {
	chosen = version.Normalize(chosen)
	if version.DistVersion(chosen) == "latest" {
		var best remote.GoVersion
		have := false
		for _, v := range vs {
			if !have || version.Compare(version.Normalize(v.Version), version.Normalize(best.Version)) > 0 {
				best = v
				have = true
			}
		}
		if !have {
			return remote.GoVersion{}, false
		}
		return best, true
	}
	// exact
	for _, v := range vs {
		if version.Normalize(v.Version) == chosen {
			return v, true
		}
	}
	// try matching by dist version (e.g. win7@1.27.4 -> latest win7-1.27.4-*)
	want := version.DistVersion(chosen)
	var best remote.GoVersion
	have := false
	for _, v := range vs {
		ver := version.Normalize(v.Version)
		dv := version.DistVersion(ver)
		if dv == want || strings.HasPrefix(dv, want+".") || strings.HasPrefix(dv, want+"-") {
			if !have || version.Compare(ver, best.Version) > 0 {
				best = v
				have = true
			}
		}
	}
	if have {
		return best, true
	}
	return remote.GoVersion{}, false
}

func init() {
	installCmd.Flags().BoolVar(&installPre, "pre", false, "include pre-release versions")
	installCmd.Flags().BoolVar(&installDefault, "default", false, "set as active after install")
	installCmd.Flags().StringVar(&installDist, "dist", "go", "distribution: go (official) or win7 (legacy Windows)")
	rootCmd.AddCommand(installCmd)
}
