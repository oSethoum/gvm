package shell

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/osethoum/gvm/internal/paths"
)

const (
	snippetStart = "# >>> gvm >>>"
	snippetEnd   = "# <<< gvm <<<"
)

// ApplyEnv updates user-level environment variables (no admin required).
func ApplyEnv(v string) error {
	if runtime.GOOS != "windows" {
		// On Unix, environment variables are provided by the shell snippet.
		// Make sure it is present in the user's profile automatically.
		if sh := DetectShell(); sh != "" {
			_, err := EnsureProfile(sh)
			return err
		}
		return nil
	}
	goroot := paths.VersionDir(v)
	gopath := paths.GopathDir(v)
	gobin := filepath.Join(gopath, "bin")
	modcache := paths.ModCacheDir()
	shims := paths.ShimsDir()
	pairs := map[string]string{
		"GOROOT":      goroot,
		"GOPATH":      gopath,
		"GOBIN":       gobin,
		"GOMODCACHE":  modcache,
		"GOTOOLCHAIN": "local",
	}
	for k, val := range pairs {
		setUserEnv(k, val)
	}
	// ensure shims, GVM bin, GOROOT/bin, and GOBIN on user PATH
	gorootBin := filepath.Join(goroot, "bin")
	gvmBin := filepath.Join(paths.Root(), "bin")
	cur := UserEnv("PATH")
	newPath := cur
	for _, dir := range []string{gobin, gorootBin, gvmBin, shims} {
		if !pathListContains(newPath, dir, ';') {
			if newPath == "" {
				newPath = dir
			} else {
				newPath = dir + ";" + newPath
			}
		}
	}
	if newPath != cur {
		setUserEnv("PATH", newPath)
	}
	return nil
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func setUserEnv(key, value string) {
	cmd := exec.Command("powershell", "-NoProfile", "-Command",
		fmt.Sprintf("[Environment]::SetEnvironmentVariable(%s,%s,'User')", psQuote(key), psQuote(value)))
	_ = cmd.Run()
}

// UserEnv reads a user-scope environment variable on Windows.
func UserEnv(key string) string {
	out, _ := exec.Command("powershell", "-NoProfile", "-Command",
		fmt.Sprintf("[Environment]::GetEnvironmentVariable(%s,'User')", psQuote(key))).Output()
	return strings.TrimSpace(string(out))
}

func pathListContains(list, entry string, sep rune) bool {
	for _, part := range strings.Split(list, string(sep)) {
		if strings.EqualFold(strings.TrimSpace(strings.Trim(part, `"'`)), entry) {
			return true
		}
	}
	return false
}

func Snippet(sh string) string {
	shims := paths.ShimsDir()
	root := paths.Root()
	switch sh {
	case "powershell", "pwsh":
		return fmt.Sprintf(`# gvm
%s
$env:GVM_ROOT = "%s"
$env:PATH = "$env:GVM_ROOT\bin;%s;" + $env:PATH
$gvmBin = if (Get-Command gvm.exe -ErrorAction SilentlyContinue) { (Get-Command gvm.exe).Source } else { "gvm" }
function __gvm_load_env {
    $env:GOROOT = (& $gvmBin env 2>$null | Where-Object { $_ -match '^GOROOT=' }) -replace '^GOROOT=',''
    $env:GOPATH = (& $gvmBin env 2>$null | Where-Object { $_ -match '^GOPATH=' }) -replace '^GOPATH=',''
    $env:GOBIN = (& $gvmBin env 2>$null | Where-Object { $_ -match '^GOBIN=' }) -replace '^GOBIN=',''
    $env:GOMODCACHE = (& $gvmBin env 2>$null | Where-Object { $_ -match '^GOMODCACHE=' }) -replace '^GOMODCACHE=',''
    $env:GOTOOLCHAIN = "local"
    $gorootBin = "$env:GOROOT\bin"
    $env:PATH = "$gorootBin;$env:GOBIN;$env:GVM_ROOT\bin;$env:GVM_ROOT\shims;" + $env:PATH
}
if (Get-Command gvm -ErrorAction SilentlyContinue) { __gvm_load_env }
function gvm {
    & $gvmBin @args
    if ($LASTEXITCODE -eq 0 -and ($args -contains "use" -or $args -contains "install")) {
        __gvm_load_env
    }
}
%s
`, snippetStart, root, shims, snippetEnd)
	case "bash", "zsh":
		return fmt.Sprintf(`# gvm
%s
export GVM_ROOT="%s"
case ":$PATH:" in
    *":$GVM_ROOT/shims:"*) ;;
    *) export PATH="$GVM_ROOT/bin:$GVM_ROOT/shims:$PATH" ;;
esac
if command -v gvm >/dev/null 2>&1; then
    set -a
    eval "$(command gvm env 2>/dev/null)"
    set +a
fi
gvm() {
    command gvm "$@"
    local _gvm_status=$?
    case "$*" in
        use*|install*) [ "$_gvm_status" -eq 0 ] && { set -a; eval "$(command gvm env 2>/dev/null)"; set +a; } ;;
    esac
    return "$_gvm_status"
}
%s
`, snippetStart, root, snippetEnd)
	case "fish":
		return fmt.Sprintf(`# gvm
%s
set -gx GVM_ROOT "%s"
if not contains -- "$GVM_ROOT/bin" $PATH
    set -gx PATH "$GVM_ROOT/bin" $PATH
end
if not contains -- "$GVM_ROOT/shims" $PATH
    set -gx PATH "$GVM_ROOT/shims" $PATH
end
function __gvm_load_env
    for line in (command gvm env 2>/dev/null)
        set -l kv (string split -m 1 = -- $line)
        if test (count $kv) -eq 2
            if test $kv[1] = PATH
                set -gx PATH (string split : -- $kv[2])
            else
                set -gx $kv[1] $kv[2]
            end
        end
    end
end
if type -q gvm
    __gvm_load_env
end
function gvm
    command gvm $argv
    set -l _gvm_status $status
    if contains -- $argv[1] use install
        and test $_gvm_status -eq 0
        __gvm_load_env
    end
    return $_gvm_status
end
%s
`, snippetStart, root, snippetEnd)
	default:
		return fmt.Sprintf("# unsupported shell %s\nexport PATH=\"%s:$PATH\"\n", sh, shims)
	}
}

// DetectShell returns the user's current shell name.
func DetectShell() string {
	sh := strings.ToLower(filepath.Base(os.Getenv("SHELL")))
	switch sh {
	case "zsh", "bash", "fish", "pwsh", "powershell":
		return sh
	}
	// macOS defaults to zsh, even when SHELL is not exported.
	if runtime.GOOS == "darwin" {
		return "zsh"
	}
	return ""
}

// EnsureProfile appends the gvm shell snippet to sh's profile if it is not
// already there. It returns the profile path that was checked.
func EnsureProfile(sh string) (string, error) {
	profile := ProfileHint(sh)
	if profile == "" {
		return "", fmt.Errorf("unsupported shell %q", sh)
	}
	data, err := os.ReadFile(profile)
	if err != nil && !os.IsNotExist(err) {
		return profile, err
	}
	content := string(data)
	if strings.Contains(content, snippetStart) && strings.Contains(content, snippetEnd) {
		updated := replaceMarkedSnippet(content, Snippet(sh))
		if updated == content {
			return profile, nil
		}
		if err := os.MkdirAll(filepath.Dir(profile), 0755); err != nil {
			return profile, err
		}
		return profile, os.WriteFile(profile, []byte(updated), 0644)
	}
	if hasLegacySnippet(content) {
		content = removeLegacySnippet(content)
		if err := os.MkdirAll(filepath.Dir(profile), 0755); err != nil {
			return profile, err
		}
		prefix := ""
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			prefix = "\n"
		}
		return profile, os.WriteFile(profile, []byte(content+prefix+Snippet(sh)+"\n"), 0644)
	}
	if err := os.MkdirAll(filepath.Dir(profile), 0755); err != nil {
		return profile, err
	}
	f, err := os.OpenFile(profile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return profile, err
	}
	defer f.Close()
	prefix := ""
	if len(content) > 0 && !strings.HasSuffix(content, "\n") {
		prefix = "\n"
	}
	_, err = f.WriteString(prefix + Snippet(sh) + "\n")
	return profile, err
}

