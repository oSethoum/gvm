package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setupHome(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("profile paths are Unix-specific")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GVM_ROOT", filepath.Join(home, ".gvm"))
	return home
}

func TestEnsureProfileAddsSnippetOnce(t *testing.T) {
	home := setupHome(t)
	profile := filepath.Join(home, ".zshrc")

	path, err := EnsureProfile("zsh")
	if err != nil {
		t.Fatalf("EnsureProfile: %v", err)
	}
	if path != profile {
		t.Fatalf("profile = %q, want %q", path, profile)
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatalf("read profile: %v", err)
	}
	if !strings.Contains(string(data), snippetStart) {
		t.Fatalf("profile does not contain gvm snippet:\n%s", data)
	}
	if !strings.Contains(string(data), pathsRootForTest(home)) {
		t.Fatalf("profile does not reference GVM_ROOT:\n%s", data)
	}

	// Running again must not duplicate the snippet.
	if _, err := EnsureProfile("zsh"); err != nil {
		t.Fatalf("EnsureProfile second run: %v", err)
	}
	data2, err := os.ReadFile(profile)
	if err != nil {
		t.Fatalf("read profile: %v", err)
	}
	if got := strings.Count(string(data2), snippetStart); got != 1 {
		t.Fatalf("snippet appears %d times, want 1:\n%s", got, data2)
	}
}

func TestEnsureProfileKeepsExistingContent(t *testing.T) {
	home := setupHome(t)
	profile := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(profile, []byte("export EDITOR=vim"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := EnsureProfile("zsh"); err != nil {
		t.Fatalf("EnsureProfile: %v", err)
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.HasPrefix(text, "export EDITOR=vim\n") {
		t.Fatalf("existing content was not preserved:\n%s", text)
	}
	if !strings.Contains(text, snippetStart) {
		t.Fatalf("snippet missing:\n%s", text)
	}
}

func TestEnsureProfileUpgradesLegacySnippet(t *testing.T) {
	home := setupHome(t)
	profile := filepath.Join(home, ".zshrc")
	legacy := "# gvm\nexport GVM_ROOT=\"" + pathsRootForTest(home) + "\"\nexport PATH=\"$GVM_ROOT/shims:$PATH\"\ngvm() {\n    \"$GVM_ROOT/bin/gvm\" \"$@\"\n    if [ $? -eq 0 ] && echo \"$*\" | grep -q \"use\"; then\n        eval $(\"$GVM_ROOT/bin/gvm\" env)\n    fi\n}\n"
	if err := os.WriteFile(profile, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := EnsureProfile("zsh"); err != nil {
		t.Fatalf("EnsureProfile: %v", err)
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, snippetStart) {
		t.Fatalf("upgraded profile missing snippet start:\n%s", text)
	}
	if strings.Count(text, "# gvm") != 1 {
		t.Fatalf("expected one gvm marker block, got:\n%s", text)
	}
	if !strings.Contains(text, "command gvm env") {
		t.Fatalf("upgraded profile missing env eval:\n%s", text)
	}
}

func TestApplyEnvAddsProfileOnUnix(t *testing.T) {
	home := setupHome(t)
	t.Setenv("SHELL", "/bin/zsh")

	if err := ApplyEnv("1.22.0"); err != nil {
		t.Fatalf("ApplyEnv: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".zshrc"))
	if err != nil {
		t.Fatalf("read profile: %v", err)
	}
	if !strings.Contains(string(data), snippetStart) {
		t.Fatalf("ApplyEnv did not add the shell snippet:\n%s", data)
	}
}

func TestDetectShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/zsh")
	if got := DetectShell(); got != "zsh" {
		t.Fatalf("DetectShell() = %q, want zsh", got)
	}
	t.Setenv("SHELL", "/usr/local/bin/fish")
	if got := DetectShell(); got != "fish" {
		t.Fatalf("DetectShell() = %q, want fish", got)
	}
}

func pathsRootForTest(home string) string {
	return filepath.Join(home, ".gvm")
}

func TestSnippetFishLoadsEnv(t *testing.T) {
	s := Snippet("fish")
	if !strings.Contains(s, "__gvm_load_env") {
		t.Fatalf("fish snippet missing env loader:\n%s", s)
	}
	if !strings.Contains(s, "command gvm env") {
		t.Fatalf("fish snippet missing gvm env call:\n%s", s)
	}
	if !strings.Contains(s, "use install") {
		t.Fatalf("fish snippet missing use/install wrapper:\n%s", s)
	}
	if !strings.Contains(s, "string split : -- $kv[2]") {
		t.Fatalf("fish snippet missing PATH split:\n%s", s)
	}
}

func TestSnippetPowerShellLoadsEnv(t *testing.T) {
	s := Snippet("powershell")
	if !strings.Contains(s, "GOBIN") {
		t.Fatalf("powershell snippet missing GOBIN:\n%s", s)
	}
	if !strings.Contains(s, "GOROOT\\bin") {
		t.Fatalf("powershell snippet missing GOROOT\\bin in PATH:\n%s", s)
	}
	if !strings.Contains(s, "__gvm_load_env") {
		t.Fatalf("powershell snippet missing env loader:\n%s", s)
	}
}

func TestSnippetBashEvalsEnv(t *testing.T) {
	s := Snippet("bash")
	if !strings.Contains(s, "command gvm env") {
		t.Fatalf("bash snippet missing gvm env eval:\n%s", s)
	}
	if !strings.Contains(s, "use*|install*") {
		t.Fatalf("bash snippet missing use/install wrapper:\n%s", s)
	}
}
