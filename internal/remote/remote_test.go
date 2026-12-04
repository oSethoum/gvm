package remote

import "testing"

func TestWin7ReleaseToVersion(t *testing.T) {
	r := ghRelease{
		TagName: "v1.27.4-1",
		Assets: []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
			Digest             string `json:"digest"`
		}{
			{Name: "go-legacy-win7-1.27.4-1.windows_amd64.zip", BrowserDownloadURL: "https://example/dl.zip", Size: 10, Digest: "sha256:" + stringsRepeat("a", 64)},
			{Name: "go-legacy-win7-1.27.4-1.linux_amd64.tar.gz", BrowserDownloadURL: "https://example/dl.tgz", Size: 11, Digest: "sha256:" + stringsRepeat("b", 64)},
		},
	}
	v, ok := win7ReleaseToVersion(r)
	if !ok {
		t.Fatal("expected ok")
	}
	if v.Version != "win7-1.27.4-1" || v.Source != "win7" {
		t.Fatalf("unexpected version: %+v", v)
	}
	if len(v.Files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(v.Files))
	}
	if v.Files[0].SHA256 != stringsRepeat("a", 64) {
		t.Fatalf("unexpected sha: %q", v.Files[0].SHA256)
	}
}

func stringsRepeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}