func replaceMarkedSnippet(content, snippet string) string {
	start := strings.Index(content, snippetStart)
	end := strings.Index(content, snippetEnd)
	if start < 0 || end < 0 || end < start {
		return content
	}
	end += len(snippetEnd)
	// include trailing newline after end marker if present
	if end < len(content) && content[end] == '\n' {
		end++
	}
	// include the "# gvm" line immediately before the start marker if present
	lineStart := strings.LastIndex(content[:start], "\n")
	blockStart := 0
	if lineStart >= 0 {
		line := content[lineStart+1 : start]
		if strings.TrimSpace(line) == "# gvm" {
			blockStart = lineStart + 1
		} else {
			blockStart = start
		}
	} else {
		if strings.TrimSpace(content[:start]) == "# gvm" {
			blockStart = 0
		} else {
			blockStart = start
		}
	}
	replacement := snippet
	if !strings.HasSuffix(replacement, "\n") {
		replacement += "\n"
	}
	return content[:blockStart] + replacement + content[end:]
}

// RemoveProfile removes the gvm snippet from sh's profile. It returns the profile path and whether it changed.
func RemoveProfile(sh string) (string, bool, error) {
	profile := ProfileHint(sh)
	if profile == "" {
		return "", false, fmt.Errorf("unsupported shell %q", sh)
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		if os.IsNotExist(err) {
			return profile, false, nil
		}
		return profile, false, err
	}
	content := string(data)
	updated := removeGvmSnippet(content)
	if updated == content {
		return profile, false, nil
	}
	if strings.TrimSpace(updated) == "" {
		if err := os.Remove(profile); err != nil {
			return profile, false, err
		}
		return profile, true, nil
	}
	return profile, true, os.WriteFile(profile, []byte(updated), 0644)
}

