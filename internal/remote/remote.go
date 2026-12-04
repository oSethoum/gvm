package remote

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/osethoum/gvm/internal/config"
	"github.com/osethoum/gvm/internal/paths"
)

type GoFile struct {
	Filename string `json:"filename"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Kind     string `json:"kind"`
	URL      string `json:"url,omitempty"`
}

type GoVersion struct {
	Version string   `json:"version"` // "go1.27.4" or "win7-1.27.4-1"
	Stable  bool     `json:"stable"`
	Files   []GoFile `json:"files"`
	Source  string   `json:"source,omitempty"` // "go" (default) or "win7"
}

type cacheDoc struct {
	FetchedAt time.Time   `json:"fetchedAt"`
	Versions  []GoVersion `json:"versions"`
}

const ttl = 24 * time.Hour

func cachePath() string { return filepath.Join(paths.CacheDir(), "versions.json") }

func Fetch(refresh bool) ([]GoVersion, error) {
	if !refresh {
		if data, err := os.ReadFile(cachePath()); err == nil {
			var c cacheDoc
			if json.Unmarshal(data, &c) == nil && time.Since(c.FetchedAt) < ttl {
				return c.Versions, nil
			}
		}
	}
	cfg := config.Load()
	url := "https://go.dev/dl/?mode=json&include=all"
	resp, err := http.Get(url)
	if err != nil {
		if data, err2 := os.ReadFile(cachePath()); err2 == nil {
			var c cacheDoc
			if json.Unmarshal(data, &c) == nil {
				return c.Versions, nil
			}
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http %d fetching versions", resp.StatusCode)
	}
	var vs []GoVersion
	if err := json.NewDecoder(resp.Body).Decode(&vs); err != nil {
		return nil, err
	}
	for i := range vs {
		if vs[i].Source == "" {
			vs[i].Source = "go"
		}
	}
	_ = os.MkdirAll(paths.CacheDir(), 0755)
	data, _ := json.Marshal(cacheDoc{FetchedAt: time.Now(), Versions: vs})
	_ = os.WriteFile(cachePath(), data, 0644)
	_ = cfg
	return vs, nil
}

// ArchiveFor returns the archive file for current os/arch.
func ArchiveFor(v GoVersion) (GoFile, bool) {
	for _, f := range v.Files {
		if f.Kind == "archive" && f.OS == runtime.GOOS && f.Arch == runtime.GOARCH {
			return f, true
		}
	}
	return GoFile{}, false
}

const win7Repo = "thongtech/go-legacy-win7"

func win7CachePath() string { return filepath.Join(paths.CacheDir(), "versions-win7.json") }

type ghRelease struct {
	TagName string `json:"tag_name"`
	Draft   bool   `json:"draft"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
		Digest             string `json:"digest"`
	} `json:"assets"`
	Body string `json:"body"`
}

var win7AssetRe = regexp.MustCompile(`^go-legacy-win7-(.+)\.([a-z0-9]+)_([a-z0-9]+)\.(tar\.gz|zip)$`)
var win7SHARe = regexp.MustCompile(`(?i)\b([a-f0-9]{64})\b\s+\*?go-legacy-win7-([^\s|]+)\.([a-z0-9]+)_([a-z0-9]+)\.(?:tar\.gz|zip)`)

// FetchWin7 fetches releases from thongtech/go-legacy-win7.
func FetchWin7(refresh bool) ([]GoVersion, error) {
	if !refresh {
		if data, err := os.ReadFile(win7CachePath()); err == nil {
			var c cacheDoc
			if json.Unmarshal(data, &c) == nil && time.Since(c.FetchedAt) < ttl {
				return c.Versions, nil
			}
		}
	}
	url := "https://api.github.com/repos/" + win7Repo + "/releases?per_page=100"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if data, err2 := os.ReadFile(win7CachePath()); err2 == nil {
			var c cacheDoc
			if json.Unmarshal(data, &c) == nil {
				return c.Versions, nil
			}
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http %d fetching win7 releases", resp.StatusCode)
	}
	var releases []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}
	vs := make([]GoVersion, 0, len(releases))
	for _, r := range releases {
		if r.Draft {
			continue
		}
		v, ok := win7ReleaseToVersion(r)
		if ok {
			vs = append(vs, v)
		}
	}
	_ = os.MkdirAll(paths.CacheDir(), 0755)
	data, _ := json.Marshal(cacheDoc{FetchedAt: time.Now(), Versions: vs})
	_ = os.WriteFile(win7CachePath(), data, 0644)
	return vs, nil
}

func win7ReleaseToVersion(r ghRelease) (GoVersion, bool) {
	tag := strings.TrimPrefix(r.TagName, "v")
	if tag == "" {
		return GoVersion{}, false
	}
	bodySHAs := parseWin7BodySHA(r.Body)
	files := make([]GoFile, 0, len(r.Assets))
	for _, a := range r.Assets {
		m := win7AssetRe.FindStringSubmatch(a.Name)
		if m == nil {
			continue
		}
		ver, osName, arch := m[1], m[2], m[3]
		if ver != tag {
			// tolerate slight mismatch; prefer tag as canonical
		}
		sha := strings.TrimPrefix(strings.ToLower(a.Digest), "sha256:")
		if sha == "" || len(sha) != 64 {
			sha = bodySHAs[a.Name]
		}
		files = append(files, GoFile{
			Filename: a.Name,
			OS:       osName,
			Arch:     arch,
			SHA256:   sha,
			Size:     a.Size,
			Kind:     "archive",
			URL:      a.BrowserDownloadURL,
		})
	}
	if len(files) == 0 {
		return GoVersion{}, false
	}
	return GoVersion{
		Version: "win7-" + tag,
		Stable:  true,
		Files:   files,
		Source:  "win7",
	}, true
}

func parseWin7BodySHA(body string) map[string]string {
	out := map[string]string{}
	// table rows include filename in markdown link and hash in backticks
	lines := strings.Split(body, "\n")
	for _, line := range lines {
		if !strings.Contains(line, "go-legacy-win7-") || !strings.Contains(line, "|") {
			continue
		}
		// extract filename
		nameStart := strings.Index(line, "go-legacy-win7-")
		if nameStart < 0 {
			continue
		}
		rest := line[nameStart:]
		nameEnd := strings.IndexAny(rest, ")]| ")
		if nameEnd < 0 {
			continue
		}
		name := rest[:nameEnd]
		// extract sha256 - 64 hex chars
		for _, field := range strings.FieldsFunc(line, func(r rune) bool { return r == '|' || r == '`' || r == ' ' || r == '\t' }) {
			f := strings.ToLower(strings.TrimSpace(field))
			if len(f) == 64 && isHex(f) {
				out[name] = f
			}
		}
	}
	_ = win7SHARe
	return out
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return s != ""
}

// FetchAll fetches official and win7 releases.
func FetchAll(refresh bool) ([]GoVersion, error) {
	official, err := Fetch(refresh)
	if err != nil {
		return nil, err
	}
	win7, err := FetchWin7(refresh)
	if err != nil {
		// non-fatal: return official if win7 fails
		return official, nil
	}
	return append(official, win7...), nil
}