func removeGvmSnippet(content string) string {
	if strings.Contains(content, snippetStart) && strings.Contains(content, snippetEnd) {
		start := strings.Index(content, snippetStart)
		end := strings.Index(content, snippetEnd)
		if start >= 0 && end >= start {
			end += len(snippetEnd)
			if end < len(content) && content[end] == '\n' {
				end++
			}
			lineStart := strings.LastIndex(content[:start], "\n")
			blockStart := start
			if lineStart >= 0 {
				line := content[lineStart+1 : start]
				if strings.TrimSpace(line) == "# gvm" {
					blockStart = lineStart + 1
				}
			} else if strings.TrimSpace(content[:start]) == "# gvm" {
				blockStart = 0
			}
			content = content[:blockStart] + content[end:]
		}
	}
	if hasLegacySnippet(content) {
		content = removeLegacySnippet(content)
	}
	for strings.Contains(content, "\n\n\n") {
		content = strings.ReplaceAll(content, "\n\n\n", "\n\n")
	}
	return content
}

func hasLegacySnippet(data string) bool {
	return strings.Contains(data, "\n# gvm\n") || strings.HasPrefix(data, "# gvm\n")
}

func removeLegacySnippet(data string) string {
	lines := strings.Split(data, "\n")
	out := make([]string, 0, len(lines))
	removing := false
	braceDepth := 0
	sawFunc := false
	for _, line := range lines {
		if !removing {
			if line == "# gvm" {
				removing = true
				braceDepth = 0
				sawFunc = false
				continue
			}
			out = append(out, line)
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.Contains(line, "gvm()") && strings.Contains(line, "{") {
			sawFunc = true
		}
		if sawFunc {
			braceDepth += strings.Count(line, "{")
			braceDepth -= strings.Count(line, "}")
			if braceDepth <= 0 {
				removing = false
			}
			continue
		}
		// Legacy one-liners like: export PATH=...# gvm or simple export lines
		if trimmed == "" ||
			strings.HasPrefix(trimmed, "export GVM_ROOT=") ||
			strings.HasPrefix(trimmed, "export PATH=") ||
			strings.HasPrefix(trimmed, "set -gx GVM_ROOT") ||
			strings.HasPrefix(trimmed, "set -gx PATH") ||
			strings.HasPrefix(trimmed, "if not contains") ||
			strings.HasPrefix(trimmed, "set -gx PATH \"$GVM_ROOT/shims\"") ||
			strings.HasPrefix(trimmed, "end") {
			continue
		}
		// reached unrelated content; stop removing
		removing = false
		out = append(out, line)
	}
	result := strings.Join(out, "\n")
	// collapse excessive blank lines left behind
	for strings.Contains(result, "\n\n\n") {
		result = strings.ReplaceAll(result, "\n\n\n", "\n\n")
	}
	return strings.TrimRight(result, "\n") + "\n"
}

func ProfileHint(sh string) string {
	switch sh {
	case "powershell", "pwsh":
		return filepath.Join(osHome(), "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1")
	case "bash":
		return filepath.Join(osHome(), ".bashrc")
	case "zsh":
		return filepath.Join(osHome(), ".zshrc")
	case "fish":
		return filepath.Join(osHome(), ".config", "fish", "config.fish")
	default:
		return ""
	}
}

func osHome() string {
	h, _ := os.UserHomeDir()
	return h
}

// ClearUserEnv removes a user-scope environment variable on Windows.
func ClearUserEnv(key string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	cmd := exec.Command("powershell", "-NoProfile", "-Command",
		fmt.Sprintf("[Environment]::SetEnvironmentVariable(%s,$null,'User')", psQuote(key)))
	return cmd.Run()
}

// RemoveFromUserPath removes an entry from the user-scope PATH on Windows.
func RemoveFromUserPath(entry string) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	cur := UserEnv("PATH")
	parts := strings.Split(cur, ";")
	out := make([]string, 0, len(parts))
	changed := false
	for _, p := range parts {
		pt := strings.TrimSpace(strings.Trim(p, `"'`))
		if pt == "" {
			continue
		}
		if strings.EqualFold(pt, entry) {
			changed = true
			continue
		}
		out = append(out, p)
	}
	if !changed {
		return nil
	}
	setUserEnv("PATH", strings.Join(out, ";"))
	return nil
}
